package git

import (
	"path"
	"strings"
)

// FileStatus represents the effective git display status of a file or folder.
type FileStatus uint8

const (
	StatusNone FileStatus = iota
	StatusIgnored
	StatusUntracked
	StatusAdded
	StatusRenamed
	StatusModified
	StatusDeleted
	StatusConflict
)

// Letter returns the single-character git status badge (SPEC §6.4).
func (s FileStatus) Letter() string {
	switch s {
	case StatusModified:
		return "M"
	case StatusAdded:
		return "A"
	case StatusUntracked:
		return "U"
	case StatusDeleted:
		return "D"
	case StatusRenamed:
		return "R"
	case StatusConflict:
		return "!"
	default:
		return ""
	}
}

// PriorityBand returns the propagation priority tier defined in SPEC §6.4:
// Conflict (4) > Deleted/Modified (3) > Added/Untracked/Renamed (2) > Ignored (1) > None (0).
func PriorityBand(s FileStatus) int {
	switch s {
	case StatusConflict:
		return 4
	case StatusDeleted, StatusModified:
		return 3
	case StatusAdded, StatusUntracked, StatusRenamed:
		return 2
	case StatusIgnored:
		return 1
	default:
		return 0
	}
}

// tieBreakOrder provides deterministic selection within the same PriorityBand
// so folder propagation does not depend on iteration order.
func tieBreakOrder(s FileStatus) int {
	switch s {
	case StatusConflict:
		return 7
	case StatusDeleted:
		return 6
	case StatusModified:
		return 5
	case StatusAdded:
		return 4
	case StatusUntracked:
		return 3
	case StatusRenamed:
		return 2
	case StatusIgnored:
		return 1
	default:
		return 0
	}
}

// HigherPriority returns whichever of a and b has higher propagation priority.
func HigherPriority(a, b FileStatus) FileStatus {
	pa, pb := PriorityBand(a), PriorityBand(b)
	if pa != pb {
		if pa > pb {
			return a
		}
		return b
	}
	if tieBreakOrder(a) >= tieBreakOrder(b) {
		return a
	}
	return b
}

// SCMSection identifies one of the three Source Control sections (SPEC §7.1).
type SCMSection int

const (
	SectionMerge SCMSection = iota
	SectionStaged
	SectionChanges
)

// SCMItem is a single file row inside a Source Control section.
type SCMItem struct {
	Section     SCMSection
	Path        string // raw repo-relative path
	OldPath     string // raw repo-relative old path (for renames)
	NFCPath     string // NFC repo-relative path
	NFCOldPath  string // NFC repo-relative old path
	Status      FileStatus
	Staged      bool
	Untracked   bool
	IsDirEntry  bool
	IsSubmodule bool
	HeadHash    string
	IndexHash   string
	XY          string
}

// CursorKey uniquely identifies an SCM item across status refreshes (Design D12).
func (it SCMItem) CursorKey() string {
	var sec string
	switch it.Section {
	case SectionMerge:
		sec = "merge"
	case SectionStaged:
		sec = "staged"
	default:
		sec = "changes"
	}
	return sec + "\x00" + it.NFCPath
}

// DerivedStatus holds all precomputed lookup tables and SCM sections produced
// once per ParsedStatus (Design D4).
type DerivedStatus struct {
	Branch BranchInfo

	// FileStatuses maps repo-relative NFC path -> effective status (worktree-first).
	FileStatuses map[string]FileStatus
	// DirStatuses maps repo-relative NFC directory path -> highest-priority descendant status.
	DirStatuses map[string]FileStatus
	// EntriesByNFC maps repo-relative NFC path -> raw Entry (for diff auto-reload hash/XY checks).
	EntriesByNFC map[string]Entry

	MergeChanges  []SCMItem
	StagedChanges []SCMItem
	Changes       []SCMItem
}

// TotalChangeCount returns the sum of items across Merge, Staged, and Changes (SPEC §5).
func (d DerivedStatus) TotalChangeCount() int {
	return len(d.MergeChanges) + len(d.StagedChanges) + len(d.Changes)
}

// BuildDerived computes all lookup maps and SCM section slices from parsed status.
func BuildDerived(ps ParsedStatus) DerivedStatus {
	d := DerivedStatus{
		Branch:       ps.Branch,
		FileStatuses: make(map[string]FileStatus, len(ps.Entries)),
		DirStatuses:  make(map[string]FileStatus),
		EntriesByNFC: make(map[string]Entry, len(ps.Entries)),
	}

	for _, e := range ps.Entries {
		nfcPath := e.NFCPath
		if nfcPath == "" {
			continue
		}
		d.EntriesByNFC[nfcPath] = e

		eff := effectiveExplorerStatus(e)
		if eff != StatusNone {
			if prev, ok := d.FileStatuses[nfcPath]; ok {
				d.FileStatuses[nfcPath] = HigherPriority(prev, eff)
			} else {
				d.FileStatuses[nfcPath] = eff
			}

			// If this is a directory entry from --untracked-files=normal (trailing '/'),
			// treat the folder itself as having this status in DirStatuses too.
			if e.IsDirEntry {
				d.DirStatuses[nfcPath] = HigherPriority(d.DirStatuses[nfcPath], eff)
			}

			// Propagate to all ancestor directories up to repo root.
			propagateAncestors(d.DirStatuses, nfcPath, eff)
		}

		// Populate Source Control sections.
		switch e.Kind {
		case EntryUnmerged:
			d.MergeChanges = append(d.MergeChanges, SCMItem{
				Section:     SectionMerge,
				Path:        e.Path,
				NFCPath:     nfcPath,
				Status:      StatusConflict,
				IsSubmodule: e.IsSubmodule(),
				HeadHash:    e.HeadHash,
				IndexHash:   e.IndexHash,
				XY:          e.XY,
			})

		case EntryOrdinary, EntryRenameCopy:
			if e.X != '.' && e.X != 0 {
				d.StagedChanges = append(d.StagedChanges, SCMItem{
					Section:     SectionStaged,
					Path:        e.Path,
					OldPath:     e.OldPath,
					NFCPath:     nfcPath,
					NFCOldPath:  e.NFCOldPath,
					Status:      statusFromByte(e.X),
					Staged:      true,
					IsSubmodule: e.IsSubmodule(),
					HeadHash:    e.HeadHash,
					IndexHash:   e.IndexHash,
					XY:          e.XY,
				})
			}
			if e.Y != '.' && e.Y != 0 {
				d.Changes = append(d.Changes, SCMItem{
					Section:     SectionChanges,
					Path:        e.Path,
					NFCPath:     nfcPath,
					Status:      statusFromByte(e.Y),
					Staged:      false,
					IsSubmodule: e.IsSubmodule(),
					HeadHash:    e.HeadHash,
					IndexHash:   e.IndexHash,
					XY:          e.XY,
				})
			}

		case EntryUntracked:
			d.Changes = append(d.Changes, SCMItem{
				Section:    SectionChanges,
				Path:       e.Path,
				NFCPath:    nfcPath,
				Status:     StatusUntracked,
				Untracked:  true,
				IsDirEntry: e.IsDirEntry,
				XY:         e.XY,
			})
		}
	}

	return d
}

func propagateAncestors(dirMap map[string]FileStatus, nfcPath string, st FileStatus) {
	cur := strings.TrimSuffix(nfcPath, "/")
	for {
		dir := path.Dir(cur)
		if dir == "." || dir == "/" || dir == "" || dir == cur {
			break
		}
		dirMap[dir] = HigherPriority(dirMap[dir], st)
		cur = dir
	}
}

// effectiveExplorerStatus implements the worktree-first rule (SPEC §6.4).
func effectiveExplorerStatus(e Entry) FileStatus {
	switch e.Kind {
	case EntryUnmerged:
		return StatusConflict
	case EntryUntracked:
		return StatusUntracked
	case EntryIgnored:
		return StatusIgnored
	case EntryOrdinary, EntryRenameCopy:
		if e.Y != '.' && e.Y != 0 {
			return statusFromByte(e.Y)
		}
		if e.X != '.' && e.X != 0 {
			return statusFromByte(e.X)
		}
	}
	return StatusNone
}

func statusFromByte(b byte) FileStatus {
	switch b {
	case 'M', 'T':
		return StatusModified
	case 'A':
		return StatusAdded
	case 'D':
		return StatusDeleted
	case 'R', 'C':
		return StatusRenamed
	case 'U':
		return StatusConflict
	case '?':
		return StatusUntracked
	case '!':
		return StatusIgnored
	default:
		return StatusNone
	}
}
