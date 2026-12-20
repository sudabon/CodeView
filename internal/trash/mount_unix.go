//go:build unix

package trash

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func findMountRoot(absPath string) (string, error) {
	info, err := os.Lstat(absPath)
	if err != nil {
		return "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("unsupported stat type")
	}
	targetDev := st.Dev

	cur := filepath.Clean(absPath)
	if !info.IsDir() {
		cur = filepath.Dir(cur)
	}

	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur, nil
		}
		pInfo, err := os.Lstat(parent)
		if err != nil {
			return cur, nil
		}
		pst, ok := pInfo.Sys().(*syscall.Stat_t)
		if !ok || pst.Dev != targetDev {
			return cur, nil
		}
		cur = parent
	}
}
