package app

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/editor/diffview"
	"github.com/sudabon/codeview/internal/editor/tabs"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/layout"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/sidebar/scm"
	"github.com/sudabon/codeview/internal/statusbar"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/watch"
)

const spinnerTickInterval = 100 * time.Millisecond

// RepoDetectedMsg carries the asynchronous result of startup repository detection.
type RepoDetectedMsg struct {
	Result git.DetectResult
}

// SCMPreviewTickMsg triggers debounced auto-preview after SCM cursor movement.
type SCMPreviewTickMsg struct {
	Seq  uint64
	Item git.SCMItem
}

// GitSpinnerTickMsg advances the status bar spinner while git commands are running.
type GitSpinnerTickMsg struct{}

// FileStatMsg carries an async os.Stat check for an open file tab.
type FileStatMsg struct {
	Path    string
	Exists  bool
	Size    int64
	ModTime time.Time
}

// watchBatchMsg carries a raw debounced batch from watch.Watcher.
type watchBatchMsg struct {
	Batch watch.Batch
}

// Close releases background resources (filesystem watcher, git write queue) when the app exits.
func (m *Model) Close() {
	if m.Watcher != nil {
		_ = m.Watcher.Close()
		m.Watcher = nil
		m.watchCh = nil
	}
	if m.WriteQueue != nil {
		m.WriteQueue.Close()
		m.WriteQueue = nil
	}
}

func (m Model) detectRepoCmd() tea.Cmd {
	runner := m.GitRunner
	rootDir := m.RootDir
	noGit := m.Cfg.NoGit
	return func() tea.Msg {
		res := git.DetectRepo(context.Background(), runner, rootDir, noGit)
		return RepoDetectedMsg{Result: res}
	}
}

func (m Model) handleRepoDetected(msg RepoDetectedMsg) (Model, tea.Cmd) {
	m.Repo = msg.Result
	m.SCM.SetRepoState(msg.Result.State)

	var cmds []tea.Cmd

	if msg.Result.State == git.RepoGitNotFound && !m.gitMissingNotified {
		m.gitMissingNotified = true
		var toastCmd tea.Cmd
		m.Toast, toastCmd = m.Toast.Show(m.Cat.T(i18n.KeyToastGitNotFound), overlay.ToastWarning)
		cmds = append(cmds, toastCmd)
	}

	if msg.Result.Enabled() {
		m.RootPrefixInRepo = computeRootPrefixInRepo(m.RootDir, msg.Result.RepoRoot)
		m.Explorer.SetGitEnabled(true, m.RootPrefixInRepo)
		m.refreshOpenTabRelPaths()
		if stCmd := m.requestGitStatusCmd(); stCmd != nil {
			cmds = append(cmds, stCmd)
		}
		if ignCmd := m.checkIgnoreExpandedCmd(); ignCmd != nil {
			cmds = append(cmds, ignCmd)
		}
	} else {
		m.RootPrefixInRepo = ""
		m.Explorer.SetGitEnabled(false, "")
		m.ActivityBar.BadgeCount = 0
		m.Tabs.UpdateGitStatuses(nil)
	}

	if watchCmd := m.startWatcher(); watchCmd != nil {
		cmds = append(cmds, watchCmd)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) startWatcher() tea.Cmd {
	if !m.Cfg.Watch.Enabled || m.Watcher != nil {
		return nil
	}
	factory := m.WatchFactory
	if factory == nil {
		factory = watch.New
	}
	w, err := factory(watch.Options{
		Enabled:         m.Cfg.Watch.Enabled,
		Debounce:        time.Duration(m.Cfg.Watch.DebounceMS) * time.Millisecond,
		PollIntervalSec: m.Cfg.Watch.PollIntervalSec,
		Exclude:         m.Cfg.Explorer.Exclude,
		IsIgnoredDir: func(absPath string) bool {
			if !m.Repo.Enabled() {
				return false
			}
			return m.Explorer.Tree != nil && m.Explorer.Tree.IsIgnored != nil && m.Explorer.Tree.IsIgnored(absPath)
		},
	})
	if err != nil || w == nil {
		if err != nil && m.Logger != nil {
			m.Logger.Logf("watch init error: %v", err)
		}
		return nil
	}
	roots := watch.WatchRoots(m.RootDir, m.Repo.GitDir)
	ch, err := w.Start(roots)
	if err != nil {
		_ = w.Close()
		if m.Logger != nil {
			m.Logger.Logf("watch start error: %v", err)
		}
		return nil
	}
	m.Watcher = w
	m.watchCh = ch
	return waitWatchCmd(ch)
}

func waitWatchCmd(ch <-chan watch.Batch) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		b, ok := <-ch
		if !ok {
			return nil
		}
		return watchBatchMsg{Batch: b}
	}
}

func (m *Model) requestGitStatusCmd() tea.Cmd {
	if !m.Repo.Enabled() || m.StatusSched == nil {
		return nil
	}
	seq, start := m.StatusSched.Request()
	if !start {
		return nil
	}
	return tea.Batch(m.fetchStatusCmd(seq), m.ensureSpinnerCmd())
}

func (m Model) fetchStatusCmd(seq uint64) tea.Cmd {
	runner := m.GitRunner
	repoRoot := m.Repo.RepoRoot
	mode := m.Cfg.SCM.Untracked
	limit := m.Cfg.SCM.UntrackedLimit
	return func() tea.Msg {
		return git.FetchStatus(context.Background(), runner, repoRoot, mode, limit, seq)
	}
}

func (m Model) handleGitStatus(msg git.StatusMsg) (Model, tea.Cmd) {
	var cmds []tea.Cmd

	if m.StatusSched != nil {
		if nextSeq, rerun := m.StatusSched.Finish(); rerun {
			cmds = append(cmds, m.fetchStatusCmd(nextSeq), m.ensureSpinnerCmd())
		}
	}

	if msg.Err != nil {
		cmds = append(cmds, m.recordError(msg.Err))
		return m, tea.Batch(cmds...)
	}

	if m.StatusSched != nil && !m.StatusSched.Accept(msg.Seq) {
		return m, tea.Batch(cmds...)
	}

	r := m.CurrentRects()
	m.StatusSeq = msg.Seq
	m.GitStatus = msg.Derived
	m.Explorer.SetGitStatus(msg.Derived)
	m.SCM.SetStatus(msg.Derived, scm.ViewportHeight(r.Sidebar.H))
	m.ActivityBar.BadgeCount = msg.Derived.TotalChangeCount()
	m.Tabs.UpdateGitStatuses(m.lookupTabGitStatus)
	for i := range m.Tabs.Tabs {
		t := &m.Tabs.Tabs[i]
		if t.Kind == tabs.TabFile {
			t.Viewer.SetConflict(t.GitStatus == git.StatusConflict)
		}
	}

	if msg.UntrackedCollapsed && !m.untrackedCollapsedNotified {
		m.untrackedCollapsedNotified = true
		var toastCmd tea.Cmd
		m.Toast, toastCmd = m.Toast.Show(m.Cat.T(i18n.KeyToastUntrackedCollapse), overlay.ToastWarning)
		cmds = append(cmds, toastCmd)
	}

	// Auto-reload open diff tabs whose XY / hH / hI changed in the new status,
	// or unconditionally after a git write operation (Task 3.6, Design D6).
	forceRefresh := m.forceDiffRefresh
	m.forceDiffRefresh = false
	for i := range m.Tabs.Tabs {
		t := &m.Tabs.Tabs[i]
		if t.Kind != tabs.TabDiff {
			continue
		}
		nfc := textenc.NormalizeNFC(filepath.ToSlash(t.Diff.Spec.Path))
		entry, exists := msg.Derived.EntriesByNFC[nfc]
		newXY, newHH, newHI := "", "", ""
		if exists {
			newXY = entry.XY
			newHH = entry.HeadHash
			newHI = entry.IndexHash
		}
		if forceRefresh || newXY != t.Diff.LastXY || newHH != t.Diff.LastHeadHash || newHI != t.Diff.LastIndexHash {
			t.Diff.LastXY = newXY
			t.Diff.LastHeadHash = newHH
			t.Diff.LastIndexHash = newHI
			// If untracked file became tracked or vice versa, update Untracked flag on Working Tree diff.
			if !t.Diff.Spec.Cached && exists {
				t.Diff.Spec.Untracked = entry.Kind == git.EntryUntracked
			} else if !t.Diff.Spec.Cached && !exists {
				t.Diff.Spec.Untracked = false
			}
			gen := m.Tabs.NextGen()
			t.Diff.Gen = gen
			t.Diff.StatusSeq = msg.Seq
			cmds = append(cmds, m.fetchDiffCmd(t.Diff.Spec, gen, msg.Seq))
		}
	}

	return m, tea.Batch(cmds...)
}

func (m Model) checkIgnoreDirCmd(dirAbs string) tea.Cmd {
	if !m.Repo.Enabled() || m.Explorer.Tree == nil {
		return nil
	}
	node := m.Explorer.Tree.FindByPath(dirAbs)
	if node == nil || !node.IsDir || len(node.Children) == 0 {
		return nil
	}
	relPaths := make([]string, 0, len(node.Children))
	for _, c := range node.Children {
		rel := m.absToRepoRaw(c.Path)
		if rel == "" {
			continue
		}
		if c.IsDir {
			rel += "/"
		}
		relPaths = append(relPaths, rel)
	}
	if len(relPaths) == 0 {
		return nil
	}
	runner := m.GitRunner
	repoRoot := m.Repo.RepoRoot
	gen := m.IgnoreCacheGen
	return func() tea.Msg {
		set, err := git.CheckIgnore(context.Background(), runner, repoRoot, relPaths)
		return git.IgnoredMsg{
			Folder: dirAbs,
			Gen:    gen,
			Set:    set,
			Err:    err,
		}
	}
}

func (m Model) checkIgnoreExpandedCmd() tea.Cmd {
	if !m.Repo.Enabled() || m.Explorer.Tree == nil {
		return nil
	}
	dirs := m.Explorer.Tree.ExpandedDirs()
	var cmds []tea.Cmd
	for _, d := range dirs {
		if cmd := m.checkIgnoreDirCmd(d); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m Model) handleGitIgnored(msg git.IgnoredMsg) (Model, tea.Cmd) {
	if msg.Gen != m.IgnoreCacheGen {
		return m, nil
	}
	if msg.Err != nil {
		if m.Logger != nil {
			m.Logger.Logf("check-ignore error (%s): %v", msg.Folder, msg.Err)
		}
		return m, nil
	}
	r := m.CurrentRects()
	m.Explorer.SetFolderIgnored(msg.Folder, msg.Set, m.treeViewportHeight(r))
	return m, nil
}

func (m Model) fetchDiffCmd(spec git.DiffSpec, gen, statusSeq uint64) tea.Cmd {
	runner := m.GitRunner
	repoRoot := m.Repo.RepoRoot
	return tea.Batch(func() tea.Msg {
		return git.FetchDiff(context.Background(), runner, repoRoot, spec, gen, statusSeq)
	}, m.ensureSpinnerCmd())
}

func (m Model) handleGitDiff(msg git.DiffMsg) (Model, tea.Cmd) {
	if msg.Err != nil {
		// Still apply error to matching tab if present, and surface toast + log.
		for i := range m.Tabs.Tabs {
			t := &m.Tabs.Tabs[i]
			if t.Kind == tabs.TabDiff && t.Diff.Gen == msg.Gen && t.Diff.Spec.Key() == msg.Spec.Key() {
				t.Diff = t.Diff.ApplyDiff(nil, msg.Err, m.Cfg.Editor.SyntaxTheme, m.Theme.IsLight)
				break
			}
		}
		return m, m.recordError(msg.Err)
	}

	for i := range m.Tabs.Tabs {
		t := &m.Tabs.Tabs[i]
		if t.Kind == tabs.TabDiff && t.Diff.Gen == msg.Gen && t.Diff.Spec.Key() == msg.Spec.Key() {
			t.Diff = t.Diff.ApplyDiff(msg.Raw, nil, m.Cfg.Editor.SyntaxTheme, m.Theme.IsLight)
			break
		}
	}
	return m, nil
}

func (m *Model) openDiffForSCMItem(item git.SCMItem, pinned bool) tea.Cmd {
	if !m.Repo.Enabled() {
		return nil
	}
	absPath := m.absPathFromRepoRel(item.Path)

	// Merge conflict items open the file body directly (SPEC §7.2).
	if item.Section == git.SectionMerge {
		if pinned {
			return m.openPinnedFile(absPath)
		}
		return m.openPreviewFile(absPath)
	}

	// Untracked directory placeholder from --untracked-files=normal has no file diff.
	if item.IsDirEntry {
		return nil
	}

	spec := git.DiffSpec{
		Path:             item.Path,
		Cached:           item.Staged,
		Untracked:        item.Untracked,
		ContextLines:     m.Cfg.Diff.ContextLines,
		IgnoreWhitespace: m.Cfg.Diff.IgnoreWhitespace,
		FullFile:         m.Cfg.Diff.FullFile,
	}
	if item.Staged && item.Status == git.StatusRenamed && item.OldPath != "" {
		spec.OldPath = item.OldPath
	}

	rel := m.breadcrumbRelPath(absPath)
	r := m.CurrentRects()
	factory := func() diffview.Model {
		dv := diffview.New(spec, absPath, rel, m.Cfg.Editor.TabSize, m.Cfg.Editor.Wrap, m.Cat)
		dv.LayoutMode = m.Cfg.Diff.Layout
		dv.SplitMinWidth = m.Cfg.Diff.SplitMinWidth
		dv.LastXY = item.XY
		dv.LastHeadHash = item.HeadHash
		dv.LastIndexHash = item.IndexHash
		return dv
	}

	var idx int
	var needLoad bool
	var gen uint64
	if pinned {
		idx, needLoad, gen = m.Tabs.OpenDiffPinned(spec, absPath, rel, factory)
	} else {
		idx, needLoad, gen = m.Tabs.OpenDiffPreview(spec, absPath, rel, factory)
	}
	m.Tabs.EnsureActiveVisible(r.TabBar.W)
	if idx >= 0 && idx < len(m.Tabs.Tabs) {
		m.Tabs.Tabs[idx].GitStatus = m.lookupTabGitStatus(absPath)
	}
	if !needLoad {
		return nil
	}
	m.Tabs.Tabs[idx].Diff.StatusSeq = m.StatusSeq
	return m.fetchDiffCmd(spec, gen, m.StatusSeq)
}

func (m *Model) applySCMAction(act scm.Action, r layout.Rects) tea.Cmd {
	switch act.Kind {
	case scm.ActionPreviewDebounce:
		m.scmPreviewSeq++
		seq := m.scmPreviewSeq
		item := act.Item
		return tea.Tick(previewDebounce, func(time.Time) tea.Msg {
			return SCMPreviewTickMsg{Seq: seq, Item: item}
		})

	case scm.ActionPreviewNow:
		m.scmPreviewSeq++
		return m.openDiffForSCMItem(act.Item, false)

	case scm.ActionOpenPinned:
		m.scmPreviewSeq++
		m.Focus = FocusEditor
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = false
		}
		return m.openDiffForSCMItem(act.Item, true)

	case scm.ActionOpenFile:
		m.scmPreviewSeq++
		absPath := m.absPathFromRepoRel(act.Item.Path)
		m.Focus = FocusEditor
		if r.DrawerMode {
			m.LayoutState.DrawerOpen = false
		}
		return m.openPinnedFile(absPath)

	case scm.ActionReload:
		return m.reloadAll()

	case scm.ActionStage:
		return m.requestStageItems(act.Items, act.Section)

	case scm.ActionUnstage:
		paths := make([]string, 0, len(act.Items))
		seen := make(map[string]bool, len(act.Items))
		for _, it := range act.Items {
			if it.Path != "" && !seen[it.Path] {
				seen[it.Path] = true
				paths = append(paths, it.Path)
			}
			if it.OldPath != "" && !seen[it.OldPath] {
				seen[it.OldPath] = true
				paths = append(paths, it.OldPath)
			}
		}
		return m.enqueueUnstagePaths(paths)

	case scm.ActionDiscard:
		return m.requestDiscard(act.Items, act.All)

	case scm.ActionDiscardBlocked:
		var msg string
		if act.Section == git.SectionStaged {
			msg = m.Cat.T(i18n.KeyToastDiscardStagedHint)
		} else {
			msg = m.Cat.T(i18n.KeyToastDiscardMergeHint)
		}
		var toastCmd tea.Cmd
		m.Toast, toastCmd = m.Toast.Show(msg, overlay.ToastWarning)
		return toastCmd
	}
	return nil
}

func (m *Model) copySelectedSCMPath(absolute bool) tea.Cmd {
	item, ok := m.SCM.SelectedItem()
	if !ok {
		return nil
	}
	text := item.NFCPath
	if absolute {
		text = m.absPathFromRepoRel(item.Path)
	}
	return m.copyText(text)
}

func (m *Model) openExternalFromSCM(alternate bool) tea.Cmd {
	item, ok := m.SCM.SelectedItem()
	if !ok || item.IsDirEntry {
		return nil
	}
	return m.launchExternalEditor(m.absPathFromRepoRel(item.Path), 1, alternate)
}

func (m Model) handleWatchBatch(msg watchBatchMsg) (Model, tea.Cmd) {
	rearm := waitWatchCmd(m.watchCh)
	var changed watch.ChangedMsg
	if msg.Batch.IsPoll {
		changed = watch.ChangedMsg{
			IsPoll:       true,
			StatusNeeded: true,
			ReloadDirs:   m.Explorer.Tree.ExpandedDirs(),
			ReloadTabs:   m.openFileTabPaths(),
		}
	} else {
		changed = watch.Classify(msg.Batch.Paths, m.buildClassifyContext())
	}
	if m.Logger != nil {
		m.Logger.Logf("watch event: poll=%v status=%v clearIgnore=%v dirs=%d tabs=%d paths=%d",
			changed.IsPoll, changed.StatusNeeded, changed.ClearIgnoreCache,
			len(changed.ReloadDirs), len(changed.ReloadTabs), len(changed.Paths))
	}
	next, cmd := m.handleWatchChanged(changed)
	return next, tea.Batch(rearm, cmd)
}

func (m Model) handleWatchChanged(msg watch.ChangedMsg) (Model, tea.Cmd) {
	var cmds []tea.Cmd
	r := m.CurrentRects()

	if msg.ClearEditorConfigCache && m.EditorConfig != nil {
		m.EditorConfig.Clear()
		for i := range m.Tabs.Tabs {
			t := &m.Tabs.Tabs[i]
			if t.Kind == tabs.TabFile && t.Path != "" {
				t.Viewer.TabSize = m.EditorConfig.TabSize(t.Path, m.Cfg.Editor.TabSize)
			}
		}
	}

	if msg.ClearIgnoreCache && m.Repo.Enabled() {
		m.IgnoreCacheGen++
		m.Explorer.ClearIgnoredCache(m.treeViewportHeight(r))
		if ignCmd := m.checkIgnoreExpandedCmd(); ignCmd != nil {
			cmds = append(cmds, ignCmd)
		}
	}

	if msg.StatusNeeded && m.Repo.Enabled() {
		if stCmd := m.requestGitStatusCmd(); stCmd != nil {
			cmds = append(cmds, stCmd)
		}
	}

	for _, dir := range msg.ReloadDirs {
		if cmd := m.Explorer.Tree.ReloadDirCmd(dir); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	for _, tabPath := range msg.ReloadTabs {
		if cmd := m.statSingleFileTabCmd(tabPath); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	// Reload open diff tabs affected by watch events (Design D6: worktree edits may not alter index hash).
	if m.Repo.Enabled() {
		for i := range m.Tabs.Tabs {
			t := &m.Tabs.Tabs[i]
			if t.Kind != tabs.TabDiff {
				continue
			}
			if msg.IsPoll || m.diffTabAffectedByWatch(*t, msg.AffectedNFC) {
				gen := m.Tabs.NextGen()
				t.Diff.Gen = gen
				t.Diff.StatusSeq = m.StatusSeq
				cmds = append(cmds, m.fetchDiffCmd(t.Diff.Spec, gen, m.StatusSeq))
			}
		}
	}

	return m, tea.Batch(cmds...)
}

func (m Model) diffTabAffectedByWatch(t tabs.Tab, affectedNFC map[string]bool) bool {
	if len(affectedNFC) == 0 {
		return false
	}
	if affectedNFC[textenc.NormalizeNFC(filepath.Clean(t.Path))] {
		return true
	}
	if ev, err := filepath.EvalSymlinks(t.Path); err == nil {
		if affectedNFC[textenc.NormalizeNFC(filepath.Clean(ev))] {
			return true
		}
	}
	return false
}

func (m Model) buildClassifyContext() watch.ClassifyContext {
	expanded := make(map[string]bool)
	if m.Explorer.Tree != nil {
		for _, d := range m.Explorer.Tree.ExpandedDirs() {
			expanded[filepath.Clean(d)] = true
		}
	}
	openTabs := make(map[string]bool)
	for _, t := range m.Tabs.Tabs {
		if t.Path != "" {
			openTabs[filepath.Clean(t.Path)] = true
		}
	}
	return watch.ClassifyContext{
		RootDir:      m.RootDir,
		RepoRoot:     m.Repo.RepoRoot,
		GitDir:       m.Repo.GitDir,
		ExpandedDirs: expanded,
		OpenTabs:     openTabs,
	}
}

func (m Model) openFileTabPaths() []string {
	var paths []string
	for _, t := range m.Tabs.Tabs {
		if t.Kind == tabs.TabFile && t.Path != "" {
			paths = append(paths, t.Path)
		}
	}
	return paths
}

func (m Model) handleFocusMsg() (Model, tea.Cmd) {
	var cmds []tea.Cmd
	if m.Repo.Enabled() {
		if stCmd := m.requestGitStatusCmd(); stCmd != nil {
			cmds = append(cmds, stCmd)
		}
	}
	if m.Explorer.Tree != nil {
		cmds = append(cmds, m.Explorer.Tree.ReloadExpandedCmd())
	}
	if statCmd := m.statOpenFileTabsCmd(); statCmd != nil {
		cmds = append(cmds, statCmd)
	}
	if m.Repo.Enabled() {
		for i := range m.Tabs.Tabs {
			t := &m.Tabs.Tabs[i]
			if t.Kind == tabs.TabDiff {
				gen := m.Tabs.NextGen()
				t.Diff.Gen = gen
				t.Diff.StatusSeq = m.StatusSeq
				cmds = append(cmds, m.fetchDiffCmd(t.Diff.Spec, gen, m.StatusSeq))
			}
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) statOpenFileTabsCmd() tea.Cmd {
	var cmds []tea.Cmd
	for _, t := range m.Tabs.Tabs {
		if t.Kind == tabs.TabFile && t.Path != "" {
			cmds = append(cmds, m.statSingleFileTabCmd(t.Path))
		}
	}
	return tea.Batch(cmds...)
}

func (m Model) statSingleFileTabCmd(absPath string) tea.Cmd {
	if absPath == "" {
		return nil
	}
	return func() tea.Msg {
		info, err := os.Stat(absPath)
		if err != nil {
			if os.IsNotExist(err) {
				return FileStatMsg{Path: absPath, Exists: false}
			}
			return nil
		}
		return FileStatMsg{
			Path:    absPath,
			Exists:  true,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		}
	}
}

func (m Model) handleFileStat(msg FileStatMsg) (Model, tea.Cmd) {
	idx := m.Tabs.FindFile(msg.Path)
	if idx < 0 {
		return m, nil
	}
	tab := &m.Tabs.Tabs[idx]

	if !msg.Exists {
		// File deleted on disk: keep last loaded content, mark Deleted for strikethrough + "(削除済み)".
		tab.Deleted = true
		return m, nil
	}

	// File exists: reload if previously deleted (recreated!) or if size/mtime changed.
	recreated := tab.Deleted
	changed := msg.Size != tab.Viewer.Size || !msg.ModTime.Equal(tab.Viewer.ModTime)
	if recreated {
		tab.Deleted = false
	}
	if recreated || changed {
		gen := m.Tabs.NextGen()
		tab.Viewer.Gen = gen
		return m, m.loadFileCmdWithGen(tab.Path, gen)
	}
	return m, nil
}

func (m *Model) recordError(err error) tea.Cmd {
	if err == nil {
		return nil
	}
	toastLine, fullDetail := git.FormatError(err)
	m.ErrorCount++
	m.LastErrorDetail = fullDetail
	if m.Logger != nil {
		m.Logger.Logf("git error (#%d): %s", m.ErrorCount, fullDetail)
	}
	var toastCmd tea.Cmd
	m.Toast, toastCmd = m.Toast.Show(toastLine, overlay.ToastError)
	return toastCmd
}

func (m Model) isGitBusy() bool {
	if m.GitRunner != nil && m.GitRunner.InFlight() > 0 {
		return true
	}
	if m.WriteQueue != nil && m.WriteQueue.InFlight() > 0 {
		return true
	}
	if m.StatusSched != nil && m.StatusSched.Running() {
		return true
	}
	return false
}

func (m *Model) ensureSpinnerCmd() tea.Cmd {
	if m.spinnerActive {
		return nil
	}
	m.spinnerActive = true
	return tea.Tick(spinnerTickInterval, func(time.Time) tea.Msg {
		return GitSpinnerTickMsg{}
	})
}

func (m Model) currentGitInfo() statusbar.GitInfo {
	return statusbar.GitInfo{
		Enabled:      m.Repo.Enabled(),
		Branch:       m.GitStatus.Branch,
		Busy:         m.isGitBusy(),
		SpinnerFrame: m.spinnerFrame,
		ErrorCount:   m.ErrorCount,
	}
}

func (m Model) lookupTabGitStatus(absPath string) git.FileStatus {
	if !m.Repo.Enabled() || absPath == "" {
		return git.StatusNone
	}
	nfc := m.absToRepoNFC(absPath)
	if nfc == "" {
		return git.StatusNone
	}
	if st, ok := m.GitStatus.FileStatuses[nfc]; ok {
		return st
	}
	return git.StatusNone
}

func (m Model) breadcrumbRelPath(absPath string) string {
	if m.Repo.Enabled() {
		if rel := m.absToRepoNFC(absPath); rel != "" {
			return rel
		}
	}
	return relToRoot(m.RootDir, absPath)
}

func (m *Model) refreshOpenTabRelPaths() {
	for i := range m.Tabs.Tabs {
		t := &m.Tabs.Tabs[i]
		if t.Path == "" {
			continue
		}
		rel := m.breadcrumbRelPath(t.Path)
		if t.Kind == tabs.TabDiff {
			t.Diff.RelPath = rel
		} else {
			t.Viewer.RelPath = rel
		}
	}
}

func (m Model) absToRepoRaw(absPath string) string {
	if !m.Repo.Enabled() || absPath == "" {
		return ""
	}
	// First check relative to RootDir using precomputed RootPrefixInRepo (handles macOS /var symlinks).
	if rel, err := filepath.Rel(m.RootDir, absPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		relSlash := filepath.ToSlash(rel)
		if relSlash == "." {
			return m.RootPrefixInRepo
		}
		if m.RootPrefixInRepo != "" {
			return path.Join(m.RootPrefixInRepo, relSlash)
		}
		return relSlash
	}
	// Fallback: direct relative to RepoRoot.
	if rel, err := filepath.Rel(m.Repo.RepoRoot, absPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	return ""
}

func (m Model) absToRepoNFC(absPath string) string {
	raw := m.absToRepoRaw(absPath)
	if raw == "" {
		return ""
	}
	return textenc.NormalizeNFC(raw)
}

func (m Model) absPathFromRepoRel(repoRelRaw string) string {
	cleanSlash := strings.TrimPrefix(filepath.ToSlash(repoRelRaw), "./")
	if m.RootPrefixInRepo == "" {
		return filepath.Join(m.RootDir, filepath.FromSlash(cleanSlash))
	}
	prefix := m.RootPrefixInRepo + "/"
	if strings.HasPrefix(cleanSlash, prefix) {
		sub := strings.TrimPrefix(cleanSlash, prefix)
		return filepath.Join(m.RootDir, filepath.FromSlash(sub))
	}
	if cleanSlash == m.RootPrefixInRepo {
		return m.RootDir
	}
	return filepath.Join(m.Repo.RepoRoot, filepath.FromSlash(cleanSlash))
}

func computeRootPrefixInRepo(rootDir, repoRoot string) string {
	evalRoot := rootDir
	if ev, err := filepath.EvalSymlinks(rootDir); err == nil {
		evalRoot = ev
	}
	evalRepo := repoRoot
	if ev, err := filepath.EvalSymlinks(repoRoot); err == nil {
		evalRepo = ev
	}
	rel, err := filepath.Rel(evalRepo, evalRoot)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return strings.Trim(filepath.ToSlash(rel), "/")
}
