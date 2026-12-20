package git

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"

	"github.com/sudabon/codeview/internal/textenc"
)

// IgnoredMsg carries the result of an asynchronous folder check-ignore batch query.
type IgnoredMsg struct {
	Folder string          // absolute path of the folder queried
	Gen    uint64          // cache invalidation generation
	Set    map[string]bool // repo-relative NFC paths that are gitignored
	Err    error
}

// CheckIgnore queries `git check-ignore --stdin -z` for relPaths (repo-relative paths).
// Exit code 1 (no paths ignored) is treated as a normal empty result.
// Returned map keys are NFC-normalized repo-relative slash paths.
func CheckIgnore(ctx context.Context, runner *Runner, repoRoot string, relPaths []string) (map[string]bool, error) {
	ignored := make(map[string]bool)
	if len(relPaths) == 0 || repoRoot == "" {
		return ignored, nil
	}
	if runner == nil {
		runner = NewRunner(nil)
	}

	var stdin bytes.Buffer
	for _, p := range relPaths {
		if p == "" {
			continue
		}
		stdin.WriteString(p)
		stdin.WriteByte(0)
	}
	if stdin.Len() == 0 {
		return ignored, nil
	}

	res, err := runner.Run(ctx, RunOptions{
		Dir:            repoRoot,
		Args:           CheckIgnoreArgs(),
		Stdin:          stdin.Bytes(),
		AllowExitCodes: []int{1},
	})
	if err != nil {
		return nil, err
	}
	if len(res.Stdout) == 0 {
		return ignored, nil
	}

	for _, tok := range bytes.Split(res.Stdout, []byte{0}) {
		if len(tok) == 0 {
			continue
		}
		p := strings.TrimSuffix(filepath.ToSlash(string(tok)), "/")
		ignored[textenc.NormalizeNFC(p)] = true
	}
	return ignored, nil
}
