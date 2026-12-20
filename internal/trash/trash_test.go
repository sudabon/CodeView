package trash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDarwinTrasherUsesArgvWithoutScriptInterpolation(t *testing.T) {
	dir := t.TempDir()
	weirdName := `hello "quoted" 'single' space.txt`
	target := filepath.Join(dir, weirdName)
	if err := os.WriteFile(target, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	var gotName string
	var gotArgs []string
	tr := &DarwinTrasher{
		RunCmd: func(name string, args ...string) ([]byte, error) {
			gotName = name
			gotArgs = append([]string(nil), args...)
			return nil, nil
		},
	}

	if err := tr.MoveToTrash(target); err != nil {
		t.Fatalf("MoveToTrash failed: %v", err)
	}
	if gotName != "osascript" {
		t.Fatalf("command = %q, want osascript", gotName)
	}
	if len(gotArgs) == 0 || gotArgs[len(gotArgs)-1] != target {
		t.Fatalf("last arg = %v, want %q", gotArgs, target)
	}
	// Verify NONE of the -e script arguments contain the filename/path.
	for i := 0; i < len(gotArgs)-1; i++ {
		if strings.Contains(gotArgs[i], "quoted") || strings.Contains(gotArgs[i], target) {
			t.Errorf("script argument %d interpolated path: %q", i, gotArgs[i])
		}
	}

	// Verify permission denied error surfaces guidance and does NOT delete the file.
	trDenied := &DarwinTrasher{
		RunCmd: func(name string, args ...string) ([]byte, error) {
			return []byte("execution error: Not authorized to send Apple events to Finder. (-1743)"), errors.New("exit status 1")
		},
	}
	err := trDenied.MoveToTrash(target)
	if err == nil {
		t.Fatal("expected error when Finder automation is denied")
	}
	if !strings.Contains(err.Error(), "オートメーション") {
		t.Errorf("expected automation permission guidance, got: %v", err)
	}
	if _, statErr := os.Stat(target); statErr != nil {
		t.Fatalf("file must NOT be deleted on trash failure: %v", statErr)
	}
}

func TestXDGTrasherTrashInfoCollisionsAndEXDEV(t *testing.T) {
	xdgHome := t.TempDir()
	workDir := t.TempDir()
	fixedNow := time.Date(2026, 12, 20, 18, 30, 45, 0, time.UTC)

	tr := &XDGTrasher{
		Getenv: func(k string) string {
			if k == "XDG_DATA_HOME" {
				return xdgHome
			}
			return ""
		},
		Getuid: func() int { return 1000 },
		Now:    func() time.Time { return fixedNow },
	}

	// 1. File with spaces and Japanese characters -> URL encoded Path & DeletionDate.
	src1 := filepath.Join(workDir, "メモ space%.txt")
	if err := os.WriteFile(src1, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tr.MoveToTrash(src1); err != nil {
		t.Fatalf("MoveToTrash(src1) failed: %v", err)
	}
	if _, err := os.Stat(src1); !os.IsNotExist(err) {
		t.Fatalf("src1 should be moved out of workDir, stat err=%v", err)
	}

	trashed1 := filepath.Join(xdgHome, "Trash", "files", "メモ space%.txt")
	gotData, err := os.ReadFile(trashed1)
	if err != nil || string(gotData) != "first" {
		t.Fatalf("trashed1 content = %q (err=%v), want first", string(gotData), err)
	}
	info1Bytes, err := os.ReadFile(filepath.Join(xdgHome, "Trash", "info", "メモ space%.txt.trashinfo"))
	if err != nil {
		t.Fatalf("read .trashinfo: %v", err)
	}
	info1 := string(info1Bytes)
	if !strings.Contains(info1, "[Trash Info]\n") {
		t.Errorf("missing [Trash Info] header: %q", info1)
	}
	if !strings.Contains(info1, "DeletionDate=2026-12-20T18:30:45\n") {
		t.Errorf("unexpected DeletionDate in .trashinfo: %q", info1)
	}
	if !strings.Contains(info1, "%20") || !strings.Contains(info1, "%25") || !strings.Contains(info1, "%E3%83%A1%E3%83%A2") {
		t.Errorf("expected RFC2396 URL-encoded Path in .trashinfo, got: %q", info1)
	}

	// 2. Name collision -> gets numeric suffix while preserving both files.
	if err := os.WriteFile(src1, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tr.MoveToTrash(src1); err != nil {
		t.Fatalf("second MoveToTrash failed: %v", err)
	}
	trashed2 := filepath.Join(xdgHome, "Trash", "files", "メモ space%.1.txt")
	gotData2, err := os.ReadFile(trashed2)
	if err != nil || string(gotData2) != "second" {
		t.Fatalf("collision trashed file = %q (err=%v), want second", string(gotData2), err)
	}
	if _, err := os.Stat(filepath.Join(xdgHome, "Trash", "info", "メモ space%.1.txt.trashinfo")); err != nil {
		t.Fatalf("collision .trashinfo missing: %v", err)
	}

	// 3. EXDEV fallback to <mountRoot>/.Trash-$UID.
	mountTop := t.TempDir()
	exdevSrc := filepath.Join(mountTop, "sub", "note.md")
	if err := os.MkdirAll(filepath.Dir(exdevSrc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exdevSrc, []byte("cross-fs"), 0o644); err != nil {
		t.Fatal(err)
	}
	trExdev := &XDGTrasher{
		Getenv: func(k string) string {
			if k == "XDG_DATA_HOME" {
				return xdgHome
			}
			return ""
		},
		Getuid: func() int { return 1000 },
		Now:    func() time.Time { return fixedNow },
		MountRoot: func(absPath string) (string, error) {
			return mountTop, nil
		},
		Rename: func(oldpath, newpath string) error {
			if strings.HasPrefix(newpath, xdgHome) {
				return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
			}
			return os.Rename(oldpath, newpath)
		},
	}
	if err := trExdev.MoveToTrash(exdevSrc); err != nil {
		t.Fatalf("EXDEV fallback MoveToTrash failed: %v", err)
	}
	topTrashFile := filepath.Join(mountTop, ".Trash-1000", "files", "note.md")
	if data, err := os.ReadFile(topTrashFile); err != nil || string(data) != "cross-fs" {
		t.Fatalf("topdir trash file = %q (err=%v), want cross-fs", string(data), err)
	}
	topInfo, err := os.ReadFile(filepath.Join(mountTop, ".Trash-1000", "info", "note.md.trashinfo"))
	if err != nil {
		t.Fatalf("topdir .trashinfo missing: %v", err)
	}
	if !strings.Contains(string(topInfo), "Path=sub/note.md\n") {
		t.Errorf("expected relative Path in topdir .trashinfo, got: %q", string(topInfo))
	}

	// 4. Both home trash and topdir trash fail -> returns error AND keeps original file untouched!
	keepFile := filepath.Join(workDir, "precious.txt")
	if err := os.WriteFile(keepFile, []byte("do not delete"), 0o644); err != nil {
		t.Fatal(err)
	}
	trFail := &XDGTrasher{
		Getenv: func(k string) string {
			if k == "XDG_DATA_HOME" {
				return xdgHome
			}
			return ""
		},
		Getuid:    func() int { return 1000 },
		Now:       func() time.Time { return fixedNow },
		MountRoot: func(string) (string, error) { return mountTop, nil },
		Rename: func(oldpath, newpath string) error {
			return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
		},
	}
	if err := trFail.MoveToTrash(keepFile); err == nil {
		t.Fatal("expected error when both home and topdir trash fail")
	}
	if data, err := os.ReadFile(keepFile); err != nil || string(data) != "do not delete" {
		t.Fatalf("original file must remain untouched on failure: data=%q err=%v", string(data), err)
	}
}
