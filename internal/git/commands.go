package git

import (
	"fmt"
	"os"
)

// UntrackedMode constants matching git --untracked-files=<mode>.
const (
	UntrackedAll    = "all"
	UntrackedNormal = "normal"
	UntrackedNo     = "no"
)

// DiffSpec describes a single git diff invocation.
type DiffSpec struct {
	// Path is the repo-relative raw path (or file path relative to Dir).
	Path string
	// OldPath is the repo-relative raw old path when diffing a staged rename.
	OldPath string
	// Cached requests HEAD vs index diff (--cached).
	Cached bool
	// Untracked requests an all-added diff against /dev/null (--no-index).
	Untracked bool
	// ContextLines specifies -U<n> (defaults to 3 if < 0; 0 is allowed).
	ContextLines int
	// IgnoreWhitespace adds -w when true.
	IgnoreWhitespace bool
	// FullFile requests full-file context (-U999999).
	FullFile bool
}

// Key returns a comparable identifier for matching diff tabs and async results.
func (s DiffSpec) Key() string {
	kind := "wt"
	if s.Cached {
		kind = "index"
	} else if s.Untracked {
		kind = "untracked"
	}
	return kind + "\x00" + s.Path + "\x00" + s.OldPath
}

// RevParseTopLevelArgs builds args for discovering the repository top-level directory.
func RevParseTopLevelArgs() []string {
	return []string{"rev-parse", "--show-toplevel"}
}

// RevParseGitDirArgs builds args for discovering the absolute .git directory path.
func RevParseGitDirArgs() []string {
	return []string{"rev-parse", "--absolute-git-dir"}
}

// RevParseVerifyHEADArgs builds args for checking whether HEAD points to an existing commit.
func RevParseVerifyHEADArgs() []string {
	return []string{"rev-parse", "--verify", "-q", "HEAD"}
}

// StatusArgs builds args for porcelain v2 status with NUL-delimited paths and branch headers.
func StatusArgs(untrackedMode string) []string {
	switch untrackedMode {
	case UntrackedAll, UntrackedNormal, UntrackedNo:
	default:
		untrackedMode = UntrackedAll
	}
	return []string{
		"status",
		"--porcelain=v2",
		"-z",
		"--branch",
		"--untracked-files=" + untrackedMode,
	}
}

// CheckIgnoreArgs builds args for batch gitignore checks via NUL-delimited stdin.
func CheckIgnoreArgs() []string {
	return []string{"check-ignore", "--stdin", "-z"}
}

// LsFilesArgs builds args for Quick Open candidate listing (SPEC §12.1).
func LsFilesArgs() []string {
	return []string{"ls-files", "-z", "--cached", "--others", "--exclude-standard"}
}

// DiffArgs builds args for unstaged, staged (--cached), staged rename, or untracked (--no-index) diffs.
// File paths are always placed strictly after "--".
func DiffArgs(spec DiffSpec) []string {
	ctxLines := spec.ContextLines
	if ctxLines < 0 {
		ctxLines = 3
	}
	if spec.FullFile {
		ctxLines = 999999
	}

	if spec.Untracked {
		args := []string{
			"diff",
			"--no-index",
			"--no-color",
			"--no-ext-diff",
			fmt.Sprintf("-U%d", ctxLines),
		}
		if spec.IgnoreWhitespace {
			args = append(args, "-w")
		}
		args = append(args, "--", os.DevNull, spec.Path)
		return args
	}

	args := []string{
		"diff",
		"--no-color",
		"--no-ext-diff",
		"-M",
		fmt.Sprintf("-U%d", ctxLines),
	}
	if spec.IgnoreWhitespace {
		args = append(args, "-w")
	}
	if spec.Cached {
		args = append(args, "--cached")
	}
	args = append(args, "--")
	if spec.OldPath != "" && spec.OldPath != spec.Path {
		args = append(args, spec.OldPath, spec.Path)
	} else {
		args = append(args, spec.Path)
	}
	return args
}
