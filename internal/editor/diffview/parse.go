package diffview

import (
	"bytes"
	"strings"

	"github.com/bluekeyes/go-gitdiff/gitdiff"

	"github.com/sudabon/codeview/internal/highlight"
	"github.com/sudabon/codeview/internal/textenc"
)

// MaxDiffLines caps parsed diff lines to keep huge diffs responsive (SPEC §8.4).
const MaxDiffLines = 20000

// DiffKind classifies the parsed diff outcome.
type DiffKind int

const (
	DiffEmpty DiffKind = iota
	DiffNoChanges
	DiffHunks
	DiffBinary
	DiffRenameOnly
	DiffError
)

// LineKind classifies a rendered row inside the unified diff body.
type LineKind int

const (
	LineContext LineKind = iota
	LineAdded
	LineDeleted
	LineOmitted
)

// DiffLine is a single logical line within a hunk or an omitted-lines separator.
type DiffLine struct {
	Kind         LineKind
	OldLine      int // 1-based, 0 if N/A
	NewLine      int // 1-based, 0 if N/A
	Text         string
	OmittedCount int
	HunkIdx      int
	Segments     []highlight.Segment
}

// Hunk groups contiguous changed/context lines.
type Hunk struct {
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	Header   string
	Lines    []DiffLine
}

// ParsedDiff is the internal representation produced from raw `git diff` output.
type ParsedDiff struct {
	Kind         DiffKind
	OldName      string
	NewName      string
	IsSubmodule  bool
	IsDeleted    bool
	IsNew        bool
	AddedCount   int
	DeletedCount int
	Truncated    bool
	Hunks        []Hunk
	Err          error
}

// Parse converts raw `git diff` output into a ParsedDiff.
// Invalid UTF-8 sequences are replaced with U+FFFD (''), and output exceeding
// MaxDiffLines is truncated with Truncated=true.
func Parse(raw []byte) ParsedDiff {
	if len(bytes.TrimSpace(raw)) == 0 {
		return ParsedDiff{Kind: DiffNoChanges}
	}

	files, _, err := gitdiff.Parse(bytes.NewReader(raw))
	if err != nil {
		return ParsedDiff{Kind: DiffError, Err: err}
	}
	if len(files) == 0 {
		return ParsedDiff{Kind: DiffNoChanges}
	}

	f := files[0]
	out := ParsedDiff{
		OldName:   textenc.NormalizeNFC(strings.ToValidUTF8(f.OldName, "\uFFFD")),
		NewName:   textenc.NormalizeNFC(strings.ToValidUTF8(f.NewName, "\uFFFD")),
		IsDeleted: f.IsDelete,
		IsNew:     f.IsNew,
	}

	if f.IsBinary {
		out.Kind = DiffBinary
		return out
	}

	if f.IsRename && len(f.TextFragments) == 0 {
		out.Kind = DiffRenameOnly
		return out
	}

	if len(f.TextFragments) == 0 {
		out.Kind = DiffNoChanges
		return out
	}

	out.Kind = DiffHunks
	totalLines := 0

	for hi, frag := range f.TextFragments {
		h := Hunk{
			OldStart: int(frag.OldPosition),
			OldLines: int(frag.OldLines),
			NewStart: int(frag.NewPosition),
			NewLines: int(frag.NewLines),
			Header:   strings.TrimSpace(strings.ToValidUTF8(frag.Comment, "\uFFFD")),
		}

		oldNo := int(frag.OldPosition)
		newNo := int(frag.NewPosition)

		for _, l := range frag.Lines {
			if totalLines >= MaxDiffLines {
				out.Truncated = true
				break
			}
			// Replace invalid UTF-8 bytes with '' (SPEC diff-viewer) and trim line endings.
			clean := strings.ToValidUTF8(l.Line, "\uFFFD")
			clean = strings.TrimSuffix(clean, "\n")
			clean = strings.TrimSuffix(clean, "\r")

			if strings.HasPrefix(clean, "Subproject commit ") {
				out.IsSubmodule = true
			}

			var dl DiffLine
			dl.Text = clean
			dl.HunkIdx = hi

			switch l.Op {
			case gitdiff.OpContext:
				dl.Kind = LineContext
				dl.OldLine = oldNo
				dl.NewLine = newNo
				oldNo++
				newNo++
			case gitdiff.OpAdd:
				dl.Kind = LineAdded
				dl.NewLine = newNo
				newNo++
				out.AddedCount++
			case gitdiff.OpDelete:
				dl.Kind = LineDeleted
				dl.OldLine = oldNo
				oldNo++
				out.DeletedCount++
			default:
				continue
			}

			h.Lines = append(h.Lines, dl)
			totalLines++
		}

		if len(h.Lines) > 0 {
			out.Hunks = append(out.Hunks, h)
		}
		if out.Truncated {
			break
		}
	}

	if len(out.Hunks) == 0 {
		out.Kind = DiffNoChanges
	}

	return out
}

// FlattenRows builds the flat list of unified diff rows, inserting LineOmitted
// separators between consecutive hunks (SPEC §8.4).
func FlattenRows(pd ParsedDiff) []DiffLine {
	return FlattenRowsEx(pd, false)
}

// FlattenRowsEx builds unified diff rows; when fullFile is true, LineOmitted
// separator rows are never inserted (SPEC diff-viewer).
func FlattenRowsEx(pd ParsedDiff, fullFile bool) []DiffLine {
	if pd.Kind != DiffHunks || len(pd.Hunks) == 0 {
		return nil
	}
	var rows []DiffLine
	for i, h := range pd.Hunks {
		if i > 0 && !fullFile {
			prev := pd.Hunks[i-1]
			gap := h.NewStart - (prev.NewStart + prev.NewLines)
			if gap <= 0 {
				gap = h.OldStart - (prev.OldStart + prev.OldLines)
			}
			if gap > 0 {
				rows = append(rows, DiffLine{
					Kind:         LineOmitted,
					OmittedCount: gap,
					HunkIdx:      -1,
				})
			}
		}
		rows = append(rows, h.Lines...)
	}
	return rows
}

// HighlightRows highlights unified diff rows by reconstructing the old-version
// text (context + deleted) and new-version text (context + added) from the hunks
// and running chroma on each (Design D7).
func HighlightRows(filename string, rows []DiffLine, styleName string, isLight bool) ([]DiffLine, string) {
	if len(rows) == 0 {
		return rows, highlight.DetectLanguage(filename, "")
	}

	var newLines, oldLines []string
	newMap := make([]int, len(rows))
	oldMap := make([]int, len(rows))
	for i := range rows {
		newMap[i] = -1
		oldMap[i] = -1
		switch rows[i].Kind {
		case LineContext:
			newMap[i] = len(newLines)
			newLines = append(newLines, rows[i].Text)
			oldMap[i] = len(oldLines)
			oldLines = append(oldLines, rows[i].Text)
		case LineAdded:
			newMap[i] = len(newLines)
			newLines = append(newLines, rows[i].Text)
		case LineDeleted:
			oldMap[i] = len(oldLines)
			oldLines = append(oldLines, rows[i].Text)
		}
	}

	newRes, _ := highlight.HighlightLines(filename, newLines, styleName, isLight)
	oldRes, _ := highlight.HighlightLines(filename, oldLines, styleName, isLight)

	lang := newRes.Language
	if lang == "" || lang == highlight.PlainTextLanguage {
		lang = oldRes.Language
	}
	if lang == "" {
		lang = highlight.PlainTextLanguage
	}

	out := make([]DiffLine, len(rows))
	copy(out, rows)
	for i := range out {
		switch out[i].Kind {
		case LineContext, LineAdded:
			if idx := newMap[i]; idx >= 0 && idx < len(newRes.Lines) {
				out[i].Segments = newRes.Lines[idx]
			}
		case LineDeleted:
			if idx := oldMap[i]; idx >= 0 && idx < len(oldRes.Lines) {
				out[i].Segments = oldRes.Lines[idx]
			}
		}
	}
	return out, lang
}
