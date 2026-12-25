package app

import (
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
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/sidebar/activitybar"
	"github.com/sudabon/codeview/internal/sidebar/scm"
	"github.com/sudabon/codeview/internal/trash"
)

func createRealConflictRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "conflict-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "service.go"), []byte("package svc\n\nfunc Mode() string {\n\treturn \"base\"\n}\n\nfunc Value() int {\n\treturn 0\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "base")

	runGitCmd(t, repo, "checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(repo, "service.go"), []byte("package svc\n\nfunc Mode() string {\n\treturn \"feature\"\n}\n\nfunc Value() int {\n\treturn 2\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "feature")

	runGitCmd(t, repo, "checkout", "main")
	if err := os.WriteFile(filepath.Join(repo, "service.go"), []byte("package svc\n\nfunc Mode() string {\n\treturn \"main\"\n}\n\nfunc Value() int {\n\treturn 1\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "main")

	// Trigger a real merge conflict (exit code 1 is expected).
	cmd := exec.Command("git", "merge", "feature")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("expected merge conflict, but merge succeeded:\n%s", string(out))
	}
	return repo
}

func pressKeyExec(h *harness, s string) {
	cmd := h.press(s)
	h.execAll(cmd)
}

func TestM4ConfirmDialogOperationsAndGolden(t *testing.T) {
	repo := initSampleGitRepo(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"

	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
		StateHome:   t.TempDir(),
		Trasher:     trash.Func(func(p string) error { return os.Remove(p) }),
	}, 100, 24)

	// Move cursor to modified model.go in Changes section.
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowItem && r.Section == git.SectionChanges && r.Item.Path == "internal/app/model.go" {
			h.m.SCM.Cursor = i
			break
		}
	}

	// Press 'd' to open discard confirm dialog.
	pressKeyExec(h, "d")
	if !h.m.Confirm.Active() || h.m.Focus != FocusOverlay || h.m.Confirm.SelectedOK() {
		t.Fatalf("expected active confirm dialog defaulting to Cancel: active=%v focus=%v selectedOK=%v",
			h.m.Confirm.Active(), h.m.Focus, h.m.Confirm.SelectedOK())
	}

	// Golden test for Confirm dialog (Task 2.1).
	assertGolden(t, "confirm_dialog_100x24", h.m.RenderString(), 100, 24)

	// Sidebar navigation keys are blocked while confirm dialog is active.
	prevCursor := h.m.SCM.Cursor
	pressKeyExec(h, "j")
	if h.m.SCM.Cursor != prevCursor {
		t.Fatal("sidebar moved while confirm dialog was open")
	}

	// Immediate Enter cancels and leaves model.go untouched.
	pressKeyExec(h, "enter")
	if h.m.Confirm.Active() || h.m.Focus != FocusSidebar {
		t.Fatalf("expected dialog closed and focus restored: active=%v focus=%v", h.m.Confirm.Active(), h.m.Focus)
	}
	body, err := os.ReadFile(filepath.Join(repo, "internal/app/model.go"))
	if err != nil || !strings.Contains(string(body), `"new"`) {
		t.Fatalf("model.go should remain modified after Enter cancel: %q (err=%v)", string(body), err)
	}
}

func TestM4DiscardConfirm15ItemsGolden(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "repo15")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "init")

	for i := 1; i <= 15; i++ {
		name := fmt.Sprintf("file_%02d.txt", i)
		if err := os.WriteFile(filepath.Join(repo, name), []byte("untracked\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"

	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 100, 26)

	// Press 'D' to discard all 15 changes.
	pressKeyExec(h, "D")
	if !h.m.Confirm.Active() {
		t.Fatal("expected confirm dialog on 'D'")
	}
	rendered := h.m.RenderString()
	if !strings.Contains(rendered, "15 件") || !strings.Contains(rendered, "ほか 5 件") || !strings.Contains(rendered, "この操作は元に戻せません") {
		t.Errorf("confirm dialog missing required text:\n%s", rendered)
	}
	assertGolden(t, "discard_confirm_15_100x26", rendered, 100, 26)
}

func TestM4StageUnstageDiscardAndDiffTabRefresh(t *testing.T) {
	repo := initSampleGitRepo(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	stateHome := t.TempDir()
	var trashed []string

	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.SCM.AutoPreview = false

	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
		StateHome:   stateHome,
		Trasher: trash.Func(func(absPath string) error {
			trashed = append(trashed, absPath)
			return os.Remove(absPath)
		}),
	}, 100, 24)

	// 1. Open Working Tree diff tab for internal/app/model.go (Task 3.6).
	modelIdx := -1
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowItem && r.Section == git.SectionChanges && r.Item.Path == "internal/app/model.go" {
			modelIdx = i
			break
		}
	}
	if modelIdx < 0 {
		t.Fatal("model.go not found in Changes")
	}
	h.m.SCM.Cursor = modelIdx
	pressKeyExec(h, "space") // preview diff while keeping sidebar focus
	ad := h.m.ActiveDiff()
	if ad == nil || ad.Parsed.Kind != diffview.DiffHunks {
		t.Fatalf("expected active Working Tree diff with hunks, got %+v", ad)
	}

	// 2. Stage model.go via 's' -> moves to Staged Changes AND open Working Tree diff becomes DiffNoChanges (Tasks 3.1, 3.6).
	pressKeyExec(h, "s")
	if len(h.m.GitStatus.StagedChanges) != 2 {
		t.Fatalf("staged count = %d, want 2: %+v", len(h.m.GitStatus.StagedChanges), h.m.GitStatus.StagedChanges)
	}
	ad = h.m.ActiveDiff()
	if ad == nil || ad.Parsed.Kind != diffview.DiffNoChanges {
		t.Fatalf("expected open Working Tree diff to refresh to DiffNoChanges after staging, got %v", ad.Parsed.Kind)
	}

	// 3. Pressing 'd' on a Staged Changes item shows warning toast and does nothing (Task 3.5).
	stagedModelIdx := -1
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowItem && r.Section == git.SectionStaged && r.Item.Path == "internal/app/model.go" {
			stagedModelIdx = i
			break
		}
	}
	if stagedModelIdx < 0 {
		t.Fatal("model.go not found in Staged Changes")
	}
	h.m.SCM.Cursor = stagedModelIdx
	pressKeyExec(h, "d")
	if h.m.Confirm.Active() {
		t.Fatal("must NOT open discard confirm on Staged Changes")
	}
	if !strings.Contains(h.m.Toast.Message, "アンステージ") {
		t.Errorf("expected unstage hint toast, got %q", h.m.Toast.Message)
	}

	// 4. Unstage model.go via 'u' -> leaves worktree content intact (Task 3.2).
	pressKeyExec(h, "u")
	body, err := os.ReadFile(filepath.Join(repo, "internal/app/model.go"))
	if err != nil || !strings.Contains(string(body), `"new"`) {
		t.Fatalf("unstage must preserve worktree edits: %q (err=%v)", string(body), err)
	}

	// 5. Stage all with 'S', then unstage all with 'U' (Tasks 3.1, 3.2).
	pressKeyExec(h, "S")
	if len(h.m.GitStatus.Changes) != 0 {
		t.Fatalf("expected 0 unstaged changes after 'S', got %+v", h.m.GitStatus.Changes)
	}
	pressKeyExec(h, "U")
	if len(h.m.GitStatus.StagedChanges) != 0 {
		t.Fatalf("expected 0 staged changes after 'U', got %+v", h.m.GitStatus.StagedChanges)
	}

	// 6. Click (+) on Changes header to stage all, then click (-) on Staged header to unstage all.
	r := h.m.CurrentRects()
	changesHdrIdx := -1
	for i, row := range h.m.SCM.Rows {
		if row.Kind == scm.RowSectionHeader && row.Section == git.SectionChanges {
			changesHdrIdx = i
			break
		}
	}
	// "(+)" sits immediately before " (discard) " -> right edge - 1 - 9 - 1 - 3
	plusX := r.Sidebar.X + r.Sidebar.W - 1 - len("(discard)") - 1 - 2
	// Pressing (+) and moving away before releasing cancels it.
	headerY := r.Sidebar.Y + 2 + changesHdrIdx
	h.send(tea.MouseClickMsg{X: plusX, Y: headerY, Button: tea.MouseLeft})
	h.send(tea.MouseMotionMsg{X: plusX - 4, Y: headerY, Button: tea.MouseLeft})
	unstaged := len(h.m.GitStatus.Changes)
	if cancelled := h.send(tea.MouseReleaseMsg{X: plusX - 4, Y: headerY, Button: tea.MouseLeft}); cancelled != nil || unstaged == 0 {
		t.Fatalf("dragging off (+) must not stage anything (cmd=%v, unstaged=%d)", cancelled != nil, unstaged)
	}

	cmd := h.click(plusX, headerY)
	h.execAll(cmd)
	if len(h.m.GitStatus.Changes) != 0 {
		t.Fatalf("clicking (+) should stage all Changes, remaining=%+v", h.m.GitStatus.Changes)
	}

	stagedHdrIdx := -1
	for i, row := range h.m.SCM.Rows {
		if row.Kind == scm.RowSectionHeader && row.Section == git.SectionStaged {
			stagedHdrIdx = i
			break
		}
	}
	minusX := r.Sidebar.X + r.Sidebar.W - 2
	cmd = h.click(minusX, r.Sidebar.Y+2+stagedHdrIdx)
	h.execAll(cmd)
	if len(h.m.GitStatus.StagedChanges) != 0 {
		t.Fatalf("clicking (-) should unstage all Staged Changes, remaining=%+v", h.m.GitStatus.StagedChanges)
	}

	// 7. Discard all via 'D' -> 'y': backs up tracked model.go, restores it, moves untracked notes.md to mock trash (Task 3.4).
	pressKeyExec(h, "D")
	if !h.m.Confirm.Active() {
		t.Fatal("expected confirm dialog on 'D'")
	}
	pressKeyExec(h, "y")
	if len(h.m.GitStatus.Changes) != 0 {
		t.Fatalf("expected 0 changes after discard all, got %+v", h.m.GitStatus.Changes)
	}
	restoredBody, err := os.ReadFile(filepath.Join(repo, "internal/app/model.go"))
	if err != nil || !strings.Contains(string(restoredBody), `"old"`) {
		t.Fatalf("model.go should be restored to old: %q", string(restoredBody))
	}
	backupFile := filepath.Join(stateHome, "codeview", "discarded", "repo", "20261220-120000", "internal", "app", "model.go")
	bBody, err := os.ReadFile(backupFile)
	if err != nil || !strings.Contains(string(bBody), `"new"`) {
		t.Fatalf("backup file missing or wrong content: %q (err=%v)", string(bBody), err)
	}
	foundNotes := false
	for _, tp := range trashed {
		if strings.HasSuffix(tp, "notes.md") {
			foundNotes = true
		}
	}
	if !foundNotes {
		t.Errorf("expected notes.md in mock trash, got %v", trashed)
	}
}

func TestM4SCMTreeViewGoldenAndFolderOperations(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "treerepo")
	for _, d := range []string{"cmd/codeview", "internal/app", "internal/git"} {
		if err := os.MkdirAll(filepath.Join(repo, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGitCmd(t, repo, "init", "-b", "main")
	files := map[string]string{
		"cmd/codeview/main.go":  "package main\n",
		"internal/app/model.go": "package app\n",
		"internal/git/diff.go":  "package git\n",
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(repo, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "init")

	// Staged change in cmd/codeview (tests compact folder!), unstaged changes in internal/app & internal/git.
	if err := os.WriteFile(filepath.Join(repo, "cmd/codeview/main.go"), []byte("package main\n// staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", "cmd/codeview/main.go")
	if err := os.WriteFile(filepath.Join(repo, "internal/app/model.go"), []byte("package app\n// mod1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "internal/git/diff.go"), []byte("package git\n// mod2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.SCM.ViewMode = "tree"
	cfg.SCM.AutoPreview = false

	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
		StateHome:   t.TempDir(),
		Trasher:     trash.Func(func(p string) error { return os.Remove(p) }),
	}, 100, 24)

	// Golden test for SCM tree view initialized via scm.view_mode = "tree" (Task 4.1).
	assertGolden(t, "scm_tree_100x24", h.m.RenderString(), 100, 24)

	// Find 'internal' folder row under Changes and test h/l folding + click + '+' folder staging (Task 4.2).
	internalIdx := -1
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowFolder && r.Section == git.SectionChanges && r.FolderPath == "internal" {
			internalIdx = i
			break
		}
	}
	if internalIdx < 0 {
		t.Fatal("internal folder row not found in tree view")
	}
	h.m.SCM.Cursor = internalIdx

	// Collapse with 'h', expand with 'l', collapse/expand with click.
	pressKeyExec(h, "h")
	if !h.m.SCM.CollapsedFolders[scm.FolderCollapseKey(git.SectionChanges, "internal")] {
		t.Fatal("expected internal folder collapsed after 'h'")
	}
	pressKeyExec(h, "l")
	if h.m.SCM.CollapsedFolders[scm.FolderCollapseKey(git.SectionChanges, "internal")] {
		t.Fatal("expected internal folder expanded after 'l'")
	}

	// Stage the whole 'internal' folder with '+' -> stages both internal/app/model.go and internal/git/diff.go.
	pressKeyExec(h, "+")
	if len(h.m.GitStatus.Changes) != 0 || len(h.m.GitStatus.StagedChanges) != 3 {
		t.Fatalf("expected all 2 internal files staged (total 3 staged), got staged=%d changes=%d",
			len(h.m.GitStatus.StagedChanges), len(h.m.GitStatus.Changes))
	}

	// Unstage the 'internal' folder under Staged Changes with '-'.
	stagedInternalIdx := -1
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowFolder && r.Section == git.SectionStaged && r.FolderPath == "internal" {
			stagedInternalIdx = i
			break
		}
	}
	if stagedInternalIdx < 0 {
		t.Fatal("internal folder not found in Staged Changes")
	}
	h.m.SCM.Cursor = stagedInternalIdx
	pressKeyExec(h, "-")
	if len(h.m.GitStatus.StagedChanges) != 1 || len(h.m.GitStatus.Changes) != 2 {
		t.Fatalf("expected internal folder unstaged, got staged=%d changes=%d",
			len(h.m.GitStatus.StagedChanges), len(h.m.GitStatus.Changes))
	}

	// Discard the 'internal' folder under Changes with 'd' -> 'y'.
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowFolder && r.Section == git.SectionChanges && r.FolderPath == "internal" {
			h.m.SCM.Cursor = i
			break
		}
	}
	pressKeyExec(h, "d")
	if !h.m.Confirm.Active() {
		t.Fatal("expected confirm dialog for folder discard")
	}
	pressKeyExec(h, "y")
	if len(h.m.GitStatus.Changes) != 0 {
		t.Fatalf("expected 0 changes after folder discard, got %+v", h.m.GitStatus.Changes)
	}
}

func TestM4ConflictViewerGoldenNavigationAndStaging(t *testing.T) {
	repo := createRealConflictRepo(t)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.SCM.AutoPreview = false

	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 100, 24)

	if len(h.m.GitStatus.MergeChanges) != 1 {
		t.Fatalf("expected 1 merge conflict, got %+v", h.m.GitStatus.MergeChanges)
	}

	// Open conflict file in editor via Enter on service.go.
	h.m.SCM.Cursor = 1
	pressKeyExec(h, "enter")
	av := h.m.ActiveViewer()
	if av == nil || !av.IsConflict || !av.Conflicts.HasMarkers {
		t.Fatalf("expected conflict viewer with markers, got %+v", av)
	}

	// Golden test for conflict file viewer (Task 5.2).
	assertGolden(t, "conflict_viewer_100x24", h.m.RenderString(), 100, 24)

	// Navigate conflict block with ']' / '['.
	firstStart := av.Conflicts.Blocks[0].StartLine
	pressKeyExec(h, "]")
	if h.m.ActiveViewer().CursorLine != firstStart {
		t.Fatalf("']' cursor = %d, want %d", h.m.ActiveViewer().CursorLine, firstStart)
	}

	// Pressing 's' in file viewer while markers remain MUST show confirm dialog (Task 5.3).
	pressKeyExec(h, "s")
	if !h.m.Confirm.Active() {
		t.Fatal("expected confirm dialog when staging conflict file with remaining markers")
	}
	// Cancel keeps it in Merge Changes.
	pressKeyExec(h, "esc")
	if len(h.m.GitStatus.MergeChanges) != 1 {
		t.Fatal("cancelling conflict stage should keep file in Merge Changes")
	}

	// Also verify SCM row 's' shows confirm dialog when markers remain, and 'y' stages it.
	// First resolve the file externally (remove markers) and verify 's' in viewer stages WITHOUT confirmation!
	if err := os.WriteFile(filepath.Join(repo, "service.go"), []byte("package svc\n\nfunc Mode() string {\n\treturn \"resolved\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pressKeyExec(h, "s")
	if h.m.Confirm.Active() {
		t.Fatal("resolved conflict file (no markers) should stage without confirm dialog")
	}
	if len(h.m.GitStatus.MergeChanges) != 0 {
		t.Fatalf("expected service.go removed from Merge Changes after staging, got %+v", h.m.GitStatus.MergeChanges)
	}
}

func TestM4DiffViewerSplitFullFileWhitespaceHunksAndPerTabOptions(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "diffrepo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "init", "-b", "main")

	// File 1: multi-hunk (add-only, delete-only, mixed) for split & full-file & hunk tests.
	var origLines []string
	origLines = append(origLines, "package main", "func A() {}")
	for i := 3; i <= 25; i++ {
		origLines = append(origLines, fmt.Sprintf("// filler %02d", i))
	}
	origLines = append(origLines, "func C() {", "\tdel1()", "\tdel2()", "\tkeep()", "}")
	for i := 31; i <= 50; i++ {
		origLines = append(origLines, fmt.Sprintf("// mid %02d", i))
	}
	origLines = append(origLines, "func E() {", "\toldOne()", "}")

	var newLines []string
	newLines = append(newLines, "package main", "// added 1", "// added 2", "// added 3", "func A() {}")
	for i := 3; i <= 25; i++ {
		newLines = append(newLines, fmt.Sprintf("// filler %02d", i))
	}
	newLines = append(newLines, "func C() {", "\tkeep()", "}")
	for i := 31; i <= 50; i++ {
		newLines = append(newLines, fmt.Sprintf("// mid %02d", i))
	}
	newLines = append(newLines, "func E() {", "\tnewOne()", "\tnewTwo()", "}")

	// File 2: indentation-only change for ignore-whitespace test.
	wsOrig := "package main\nfunc WS() {\n\tprintln(\"hi\")\n}\n"
	wsNew := "package main\nfunc WS() {\n        println(\"hi\")\n}\n"

	if err := os.WriteFile(filepath.Join(repo, "alpha.go"), []byte(strings.Join(origLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "indent.go"), []byte(wsOrig), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "init")

	if err := os.WriteFile(filepath.Join(repo, "alpha.go"), []byte(strings.Join(newLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "indent.go"), []byte(wsNew), 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.SCM.AutoPreview = false

	// 1. Wide terminal 200x50 -> auto switches to split view (Task 6.2).
	h := newGitHarness(t, Options{
		Config:      cfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         func() time.Time { return now },
	}, 200, 50)

	// Open both alpha.go and indent.go as pinned diff tabs.
	for i, r := range h.m.SCM.Rows {
		if r.Kind == scm.RowItem && r.Item.Path == "alpha.go" {
			h.m.SCM.Cursor = i
			pressKeyExec(h, "enter")
			break
		}
	}
	r := h.m.CurrentRects()
	if !h.m.ActiveDiff().EffectiveSplit(r.Content.W) {
		t.Fatalf("expected split view at width %d (min %d)", r.Content.W, cfg.Diff.SplitMinWidth)
	}
	assertGolden(t, "diff_split_200x50", h.m.RenderString(), 200, 50)

	// Open second diff tab (indent.go).
	pressKeyExec(h, "2")
	for i, row := range h.m.SCM.Rows {
		if row.Kind == scm.RowItem && row.Item.Path == "indent.go" {
			h.m.SCM.Cursor = i
			pressKeyExec(h, "enter")
			break
		}
	}
	if len(h.m.Tabs.Tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(h.m.Tabs.Tabs))
	}

	// Toggle 'v' on tab 2 (indent.go) -> only tab 2 changes, tab 1 (alpha.go) stays split (Task 6.1).
	pressKeyExec(h, "v")
	if h.m.Tabs.Tabs[1].Diff.EffectiveSplit(r.Content.W) {
		t.Fatal("tab 2 should switch to unified after 'v'")
	}
	if !h.m.Tabs.Tabs[0].Diff.EffectiveSplit(r.Content.W) {
		t.Fatal("tab 1 must remain split independently of tab 2")
	}

	// Resize to 100x24 for ignore-whitespace and full-file golden tests (Task 6.3).
	h.send(tea.WindowSizeMsg{Width: 100, Height: 24})
	// Tab 2 (indent.go) press 'i' -> ignore whitespace -> DiffNoChanges + [空白無視] in header!
	pressKeyExec(h, "i")
	if h.m.ActiveDiff().Parsed.Kind != diffview.DiffNoChanges || !h.m.ActiveDiff().Spec.IgnoreWhitespace {
		t.Fatalf("expected DiffNoChanges with IgnoreWhitespace=true on indent.go, got kind=%v ws=%v",
			h.m.ActiveDiff().Parsed.Kind, h.m.ActiveDiff().Spec.IgnoreWhitespace)
	}
	if h.m.Tabs.Tabs[0].Diff.Spec.IgnoreWhitespace {
		t.Fatal("tab 1 IgnoreWhitespace must remain false (per-tab independence)")
	}
	assertGolden(t, "diff_ignore_ws_100x24", h.m.RenderString(), 100, 24)

	// Switch to tab 1 (alpha.go) with '{', test hunk navigation ']' / '[' (Task 6.4).
	pressKeyExec(h, "{")
	if h.m.ActiveDiff().Spec.Path != "alpha.go" {
		t.Fatalf("expected alpha.go active, got %q", h.m.ActiveDiff().Spec.Path)
	}
	startRow := h.m.ActiveDiff().CursorRow
	pressKeyExec(h, "[") // at first hunk -> must not move
	if h.m.ActiveDiff().CursorRow != startRow {
		t.Fatalf("'[' at first hunk moved cursor from %d to %d", startRow, h.m.ActiveDiff().CursorRow)
	}
	pressKeyExec(h, "]")
	hunk2Row := h.m.ActiveDiff().CursorRow
	if hunk2Row <= startRow {
		t.Fatalf("']' should advance to hunk 2, got %d <= %d", hunk2Row, startRow)
	}
	pressKeyExec(h, "]")
	hunk3Row := h.m.ActiveDiff().CursorRow
	if hunk3Row <= hunk2Row {
		t.Fatalf("']' should advance to hunk 3, got %d <= %d", hunk3Row, hunk2Row)
	}
	pressKeyExec(h, "]") // at last hunk -> must not move
	if h.m.ActiveDiff().CursorRow != hunk3Row {
		t.Fatalf("']' at last hunk moved cursor from %d to %d", hunk3Row, h.m.ActiveDiff().CursorRow)
	}

	// Toggle full-file mode 'f' on alpha.go -> no omitted separators (Task 6.3).
	pressKeyExec(h, "g")
	pressKeyExec(h, "f")
	for _, row := range h.m.ActiveDiff().Rows {
		if row.Kind == diffview.LineOmitted {
			t.Fatal("full-file mode must not contain LineOmitted rows")
		}
	}
	if h.m.Tabs.Tabs[1].Diff.Spec.FullFile {
		t.Fatal("tab 2 FullFile must remain false (per-tab independence)")
	}
	assertGolden(t, "diff_full_file_100x24", h.m.RenderString(), 100, 24)

	// Stage and unstage directly from diff view with 's' and 'u' (Task 6.4).
	pressKeyExec(h, "s")
	if len(h.m.GitStatus.StagedChanges) != 1 || h.m.GitStatus.StagedChanges[0].Path != "alpha.go" {
		t.Fatalf("expected alpha.go staged from diff view, got %+v", h.m.GitStatus.StagedChanges)
	}
	pressKeyExec(h, "u")
	if len(h.m.GitStatus.StagedChanges) != 0 {
		t.Fatalf("expected alpha.go unstaged from diff view, got %+v", h.m.GitStatus.StagedChanges)
	}
}

// TestSpec21GitIntegrationSuite verifies every state listed in SPEC §21 (Task 7.1):
// staged+modified, rename, conflict, untracked, before initial commit, and lingering index.lock,
// exercising status retrieval and stage / unstage / discard (with backup & mock trash).
func TestSpec21GitIntegrationSuite(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	t.Run("before_initial_commit", func(t *testing.T) {
		repo := filepath.Join(t.TempDir(), "init-repo")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		runGitCmd(t, repo, "init", "-b", "main")
		if err := os.WriteFile(filepath.Join(repo, "hello.txt"), []byte("hi\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := config.Default()
		cfg.UI.Icons = "ascii"
		h := newGitHarness(t, Options{Config: cfg, RootDir: repo, InitialView: "scm", PlainTheme: true}, 100, 24)
		if !h.m.GitStatus.Branch.IsInitial() || len(h.m.GitStatus.Changes) != 1 {
			t.Fatalf("expected initial repo with 1 untracked file, got branch=%+v changes=%+v", h.m.GitStatus.Branch, h.m.GitStatus.Changes)
		}
		pressKeyExec(h, "S")
		if len(h.m.GitStatus.StagedChanges) != 1 {
			t.Fatalf("expected 1 staged file before initial commit, got %+v", h.m.GitStatus.StagedChanges)
		}
		pressKeyExec(h, "U")
		if len(h.m.GitStatus.StagedChanges) != 0 || len(h.m.GitStatus.Changes) != 1 {
			t.Fatalf("expected unstage before initial commit to return file to untracked, got staged=%+v changes=%+v",
				h.m.GitStatus.StagedChanges, h.m.GitStatus.Changes)
		}
	})

	t.Run("staged_plus_modified_rename_untracked_and_index_lock", func(t *testing.T) {
		repo := filepath.Join(t.TempDir(), "full-repo")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		runGitCmd(t, repo, "init", "-b", "main")
		if err := os.WriteFile(filepath.Join(repo, "both.go"), []byte("v1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "old.go"), []byte("package old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGitCmd(t, repo, "add", ".")
		runGitCmd(t, repo, "commit", "-m", "init")

		// Staged + Modified (MM)
		if err := os.WriteFile(filepath.Join(repo, "both.go"), []byte("v2-staged\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGitCmd(t, repo, "add", "both.go")
		if err := os.WriteFile(filepath.Join(repo, "both.go"), []byte("v3-worktree\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Rename
		runGitCmd(t, repo, "mv", "old.go", "renamed.go")
		// Untracked
		if err := os.WriteFile(filepath.Join(repo, "scratch.txt"), []byte("temp\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		stateHome := t.TempDir()
		var trashed []string
		cfg := config.Default()
		cfg.UI.Icons = "ascii"
		now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)

		h := newGitHarness(t, Options{
			Config:      cfg,
			RootDir:     repo,
			InitialView: "scm",
			PlainTheme:  true,
			Now:         func() time.Time { return now },
			StateHome:   stateHome,
			Trasher: trash.Func(func(p string) error {
				trashed = append(trashed, p)
				return os.Remove(p)
			}),
		}, 100, 24)

		// Verify MM appears in BOTH StagedChanges and Changes, rename in StagedChanges, untracked in Changes.
		if len(h.m.GitStatus.StagedChanges) != 2 || len(h.m.GitStatus.Changes) != 2 {
			t.Fatalf("unexpected sections: staged=%+v changes=%+v", h.m.GitStatus.StagedChanges, h.m.GitStatus.Changes)
		}

		// Lingering index.lock prevents stage and shows guidance toast.
		lockPath := filepath.Join(repo, ".git", "index.lock")
		if err := os.WriteFile(lockPath, []byte("lock"), 0o644); err != nil {
			t.Fatal(err)
		}
		pressKeyExec(h, "S")
		if h.m.Toast.Message != git.IndexLockToastMessage {
			t.Fatalf("toast = %q, want %q", h.m.Toast.Message, git.IndexLockToastMessage)
		}
		_ = os.Remove(lockPath)

		// Discard Changes (both.go reverts to v2-staged with backup of v3-worktree; scratch.txt goes to mock trash).
		pressKeyExec(h, "D")
		pressKeyExec(h, "y")
		body, err := os.ReadFile(filepath.Join(repo, "both.go"))
		if err != nil || string(body) != "v2-staged\n" {
			t.Fatalf("both.go after discard = %q (err=%v), want v2-staged", string(body), err)
		}
		backupBody, err := os.ReadFile(filepath.Join(stateHome, "codeview", "discarded", "full-repo", "20261220-150000", "both.go"))
		if err != nil || string(backupBody) != "v3-worktree\n" {
			t.Fatalf("backup of both.go = %q (err=%v), want v3-worktree", string(backupBody), err)
		}
		if len(trashed) != 1 || !strings.HasSuffix(trashed[0], "scratch.txt") {
			t.Fatalf("trashed = %v, want [scratch.txt]", trashed)
		}
	})

	t.Run("conflict_state", func(t *testing.T) {
		repo := createRealConflictRepo(t)
		cfg := config.Default()
		cfg.UI.Icons = "ascii"
		h := newGitHarness(t, Options{Config: cfg, RootDir: repo, InitialView: "scm", PlainTheme: true}, 100, 24)
		if len(h.m.GitStatus.MergeChanges) != 1 || h.m.ActivityBar.BadgeCount != 1 {
			t.Fatalf("expected 1 conflict in MergeChanges, got %+v", h.m.GitStatus.MergeChanges)
		}
		// Stage conflict with markers -> confirm -> 'y' resolves in index.
		h.m.SCM.Cursor = 1
		pressKeyExec(h, "s")
		if !h.m.Confirm.Active() {
			t.Fatal("expected confirm dialog for conflict with markers")
		}
		pressKeyExec(h, "y")
		if len(h.m.GitStatus.MergeChanges) != 0 {
			t.Fatalf("expected conflict resolved after confirming stage, got %+v", h.m.GitStatus.MergeChanges)
		}
		if h.m.ActivityBar.Active != activitybar.ViewSCM {
			t.Fatal("unexpected view switch")
		}
		// Make sure Tabs type reference stays clean.
		_ = tabs.TabFile
	})
}
