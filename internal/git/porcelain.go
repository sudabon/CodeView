package git

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/sudabon/codeview/internal/textenc"
)

// EntryKind classifies a porcelain v2 status record.
type EntryKind int

const (
	EntryOrdinary EntryKind = iota
	EntryRenameCopy
	EntryUnmerged
	EntryUntracked
	EntryIgnored
)

// BranchInfo holds parsed `# branch.*` header fields from porcelain v2 output.
type BranchInfo struct {
	OID         string // commit SHA or "(initial)"
	Head        string // branch name or "(detached)"
	Upstream    string // upstream tracking ref, empty if none
	HasUpstream bool
	Ahead       int
	Behind      int
}

// IsDetached reports whether HEAD is detached.
func (b BranchInfo) IsDetached() bool {
	return b.Head == "(detached)"
}

// IsInitial reports whether the repository has no commits yet.
func (b BranchInfo) IsInitial() bool {
	return b.OID == "(initial)"
}

// ShortOID returns the first 7 hex characters of OID (or OID itself if shorter/special).
func (b BranchInfo) ShortOID() string {
	if b.OID == "" || b.OID == "(initial)" {
		return ""
	}
	if len(b.OID) > 7 {
		return b.OID[:7]
	}
	return b.OID
}

// DisplayName returns the branch name, or the shortened SHA when HEAD is detached.
func (b BranchInfo) DisplayName() string {
	if b.IsDetached() {
		if s := b.ShortOID(); s != "" {
			return s
		}
		return "HEAD"
	}
	return textenc.SanitizeSingleLine(textenc.NormalizeNFC(b.Head))
}

// Entry represents a single parsed file/directory record from porcelain v2 output.
type Entry struct {
	Kind        EntryKind
	XY          string // 2-char status code (empty for untracked/ignored)
	X           byte   // index status byte ('.' when unmodified)
	Y           byte   // worktree status byte ('.' when unmodified)
	Submodule   string // 4-char sub field ("N..." or "S...")
	HeadHash    string // hH (or h1 for unmerged)
	IndexHash   string // hI (or h2 for unmerged)
	Path        string // raw bytes from git (repo-relative)
	OldPath     string // raw old path for renames/copies
	NFCPath     string // NFC-normalized Path for display and FS matching
	NFCOldPath  string // NFC-normalized OldPath
	IsDirEntry  bool   // true when untracked/ignored entry ends with '/' (e.g. --untracked-files=normal)
}

// IsSubmodule reports whether this entry describes a git submodule.
func (e Entry) IsSubmodule() bool {
	return strings.HasPrefix(e.Submodule, "S")
}

// ParsedStatus is the result of parsing `git status --porcelain=v2 -z --branch`.
type ParsedStatus struct {
	Branch  BranchInfo
	Entries []Entry
}

// ParsePorcelainV2 parses NUL-delimited output of `git status --porcelain=v2 -z --branch`.
// It is a pure function suitable for fixture-based unit testing.
func ParsePorcelainV2(data []byte) ParsedStatus {
	var out ParsedStatus
	if len(data) == 0 {
		return out
	}

	rawTokens := bytes.Split(data, []byte{0})
	for i := 0; i < len(rawTokens); i++ {
		tokBytes := rawTokens[i]
		if len(tokBytes) == 0 {
			continue
		}
		tok := string(tokBytes)

		switch {
		case strings.HasPrefix(tok, "# "):
			parseBranchHeader(&out.Branch, tok[2:])

		case strings.HasPrefix(tok, "1 "):
			// 1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>
			parts := strings.SplitN(tok, " ", 9)
			if len(parts) < 9 {
				continue
			}
			xy := parts[1]
			var x, y byte = '.', '.'
			if len(xy) >= 2 {
				x, y = xy[0], xy[1]
			}
			p := parts[8]
			out.Entries = append(out.Entries, Entry{
				Kind:      EntryOrdinary,
				XY:        xy,
				X:         x,
				Y:         y,
				Submodule: parts[2],
				HeadHash:  parts[6],
				IndexHash: parts[7],
				Path:      p,
				NFCPath:   textenc.NormalizeNFC(p),
			})

		case strings.HasPrefix(tok, "2 "):
			// 2 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <X><score> <path>\0<origPath>\0
			parts := strings.SplitN(tok, " ", 10)
			if len(parts) < 10 {
				continue
			}
			xy := parts[1]
			var x, y byte = '.', '.'
			if len(xy) >= 2 {
				x, y = xy[0], xy[1]
			}
			p := parts[9]
			origPath := ""
			if i+1 < len(rawTokens) {
				i++
				origPath = string(rawTokens[i])
			}
			out.Entries = append(out.Entries, Entry{
				Kind:       EntryRenameCopy,
				XY:         xy,
				X:          x,
				Y:          y,
				Submodule:  parts[2],
				HeadHash:   parts[6],
				IndexHash:  parts[7],
				Path:       p,
				OldPath:    origPath,
				NFCPath:    textenc.NormalizeNFC(p),
				NFCOldPath: textenc.NormalizeNFC(origPath),
			})

		case strings.HasPrefix(tok, "u "):
			// u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
			parts := strings.SplitN(tok, " ", 11)
			if len(parts) < 11 {
				continue
			}
			xy := parts[1]
			var x, y byte = 'U', 'U'
			if len(xy) >= 2 {
				x, y = xy[0], xy[1]
			}
			p := parts[10]
			out.Entries = append(out.Entries, Entry{
				Kind:      EntryUnmerged,
				XY:        xy,
				X:         x,
				Y:         y,
				Submodule: parts[2],
				HeadHash:  parts[7],
				IndexHash: parts[8],
				Path:      p,
				NFCPath:   textenc.NormalizeNFC(p),
			})

		case strings.HasPrefix(tok, "? "):
			p := tok[2:]
			isDir := strings.HasSuffix(p, "/")
			cleanNFC := textenc.NormalizeNFC(strings.TrimSuffix(p, "/"))
			out.Entries = append(out.Entries, Entry{
				Kind:       EntryUntracked,
				XY:         "??",
				X:          '?',
				Y:          '?',
				Path:       p,
				NFCPath:    cleanNFC,
				IsDirEntry: isDir,
			})

		case strings.HasPrefix(tok, "! "):
			p := tok[2:]
			isDir := strings.HasSuffix(p, "/")
			cleanNFC := textenc.NormalizeNFC(strings.TrimSuffix(p, "/"))
			out.Entries = append(out.Entries, Entry{
				Kind:       EntryIgnored,
				XY:         "!!",
				X:          '!',
				Y:          '!',
				Path:       p,
				NFCPath:    cleanNFC,
				IsDirEntry: isDir,
			})
		}
	}

	return out
}

func parseBranchHeader(b *BranchInfo, line string) {
	switch {
	case strings.HasPrefix(line, "branch.oid "):
		b.OID = strings.TrimPrefix(line, "branch.oid ")
	case strings.HasPrefix(line, "branch.head "):
		b.Head = strings.TrimPrefix(line, "branch.head ")
	case strings.HasPrefix(line, "branch.upstream "):
		b.Upstream = strings.TrimPrefix(line, "branch.upstream ")
		b.HasUpstream = b.Upstream != ""
	case strings.HasPrefix(line, "branch.ab "):
		rest := strings.TrimPrefix(line, "branch.ab ")
		fields := strings.Fields(rest)
		if len(fields) >= 2 {
			if a, err := strconv.Atoi(strings.TrimPrefix(fields[0], "+")); err == nil {
				b.Ahead = a
			}
			if bh, err := strconv.Atoi(strings.TrimPrefix(fields[1], "-")); err == nil {
				b.Behind = bh
			}
		}
	}
}
