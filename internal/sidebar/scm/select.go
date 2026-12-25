package scm

import (
	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/selection"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// Selectable returns the text of the sidebar that can be selected with the mouse:
// the branch, section titles, folders and file names.
func (m Model) Selectable(icons theme.IconSet) selection.Surface {
	if m.RepoState != git.RepoReady && m.RepoState != git.RepoUnknown {
		return selection.List{}
	}
	lead, branch := branchParts(m.Status.Branch, icons)
	return selection.List{
		Fixed:  selection.ListRow{Lead: " " + lead, Text: branch},
		Len:    len(m.Rows),
		Scroll: m.Scroll,
		Row: func(i, w int) selection.ListRow {
			row := m.Rows[i]
			switch row.Kind {
			case RowSectionHeader:
				lead, title := m.sectionParts(row, icons)
				count, actions := sectionTail(row, w)
				return selection.ListRow{Lead: lead, Text: title, TailW: textenc.Width(count + actions)}
			case RowFolder:
				lead, label := m.folderParts(row, icons)
				return selection.ListRow{Lead: lead, Text: label}
			default:
				p := m.itemParts(row, w)
				return selection.ListRow{Lead: p.prefix, Text: p.name + p.dir, TailW: textenc.Width(p.badge)}
			}
		},
	}
}
