package viewer

import (
	"os"
	"strings"
)

// ConflictRegionKind classifies a line inside a merge-conflicted file (SPEC §7.4, Design D8).
type ConflictRegionKind int

const (
	ConflictNone ConflictRegionKind = iota
	ConflictMarker
	ConflictCurrent
	ConflictCommon
	ConflictIncoming
)

// ConflictBlock records the 0-based line indices of a single conflict block.
type ConflictBlock struct {
	StartLine int // 0-based line of "<<<<<<<"
	BaseLine  int // 0-based line of "|||||||" (diff3/zdiff3), or -1 if absent
	SepLine   int // 0-based line of "=======", or -1 if unclosed
	EndLine   int // 0-based line of ">>>>>>>", or -1 if unclosed
}

// ConflictAnalysis holds all detected conflict blocks and per-line classifications.
type ConflictAnalysis struct {
	Blocks     []ConflictBlock
	LineKinds  []ConflictRegionKind
	HasMarkers bool
}

// DetectConflicts scans lines for standard 2-way and diff3/zdiff3 conflict markers
// starting at column 0 ("<<<<<<<", "|||||||", "=======", ">>>>>>>").
func DetectConflicts(lines []string) ConflictAnalysis {
	res := ConflictAnalysis{
		LineKinds: make([]ConflictRegionKind, len(lines)),
	}
	if len(lines) == 0 {
		return res
	}

	const (
		stateNormal = iota
		stateCurrent
		stateCommon
		stateIncoming
	)

	state := stateNormal
	cur := ConflictBlock{StartLine: -1, BaseLine: -1, SepLine: -1, EndLine: -1}

	for i, line := range lines {
		switch {
		case isConflictStart(line):
			res.HasMarkers = true
			res.LineKinds[i] = ConflictMarker
			if state != stateNormal {
				// Record previous unclosed block before starting a new one.
				res.Blocks = append(res.Blocks, cur)
			}
			cur = ConflictBlock{StartLine: i, BaseLine: -1, SepLine: -1, EndLine: -1}
			state = stateCurrent

		case state == stateCurrent && isConflictBase(line):
			res.HasMarkers = true
			res.LineKinds[i] = ConflictMarker
			cur.BaseLine = i
			state = stateCommon

		case (state == stateCurrent || state == stateCommon) && isConflictSep(line):
			res.HasMarkers = true
			res.LineKinds[i] = ConflictMarker
			cur.SepLine = i
			state = stateIncoming

		case isConflictEnd(line):
			res.HasMarkers = true
			res.LineKinds[i] = ConflictMarker
			if state != stateNormal {
				cur.EndLine = i
				res.Blocks = append(res.Blocks, cur)
				cur = ConflictBlock{StartLine: -1, BaseLine: -1, SepLine: -1, EndLine: -1}
				state = stateNormal
			}

		default:
			switch state {
			case stateCurrent:
				res.LineKinds[i] = ConflictCurrent
			case stateCommon:
				res.LineKinds[i] = ConflictCommon
			case stateIncoming:
				res.LineKinds[i] = ConflictIncoming
			}
		}
	}

	if state != stateNormal {
		res.Blocks = append(res.Blocks, cur)
	}

	return res
}

func isConflictStart(line string) bool {
	return strings.HasPrefix(line, "<<<<<<<")
}

func isConflictBase(line string) bool {
	return strings.HasPrefix(line, "|||||||")
}

func isConflictSep(line string) bool {
	return line == "=======" || strings.HasPrefix(line, "======= ") || strings.HasPrefix(line, "=======\t")
}

func isConflictEnd(line string) bool {
	return strings.HasPrefix(line, ">>>>>>>")
}

// FileHasConflictMarkers reads absPath from disk and reports whether any conflict markers remain.
func FileHasConflictMarkers(absPath string) (bool, error) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return false, err
	}
	lines := splitLines(string(data))
	return DetectConflicts(lines).HasMarkers, nil
}
