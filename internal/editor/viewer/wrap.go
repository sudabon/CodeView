package viewer

import (
	"github.com/rivo/uniseg"

	"github.com/sudabon/codeview/internal/textenc"
)

// wrapChunk describes a single visual row slice [StartCol, EndCol) of a logical line.
type wrapChunk struct {
	StartCol int
	EndCol   int
}

// wrapTable caches the logical-line -> visual-rows mapping for a specific body width
// and document version.
type wrapTable struct {
	width           int
	tabSize         int
	docGen          uint64
	lineCount       int
	chunks          [][]wrapChunk
	lineStartVisual []int
	totalVisual     int
}

func (w *wrapTable) validFor(width, tabSize int, docGen uint64, lineCount int) bool {
	return w != nil && w.width == width && w.tabSize == tabSize && w.docGen == docGen && w.lineCount == lineCount
}

func buildWrapTable(lines []string, width, tabSize int, docGen uint64) *wrapTable {
	if width < 1 {
		width = 1
	}
	if tabSize <= 0 {
		tabSize = 4
	}
	wt := &wrapTable{
		width:           width,
		tabSize:         tabSize,
		docGen:          docGen,
		lineCount:       len(lines),
		chunks:          make([][]wrapChunk, len(lines)),
		lineStartVisual: make([]int, len(lines)),
	}
	vis := 0
	for i, raw := range lines {
		wt.lineStartVisual[i] = vis
		ch := wrapDisplayLine(raw, tabSize, width)
		wt.chunks[i] = ch
		vis += len(ch)
	}
	wt.totalVisual = vis
	return wt
}

func wrapDisplayLine(raw string, tabSize, maxW int) []wrapChunk {
	if maxW < 1 {
		maxW = 1
	}
	expanded := textenc.ExpandTabs(textenc.Sanitize(raw), tabSize)
	totalW := textenc.Width(expanded)
	if totalW <= maxW {
		return []wrapChunk{{StartCol: 0, EndCol: totalW}}
	}

	var out []wrapChunk
	chunkStart := 0
	col := 0
	curW := 0

	gr := uniseg.NewGraphemes(expanded)
	for gr.Next() {
		gw := textenc.Width(gr.Str())
		if gw == 0 {
			continue
		}
		if curW > 0 && curW+gw > maxW {
			out = append(out, wrapChunk{StartCol: chunkStart, EndCol: col})
			chunkStart = col
			curW = 0
		}
		col += gw
		curW += gw
		if curW >= maxW {
			out = append(out, wrapChunk{StartCol: chunkStart, EndCol: col})
			chunkStart = col
			curW = 0
		}
	}
	if chunkStart < col || len(out) == 0 {
		out = append(out, wrapChunk{StartCol: chunkStart, EndCol: col})
	}
	return out
}
