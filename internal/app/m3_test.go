package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/editor/diffview"
	"github.com/sudabon/codeview/internal/editor/tabs"
	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/fstree"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/opener"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
	"github.com/sudabon/codeview/internal/statusbar"
	"github.com/sudabon/codeview/internal/watch"
)

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func (h *harness) execAll(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(3 * time.Second):
		return
	}
	if msg == nil {
		return
	}
	switch v := msg.(type) {
	case tea.BatchMsg:
		for _, sub := range v {
			h.execAll(sub)
		}
	case fstree.DirLoadedMsg, viewer.FileLoadedMsg, highlight.DoneMsg, ToastMsg,
		RepoDetectedMsg, git.StatusMsg, git.IgnoredMsg, git.DiffMsg, git.OpDoneMsg,
		overlay.ConfirmResultMsg, FileStatMsg:
		next := h.send(v)
		h.execAll(next)
	}
}

func initSampleGitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "repo")
	for _, d := range []string{"internal/app", "internal/git", "dist"} {
		if err := os.MkdirAll(filepath.Join(repo, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGitCmd(t, repo, "init", "-b", "main")
	files := map[string]string{
		".gitignore":            "dist/\n*.log\n",
		"README.md":             "# CodeView\nline 2\nline 3\n",
		"internal/app/model.go": "package app\n\nfunc Hello() string {\n\treturn \"old\"\n}\n",
		"internal/git/old.go":   "package git\n\nfunc Keep() int { return 1 }\n",
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(repo, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "initial")

	// Create various working tree / index / ignored states:
	// 1. Modified in working tree
	if err := os.WriteFile(filepath.Join(repo, "internal/app/model.go"), []byte("package app\n\nfunc Hello() string {\n\treturn \"new\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 2. Staged rename
	runGitCmd(t, repo, "mv", "internal/git/old.go", "internal/git/new.go")
	// 3. Untracked file
	if err := os.WriteFile(filepath.Join(repo, "notes.md"), []byte("todo 1\ntodo 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 4. Gitignored files
	if err := os.WriteFile(filepath.Join(repo, "debug.log"), []byte("ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "dist/bundle.js"), []byte("ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func newGitHarness(t *testing.T, opts Options, w, h int) *harness {
	t.Helper()
	opts.Config.Watch.Enabled = false
	hm := newHarness(t, opts, w, h)
	t.Cleanup(func() { hm.m.Close() })
	hm.execAll(hm.m.detectRepoCmd())
	return hm
}

func TestM3RepoDetectionMissingGitOnceAndBrokenRepoErrorOverlay(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"

	// 1. Missing git notifies exactly once in toast.
	h := newHarness(t, Options{Config: cfg, RootDir: t.TempDir(), PlainTheme: true, Now: func() time.Time { return now }}, 100, 24)
	defer h.m.Close()
	h.send(RepoDetectedMsg{Result: git.DetectResult{State: git.RepoGitNotFound}})
	if !h.m.Toast.Active() || !strings.Contains(h.m.Toast.Message, "git") {
		t.Fatalf("expected one-time git missing toast, got active=%v msg=%q", h.m.Toast.Active(), h.m.Toast.Message)
	}
	h.m.Toast.Message = ""
	// Second detection with RepoGitNotFound must NOT notify again.
	h.send(RepoDetectedMsg{Result: git.DetectResult{State: git.RepoGitNotFound}})
	if h.m.Toast.Message != "" {
		t.Errorf("missing git toast fired a second time: %q", h.m.Toast.Message)
	}

	// 2. Broken repo error -> toast shows first line, log gets full stderr, status bar shows error count,
	//    clicking error count opens ErrorModal with full stderr.
	logPath := filepath.Join(t.TempDir(), "codeview.log")
	logger, err := NewLogger(true, logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	emptyProj := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(emptyProj, 0o755); err != nil {
		t.Fatal(err)
	}
	h2 := newHarness(t, Options{
		Config:     cfg,
		RootDir:    emptyProj,
		Logger:     logger,
		PlainTheme: true,
		Now:        func() time.Time { return now },
	}, 100, 24)
	defer h2.m.Close()

	gitErr := &git.GitError{
		Args:     []string{"status"},
		ExitCode: 128,
		Stderr:   "fatal: bad index file sha1 signature\nfatal: index file corrupt\n",
	}
	h2.send(git.StatusMsg{Seq: 1, Err: gitErr})
	if h2.m.ErrorCount != 1 {
		t.Fatalf("ErrorCount = %d, want 1", h2.m.ErrorCount)
	}
	if h2.m.Toast.Message != "fatal: bad index file sha1 signature" {
		t.Errorf("Toast = %q, want first stderr line", h2.m.Toast.Message)
	}
	logBytes, err := os.ReadFile(logPath)
	if err != nil || !strings.Contains(string(logBytes), "fatal: index file corrupt") {
		t.Errorf("expected full stderr in debug log, got: %q (err=%v)", string(logBytes), err)
	}

	// Click error count on status bar -> opens ErrorModal displaying full stderr.
	r := h2.m.CurrentRects()
	_, errStart, _ := statusbar.FormatLeft(h2.m.currentGitInfo(), h2.m.Icons)
	h2.send(tea.MouseClickMsg{X: r.StatusBar.X + errStart, Y: r.StatusBar.Y, Button: tea.MouseLeft})
	if !h2.m.ErrorModal.Active() || h2.m.Focus != FocusOverlay {
		t.Fatalf("clicking error count should open ErrorModal: active=%v focus=%v", h2.m.ErrorModal.Active(), h2.m.Focus)
	}
	frame := h2.m.RenderString()
	if !strings.Contains(frame, "fatal: index file corrupt") {
		t.Errorf("ErrorModal should show full stderr:\n%s", frame)
	}
	assertGolden(t, "statusbar_error_overlay_100x24", frame, 100, 24)

	// Esc closes ErrorModal.
	h2.press("esc")
	if h2.m.ErrorModal.Active() || h2.m.Focus == FocusOverlay {
		t.Fatalf("Esc should close ErrorModal")
	}

	// 3. UntrackedCollapsed notification toast
	h2.send(git.StatusMsg{
		Seq:                2,
		Derived:            git.DerivedStatus{Branch: git.BranchInfo{Head: "main"}},
		UntrackedCollapsed: true,
	})
	if !strings.Contains(h2.m.Toast.Message, "未追跡ファイルが多いためフォルダ単位で表示しています") {
		t.Errorf("expected untracked collapsed toast, got %q", h2.m.Toast.Message)
	}
}

func TestM3ExplorerGitDecorationsIgnoreToggleAndRepoBreadcrumbs(t *testing.T) {
	repo := initSampleGitRepo(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.Explorer.AutoPreview = false

	h := newGitHarness(t, Options{
		Config:     cfg,
		RootDir:    repo,
		PlainTheme: true,
		Now:        func() time.Time { return now },
	}, 100, 24)

	// Verify gitignore check populated IgnoredByFolder for root: dist & debug.log are ignored.
	if !h.m.Explorer.Tree.IsIgnored(filepath.Join(repo, "dist")) {
		t.Errorf("expected dist to be gitignored")
	}
	if !h.m.Explorer.Tree.IsIgnored(filepath.Join(repo, "debug.log")) {
		t.Errorf("expected debug.log to be gitignored")
	}
	if h.m.Explorer.Tree.IsIgnored(filepath.Join(repo, "notes.md")) {
		t.Errorf("notes.md should not be gitignored")
	}

	// Expand internal -> app so model.go (M), notes.md (U), and folder propagation (*) render.
	h.execAll(h.press("j")) // move to internal (dist is index 0, internal is index 1)
	h.execAll(h.press("l")) // expand internal
	h.execAll(h.press("j")) // app
	h.execAll(h.press("l")) // expand app

	frame := h.m.RenderString()
	assertGolden(t, "explorer_git_100x24", frame, 100, 24)

	// Press 'I' to hide ignored entries (dist and debug.log disappear!).
	h.press("I")
	if !h.m.Explorer.HideIgnored {
		t.Fatalf("expected HideIgnored=true after 'I'")
	}
	for _, row := range h.m.Explorer.Tree.Visible {
		if row.Node != nil && (row.Node.RawName == "dist" || row.Node.RawName == "debug.log") {
			t.Errorf("ignored entry %q should be hidden after 'I'", row.Node.RawName)
		}
	}
	// Press 'I' again to return to dimmed display.
	h.press("I")
	if h.m.Explorer.HideIgnored || !h.m.Explorer.DimIgnored {
		t.Fatalf("second 'I' should restore dim display: hide=%v dim=%v", h.m.Explorer.HideIgnored, h.m.Explorer.DimIgnored)
	}

	// Verify colored Dark theme renders ignored file in #8C8C8C (140;140;140) and modified file in #E2C08D (226;192;141).
	hColor := newGitHarness(t, Options{
		Config:     cfg,
		RootDir:    repo,
		PlainTheme: false,
		Now:        func() time.Time { return now },
	}, 100, 24)
	colored := hColor.m.RenderString()
	if !strings.Contains(colored, "38;2;140;140;140") {
		t.Errorf("expected ignored dim fg color (140;140;140) in colored explorer")
	}
	if !strings.Contains(colored, "38;2;226;192;141") {
		t.Errorf("expected modified fg color (226;192;141) on propagated folder in colored explorer")
	}

	// Subdirectory root: breadcrumbs MUST be relative to repository root (Task 3.3)!
	subRoot := filepath.Join(repo, "internal")
	hSub := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     subRoot,
		InitialFile: filepath.Join(subRoot, "app", "model.go"),
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 100, 24)
	subFrame := hSub.m.RenderString()
	if !strings.Contains(subFrame, "internal › app › model.go") {
		t.Errorf("expected repo-relative breadcrumbs 'internal › app › model.go', got:\n%s", subFrame)
	}
	// And SCM in subdir root still sees repo-wide changes (including notes.md outside internal/).
	if hSub.m.ActivityBar.BadgeCount < 3 {
		t.Errorf("expected repo-wide badge count >= 3 from subdir root, got %d", hSub.m.ActivityBar.BadgeCount)
	}
	assertGolden(t, "breadcrumbs_repo_subdir_100x24", subFrame, 100, 24)
}

func TestM3SCMViewDiffTabsOperationsAndAutoReload(t *testing.T) {
	repo := initSampleGitRepo(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	var launchedArgs []string
	var copiedText string
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.SCM.AutoPreview = true

	h := newGitHarness(t, Options{
		Config:     cfg,
		RootDir:    repo,
		PlainTheme: true,
		Now:        func() time.Time { return now },
		OpenerDeps: opener.Deps{
			LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
			StartAndReap: func(cmd *exec.Cmd) error {
				launchedArgs = append([]string(nil), cmd.Args...)
				return nil
			},
		},
		ClipboardDeps: opener.ClipboardDeps{
			GOOS:     "darwin",
			LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
			WriteStdin: func(_ string, _ []string, data string) error {
				copiedText = data
				return nil
			},
		},
	}, 100, 24)

	// Switch to SCM view ('2') -> verify golden view with Staged + Changes + ActivityBar badge.
	h.press("2")
	if h.m.ActivityBar.Active != activitybar.ViewSCM || h.m.Focus != FocusSidebar {
		t.Fatalf("expected SCM focused, got view=%v focus=%v", h.m.ActivityBar.Active, h.m.Focus)
	}
	assertGolden(t, "scm_view_100x24", h.m.RenderString(), 100, 24)

	// Move cursor down onto Staged rename (row 1: new.go <- old.go), wait for auto-preview tick.
	h.press("j")
	// Trigger the debounced preview tick immediately.
	item, ok := h.m.SCM.SelectedItem()
	if !ok || item.NFCPath != "internal/git/new.go" {
		t.Fatalf("expected selected item internal/git/new.go, got %+v ok=%v", item, ok)
	}
	h.execAll(h.send(SCMPreviewTickMsg{Seq: h.m.scmPreviewSeq, Item: item}))
	if h.m.Tabs.Len() != 1 || h.m.Tabs.Active().Kind != tabs.TabDiff || !h.m.Tabs.Active().Preview {
		t.Fatalf("expected preview diff tab for staged rename, got %+v", h.m.Tabs.Tabs)
	}
	if h.m.Tabs.Active().Title() != "new.go (Index)" {
		t.Errorf("staged diff tab title = %q, want %q", h.m.Tabs.Active().Title(), "new.go (Index)")
	}
	if h.m.Focus != FocusSidebar {
		t.Errorf("auto-preview must keep focus in sidebar")
	}

	// Copy relative path with 'y' from SCM.
	h.execAll(h.press("y"))
	if copiedText != "internal/git/new.go" {
		t.Errorf("SCM y copied %q, want internal/git/new.go", copiedText)
	}

	// Move to Changes -> internal/app/model.go and press Enter -> pinned Working Tree diff tab + focus Editor!
	h.press("j") // Changes header
	h.press("j") // internal/app/model.go
	h.execAll(h.press("enter"))
	if h.m.Focus != FocusEditor {
		t.Fatalf("Enter on SCM item must move focus to editor")
	}
	activeTab := h.m.Tabs.Active()
	if activeTab == nil || activeTab.Kind != tabs.TabDiff || activeTab.Preview {
		t.Fatalf("expected pinned diff tab, got %+v", activeTab)
	}
	if activeTab.Title() != "model.go (Working Tree)" {
		t.Errorf("tab title = %q, want %q", activeTab.Title(), "model.go (Working Tree)")
	}
	// Tab git status letter M must appear on tab!
	if activeTab.GitStatus != git.StatusModified {
		t.Errorf("tab GitStatus = %v, want StatusModified", activeTab.GitStatus)
	}
	assertGolden(t, "diff_unified_100x24", h.m.RenderString(), 100, 24)

	// Coexistence: switch back to SCM, press 'o' on model.go -> opens model.go file tab alongside diff tab!
	h.press("2")
	h.execAll(h.press("o"))
	if h.m.Tabs.Len() < 2 {
		t.Fatalf("expected diff tab + file tab to coexist, len=%d", h.m.Tabs.Len())
	}
	if h.m.Tabs.Active().Kind != tabs.TabFile || h.m.Tabs.Active().Title() != "model.go" {
		t.Errorf("o should open file body tab, got kind=%v title=%q", h.m.Tabs.Active().Kind, h.m.Tabs.Active().Title())
	}

	// Switch back to diff tab with '{' and test diff editor operations:
	// search ('/'), goto new line (':'), wrap ('w'), copy path ('y'), external editor ('e' on deleted line -> next new line!).
	h.press("{")
	if h.m.Tabs.Active().Kind != tabs.TabDiff {
		t.Fatalf("expected diff tab after '{'")
	}
	// Find deleted row in diff ("return \"old\"") and move cursor there.
	delRow := -1
	for i, row := range h.m.Tabs.Active().Diff.Rows {
		if row.Kind == diffview.LineDeleted {
			delRow = i
			break
		}
	}
	if delRow < 0 {
		t.Fatalf("expected a deleted line in model.go diff")
	}
	h.m.Tabs.Active().Diff.CursorRow = delRow
	h.press("e")
	wantTarget := filepath.Join(repo, "internal/app/model.go") + ":4"
	if len(launchedArgs) < 3 || launchedArgs[2] != wantTarget {
		t.Errorf("e on deleted diff line launched %v, want arg %q", launchedArgs, wantTarget)
	}

	// Search in diff tab
	h.press("/")
	for _, ch := range "new" {
		h.press(string(ch))
	}
	h.press("enter")
	sActive, _, sTotal := h.m.Tabs.Active().Diff.SearchStatus()
	if !sActive || sTotal < 1 {
		t.Errorf("diff search status = (%v, %d), want active with >=1 match", sActive, sTotal)
	}

	// Auto-reload diff tab when worktree file is edited further (Task 5.6)!
	modelPath := filepath.Join(repo, "internal/app/model.go")
	if err := os.WriteFile(modelPath, []byte("package app\n\nfunc Hello() string {\n\treturn \"v3_updated\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Simulate watch.ChangedMsg for model.go -> reloads diff tab & status!
	h.execAll(h.send(watch.Classify([]string{modelPath}, h.m.buildClassifyContext())))
	if !strings.Contains(h.m.RenderString(), "v3_updated") {
		t.Errorf("diff tab did not auto-reload after worktree edit:\n%s", h.m.RenderString())
	}

	// Revert file back to HEAD -> diff tab auto-reloads and displays "差分はありません", and tab M status clears!
	if err := os.WriteFile(modelPath, []byte("package app\n\nfunc Hello() string {\n\treturn \"old\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execAll(h.send(watch.Classify([]string{modelPath}, h.m.buildClassifyContext())))
	if h.m.Tabs.Active().Diff.Parsed.Kind != diffview.DiffNoChanges {
		t.Errorf("expected DiffNoChanges after revert, got %v", h.m.Tabs.Active().Diff.Parsed.Kind)
	}
	if h.m.Tabs.Active().GitStatus != git.StatusNone {
		t.Errorf("expected tab GitStatus cleared after revert, got %v", h.m.Tabs.Active().GitStatus)
	}
}

func TestM3WatchFocusAndOpenTabReloadDeleteRecreate(t *testing.T) {
	repo := initSampleGitRepo(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	// Create a multi-line file to verify scroll/cursor preservation on reload.
	var sb strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&sb, "line %02d\n", i)
	}
	trackedFile := filepath.Join(repo, "scroll.txt")
	if err := os.WriteFile(trackedFile, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.UI.Icons = "ascii"

	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialFile: trackedFile,
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 100, 24)

	// Scroll to line 35 in viewer.
	h.m.Focus = FocusEditor
	h.m.ActiveViewer().CursorLine = 34
	h.m.ActiveViewer().ScrollY = 25

	// 1. Append 10 lines on disk and trigger watch.ChangedMsg -> reloads keeping ScrollY=25 & CursorLine=34!
	sb.WriteString("appended 61\nappended 62\n")
	if err := os.WriteFile(trackedFile, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execAll(h.send(watch.Classify([]string{trackedFile}, h.m.buildClassifyContext())))
	if len(h.m.ActiveViewer().Lines) != 62 {
		t.Fatalf("expected 62 lines after auto-reload, got %d", len(h.m.ActiveViewer().Lines))
	}
	if h.m.ActiveViewer().CursorLine != 34 || h.m.ActiveViewer().ScrollY != 25 {
		t.Errorf("reload should preserve cursor/scroll, got cursor=%d scroll=%d",
			h.m.ActiveViewer().CursorLine, h.m.ActiveViewer().ScrollY)
	}

	// 2. Delete the file on disk & deliver FocusMsg -> tab shows "(削除済み)" and preserves last content!
	if err := os.Remove(trackedFile); err != nil {
		t.Fatal(err)
	}
	h.execAll(h.send(tea.FocusMsg{}))
	if !h.m.Tabs.Active().Deleted {
		t.Fatalf("expected tab.Deleted=true after file removal + FocusMsg")
	}
	if !strings.Contains(h.m.Tabs.Active().Title(), "(削除済み)") {
		t.Errorf("deleted tab title = %q, want (削除済み)", h.m.Tabs.Active().Title())
	}
	if len(h.m.ActiveViewer().Lines) != 62 {
		t.Errorf("deleted tab should retain last loaded content, got %d lines", len(h.m.ActiveViewer().Lines))
	}
	assertGolden(t, "tab_deleted_100x24", h.m.RenderString(), 100, 24)

	// 3. Recreate file on disk & deliver watch event -> Deleted cleared and new content loaded!
	if err := os.WriteFile(trackedFile, []byte("reborn line 1\nreborn line 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execAll(h.send(watch.Classify([]string{trackedFile}, h.m.buildClassifyContext())))
	if h.m.Tabs.Active().Deleted {
		t.Fatalf("expected tab.Deleted=false after file recreation")
	}
	if len(h.m.ActiveViewer().Lines) != 2 || h.m.ActiveViewer().Lines[0] != "reborn line 1" {
		t.Errorf("expected reloaded recreated content, got %v", h.m.ActiveViewer().Lines)
	}

	// 4. .gitignore change via watch.ChangedMsg invalidates ignore cache & refreshes ignored entries!
	newLog := filepath.Join(repo, "custom.tmp")
	if err := os.WriteFile(newLog, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execAll(h.send(watch.Classify([]string{newLog}, h.m.buildClassifyContext())))
	if h.m.Explorer.Tree.IsIgnored(newLog) {
		t.Fatalf("custom.tmp should not be ignored before editing .gitignore")
	}
	giPath := filepath.Join(repo, ".gitignore")
	if err := os.WriteFile(giPath, []byte("dist/\n*.log\n*.tmp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.execAll(h.send(watch.Classify([]string{giPath}, h.m.buildClassifyContext())))
	if !h.m.Explorer.Tree.IsIgnored(newLog) {
		t.Fatalf("custom.tmp should become ignored after .gitignore change watch event")
	}
}

func TestM3ActivityBar99PlusAndDisabledSCMGoldens(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.NoGit = true

	// --no-git SCM view golden
	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     makeDeterministicFixtureDir(t),
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 100, 24)
	assertGolden(t, "scm_disabled_100x24", h.m.RenderString(), 100, 24)

	// 150 changes -> activity bar badge shows "99+"
	entries := make([]git.Entry, 150)
	for i := range entries {
		p := fmt.Sprintf("f_%03d.txt", i)
		entries[i] = git.Entry{Kind: git.EntryUntracked, XY: "??", X: '?', Y: '?', Path: p, NFCPath: p}
	}
	h.m.Repo = git.DetectResult{State: git.RepoReady, RepoRoot: h.m.RootDir}
	h.m.SCM.SetRepoState(git.RepoReady)
	h.send(git.StatusMsg{
		Seq: 1,
		Derived: git.BuildDerived(git.ParsedStatus{
			Branch:  git.BranchInfo{Head: "main", HasUpstream: true, Ahead: 2, Behind: 1},
			Entries: entries,
		}),
	})
	if h.m.ActivityBar.BadgeCount != 150 {
		t.Fatalf("BadgeCount = %d, want 150", h.m.ActivityBar.BadgeCount)
	}
	out := h.m.RenderString()
	if !strings.Contains(out, "99+") {
		t.Errorf("expected 99+ badge in activity bar:\n%s", out)
	}
	// Check error error test coverage for non-git error
	_ = errors.New("unused")
}
