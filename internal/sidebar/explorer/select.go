package explorer

import (
	"github.com/sudabon/codeview/internal/selection"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

// Selectable returns the text of the sidebar that can be selected with the mouse:
// the root folder's name and the names in the tree.
func (m Model) Selectable(icons theme.IconSet) selection.Surface {
	lead, name := m.rootParts(icons)
	return selection.List{
		Fixed:  selection.ListRow{Lead: lead, Text: name},
		Len:    len(m.Tree.Visible),
		Scroll: m.Scroll,
		Row: func(i, w int) selection.ListRow {
			row := m.Tree.Visible[i]
			lead, label, _ := m.rowParts(row, icons)
			tailW := textenc.Width(m.rowBadge(row, icons))
			if tailW >= w {
				tailW = 0
			}
			return selection.ListRow{Lead: lead, Text: label, TailW: tailW}
		},
	}
}
