package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// XDGTrasher implements the freedesktop.org Trash specification (Design D6).
// It moves files via rename into $XDG_DATA_HOME/Trash (or ~/.local/share/Trash),
// falling back to <mountRoot>/.Trash-$UID on EXDEV, and never falls back to copy+delete.
type XDGTrasher struct {
	Getenv    func(string) string
	HomeDir   func() (string, error)
	Getuid    func() int
	Now       func() time.Time
	Rename    func(oldpath, newpath string) error
	MountRoot func(absPath string) (string, error)
}

func (x *XDGTrasher) getenv(k string) string {
	if x != nil && x.Getenv != nil {
		return x.Getenv(k)
	}
	return os.Getenv(k)
}

func (x *XDGTrasher) homeDir() (string, error) {
	if x != nil && x.HomeDir != nil {
		return x.HomeDir()
	}
	return os.UserHomeDir()
}

func (x *XDGTrasher) getuid() int {
	if x != nil && x.Getuid != nil {
		return x.Getuid()
	}
	return os.Getuid()
}

func (x *XDGTrasher) now() time.Time {
	if x != nil && x.Now != nil {
		return x.Now()
	}
	return time.Now()
}

func (x *XDGTrasher) rename(oldpath, newpath string) error {
	if x != nil && x.Rename != nil {
		return x.Rename(oldpath, newpath)
	}
	return os.Rename(oldpath, newpath)
}

func (x *XDGTrasher) mountRoot(absPath string) (string, error) {
	if x != nil && x.MountRoot != nil {
		return x.MountRoot(absPath)
	}
	return findMountRoot(absPath)
}

func (x *XDGTrasher) homeTrashDir() (string, error) {
	if xdg := strings.TrimSpace(x.getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "Trash"), nil
	}
	home, err := x.homeDir()
	if err != nil {
		return "", fmt.Errorf("trash: resolve home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "Trash"), nil
}

// MoveToTrash moves absPath into the freedesktop.org Trash directory.
// On failure, absPath is never deleted.
func (x *XDGTrasher) MoveToTrash(absPath string) error {
	if absPath == "" {
		return fmt.Errorf("trash: empty path")
	}
	abs, err := filepath.Abs(absPath)
	if err != nil {
		return fmt.Errorf("trash: resolve path: %w", err)
	}
	if _, err := os.Lstat(abs); err != nil {
		return fmt.Errorf("trash: stat %s: %w", abs, err)
	}

	homeTrash, err := x.homeTrashDir()
	if err != nil {
		return err
	}

	err = x.moveIntoTrashDir(abs, homeTrash, abs)
	if err == nil {
		return nil
	}

	if !errors.Is(err, syscall.EXDEV) {
		return fmt.Errorf("ゴミ箱への移動に失敗しました: %w", err)
	}

	// Cross-filesystem move: try <mountTop>/.Trash-$UID (freedesktop.org Trash spec).
	mountTop, mErr := x.mountRoot(abs)
	if mErr != nil || mountTop == "" {
		return fmt.Errorf("別のファイルシステム上のファイルをゴミ箱へ移動できません: %w", err)
	}
	topTrash := filepath.Join(mountTop, fmt.Sprintf(".Trash-%d", x.getuid()))
	infoPath := abs
	if rel, rErr := filepath.Rel(mountTop, abs); rErr == nil && rel != "" && !strings.HasPrefix(rel, "..") {
		infoPath = rel
	}
	if err2 := x.moveIntoTrashDir(abs, topTrash, infoPath); err2 != nil {
		return fmt.Errorf("別のファイルシステム上のファイルをゴミ箱へ移動できません (%s): %w", topTrash, err2)
	}
	return nil
}

func (x *XDGTrasher) moveIntoTrashDir(absSrc, trashDir, infoPath string) error {
	filesDir := filepath.Join(trashDir, "files")
	infoDir := filepath.Join(trashDir, "info")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return err
	}

	base := filepath.Base(absSrc)
	uniqueName, infoFile, err := reserveTrashInfo(filesDir, infoDir, base)
	if err != nil {
		return err
	}
	infoFilePath := filepath.Join(infoDir, uniqueName+".trashinfo")

	content := FormatTrashInfo(infoPath, x.now())
	if _, wErr := infoFile.WriteString(content); wErr != nil {
		_ = infoFile.Close()
		_ = os.Remove(infoFilePath)
		return wErr
	}
	if cErr := infoFile.Close(); cErr != nil {
		_ = os.Remove(infoFilePath)
		return cErr
	}

	dstPath := filepath.Join(filesDir, uniqueName)
	if rErr := x.rename(absSrc, dstPath); rErr != nil {
		_ = os.Remove(infoFilePath)
		return rErr
	}
	return nil
}

func reserveTrashInfo(filesDir, infoDir, base string) (string, *os.File, error) {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		// Hidden dotfiles like ".env" have empty stem; append suffix to full name.
		stem = base
		ext = ""
	}

	for n := 0; n < 10000; n++ {
		candidate := base
		if n > 0 {
			candidate = fmt.Sprintf("%s.%d%s", stem, n, ext)
		}
		if _, err := os.Lstat(filepath.Join(filesDir, candidate)); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", nil, err
		}

		infoPath := filepath.Join(infoDir, candidate+".trashinfo")
		f, err := os.OpenFile(infoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return candidate, f, nil
		}
		if os.IsExist(err) {
			continue
		}
		return "", nil, err
	}
	return "", nil, fmt.Errorf("could not allocate unique trash name for %q", base)
}

// FormatTrashInfo builds the freedesktop.org .trashinfo file contents.
func FormatTrashInfo(rawPath string, deletedAt time.Time) string {
	return fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n",
		EncodeTrashPath(filepath.ToSlash(rawPath)),
		deletedAt.Format("2006-01-02T15:04:05"),
	)
}

// EncodeTrashPath percent-encodes a path per RFC 2396 / freedesktop.org Trash spec,
// preserving '/' separators and unreserved ASCII characters.
func EncodeTrashPath(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for i := 0; i < len(p); i++ {
		c := p[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '/' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
