package app

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/overlay"
	"github.com/sudabon/codeview/internal/textenc"
)

const maxDiscardDialogItems = 10

type confirmActionKind int

const (
	confirmNone confirmActionKind = iota
	confirmDiscard
	confirmStageConflict
)

type pendingConfirmAction struct {
	id           string
	kind         confirmActionKind
	discardItems []git.SCMItem
	stagePaths   []string
}

func (m *Model) nextConfirmID(prefix string) string {
	m.confirmSeq++
	return fmt.Sprintf("%s-%d", prefix, m.confirmSeq)
}

func (m *Model) openConfirmDialog(pending pendingConfirmAction, title string, body []string) {
	m.pendingConfirm = &pending
	m.prevFocus = m.Focus
	m.Confirm = m.Confirm.Open(
		pending.id,
		title,
		body,
		m.Cat.T(i18n.KeyConfirmOK),
		m.Cat.T(i18n.KeyConfirmCancel),
	)
	m.Focus = FocusOverlay
}

// buildDiscardConfirmContent formats the title and body lines for the discard confirmation dialog
// (SPEC source-control: up to 10 paths, "ほか n 件" overflow line, "この操作は元に戻せません",
// and total count in title when discarding all).
func (m Model) buildDiscardConfirmContent(items []git.SCMItem, all bool) (title string, body []string) {
	if all {
		title = m.Cat.Tf(i18n.KeyConfirmDiscardAllTitle, len(items))
	} else {
		title = m.Cat.T(i18n.KeyConfirmDiscardTitle)
	}

	limit := min(len(items), maxDiscardDialogItems)
	body = make([]string, 0, limit+3)
	for i := 0; i < limit; i++ {
		label := textenc.SanitizeSingleLine(items[i].NFCPath)
		if label == "" {
			label = textenc.SanitizeSingleLine(items[i].Path)
		}
		body = append(body, "  "+label)
	}
	if extra := len(items) - limit; extra > 0 {
		body = append(body, "  "+m.Cat.Tf(i18n.KeyConfirmDiscardMore, extra))
	}
	body = append(body, "")
	body = append(body, m.Cat.T(i18n.KeyConfirmDiscardWarning))
	return title, body
}

func (m *Model) requestDiscard(items []git.SCMItem, all bool) tea.Cmd {
	if !m.Repo.Enabled() || len(items) == 0 {
		return nil
	}
	title, body := m.buildDiscardConfirmContent(items, all)
	itemsCopy := append([]git.SCMItem(nil), items...)
	m.openConfirmDialog(pendingConfirmAction{
		id:           m.nextConfirmID("discard"),
		kind:         confirmDiscard,
		discardItems: itemsCopy,
	}, title, body)
	return nil
}

func (m *Model) requestStageItems(items []git.SCMItem, section git.SCMSection) tea.Cmd {
	if !m.Repo.Enabled() || len(items) == 0 {
		return nil
	}
	paths := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	hasConflictMarkers := false
	for _, it := range items {
		if it.Path == "" || seen[it.Path] {
			continue
		}
		seen[it.Path] = true
		paths = append(paths, it.Path)
		if section == git.SectionMerge || it.Section == git.SectionMerge {
			abs := m.absPathFromRepoRel(it.Path)
			if has, err := viewer.FileHasConflictMarkers(abs); err == nil && has {
				hasConflictMarkers = true
			}
		}
	}
	if len(paths) == 0 {
		return nil
	}

	if hasConflictMarkers {
		m.openConfirmDialog(pendingConfirmAction{
			id:         m.nextConfirmID("conflict-stage"),
			kind:       confirmStageConflict,
			stagePaths: paths,
		},
			m.Cat.T(i18n.KeyConfirmConflictStageTitle),
			[]string{m.Cat.T(i18n.KeyConfirmConflictStageBody)},
		)
		return nil
	}

	return m.enqueueStagePaths(paths)
}

func (m *Model) requestStageConflictFile(absPath string) tea.Cmd {
	if !m.Repo.Enabled() || absPath == "" {
		return nil
	}
	relRaw := m.absToRepoRaw(absPath)
	if relRaw == "" {
		return nil
	}
	hasMarkers, err := viewer.FileHasConflictMarkers(absPath)
	if err == nil && hasMarkers {
		m.openConfirmDialog(pendingConfirmAction{
			id:         m.nextConfirmID("conflict-stage"),
			kind:       confirmStageConflict,
			stagePaths: []string{relRaw},
		},
			m.Cat.T(i18n.KeyConfirmConflictStageTitle),
			[]string{m.Cat.T(i18n.KeyConfirmConflictStageBody)},
		)
		return nil
	}
	return m.enqueueStagePaths([]string{relRaw})
}

func (m *Model) enqueueStagePaths(paths []string) tea.Cmd {
	if !m.Repo.Enabled() || m.WriteQueue == nil || len(paths) == 0 {
		return nil
	}
	ch := m.WriteQueue.Enqueue(git.WriteRequest{
		Kind:     git.OpStage,
		RepoRoot: m.Repo.RepoRoot,
		Paths:    paths,
	})
	return tea.Batch(waitWriteOpCmd(ch), m.ensureSpinnerCmd())
}

func (m *Model) enqueueUnstagePaths(paths []string) tea.Cmd {
	if !m.Repo.Enabled() || m.WriteQueue == nil || len(paths) == 0 {
		return nil
	}
	var branch *git.BranchInfo
	if m.GitStatus.Branch.OID != "" {
		b := m.GitStatus.Branch
		branch = &b
	}
	ch := m.WriteQueue.Enqueue(git.WriteRequest{
		Kind:     git.OpUnstage,
		RepoRoot: m.Repo.RepoRoot,
		Paths:    paths,
		Branch:   branch,
	})
	return tea.Batch(waitWriteOpCmd(ch), m.ensureSpinnerCmd())
}

func (m *Model) enqueueDiscardItems(items []git.SCMItem) tea.Cmd {
	if !m.Repo.Enabled() || m.WriteQueue == nil || len(items) == 0 {
		return nil
	}
	ch := m.WriteQueue.EnqueueDiscard(git.DiscardRequest{
		RepoRoot:        m.Repo.RepoRoot,
		Items:           items,
		BackupOnDiscard: m.Cfg.SCM.BackupOnDiscard,
		BackupOpts: git.BackupOptions{
			RepoRoot:  m.Repo.RepoRoot,
			StateHome: m.StateHome,
			Now:       m.Now,
		},
		Trasher: m.Trasher,
	})
	return tea.Batch(waitWriteOpCmd(ch), m.ensureSpinnerCmd())
}

func waitWriteOpCmd(ch <-chan git.OpDoneMsg) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		return <-ch
	}
}

func (m Model) handleConfirmResult(res overlay.ConfirmResultMsg) (Model, tea.Cmd) {
	pending := m.pendingConfirm
	m.pendingConfirm = nil
	if pending == nil || pending.id != res.ID || !res.OK {
		return m, nil
	}

	switch pending.kind {
	case confirmDiscard:
		return m, m.enqueueDiscardItems(pending.discardItems)
	case confirmStageConflict:
		return m, m.enqueueStagePaths(pending.stagePaths)
	}
	return m, nil
}

func (m Model) handleGitOpDone(msg git.OpDoneMsg) (Model, tea.Cmd) {
	var cmds []tea.Cmd

	if msg.Err != nil {
		cmds = append(cmds, m.recordError(msg.Err))
	} else if msg.Kind == git.OpDiscardTracked {
		var toastText string
		if msg.BackupDir != "" {
			toastText = m.Cat.Tf(i18n.KeyToastDiscardBackupSaved, msg.BackupDir)
		} else {
			toastText = m.Cat.T(i18n.KeyToastDiscarded)
		}
		var toastCmd tea.Cmd
		m.Toast, toastCmd = m.Toast.Show(toastText, overlay.ToastSuccess)
		cmds = append(cmds, toastCmd)
	}

	// Mark open diff tabs to force-refetch once the post-write status arrives (Task 3.6).
	m.forceDiffRefresh = true
	if stCmd := m.requestGitStatusCmd(); stCmd != nil {
		cmds = append(cmds, stCmd)
	}
	// Reload open file tabs whose worktree content may have changed on discard.
	if msg.Kind == git.OpDiscardTracked {
		if statCmd := m.statOpenFileTabsCmd(); statCmd != nil {
			cmds = append(cmds, statCmd)
		}
	}
	return m, tea.Batch(cmds...)
}
