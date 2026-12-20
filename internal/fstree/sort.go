package fstree

import (
	"sort"
	"unicode"
)

// SortMode controls ordering of directory entries.
const (
	SortDefault    = "default"
	SortMixed      = "mixed"
	SortFilesFirst = "files_first"
)

// NaturalLess compares two strings in case-insensitive natural order
// (e.g., "file2" < "file10", "a.go" < "File2.txt").
func NaturalLess(a, b string) bool {
	ra := []rune(a)
	rb := []rune(b)
	ia, ib := 0, 0

	for ia < len(ra) && ib < len(rb) {
		ca, cb := ra[ia], rb[ib]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			// Scan full digit runs.
			sa, sb := ia, ib
			for ia < len(ra) && unicode.IsDigit(ra[ia]) {
				ia++
			}
			for ib < len(rb) && unicode.IsDigit(rb[ib]) {
				ib++
			}
			// Trim leading zeros for numeric comparison.
			na, nb := sa, sb
			for na < ia && ra[na] == '0' {
				na++
			}
			for nb < ib && rb[nb] == '0' {
				nb++
			}
			lenA, lenB := ia-na, ib-nb
			if lenA != lenB {
				return lenA < lenB
			}
			for k := 0; k < lenA; k++ {
				if ra[na+k] != rb[nb+k] {
					return ra[na+k] < rb[nb+k]
				}
			}
			// Equal numeric value: shorter raw digit sequence (fewer leading zeros) first.
			if (ia - sa) != (ib - sb) {
				return (ia - sa) < (ib - sb)
			}
			continue
		}

		la, lb := unicode.ToLower(ca), unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}

	if len(ra) != len(rb) {
		return len(ra) < len(rb)
	}
	// Deterministic case-sensitive tie-breaker.
	return a < b
}

// SortNodes sorts a slice of child nodes according to sortMode.
func SortNodes(nodes []*Node, sortMode string) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		switch sortMode {
		case SortMixed:
			return NaturalLess(a.Name, b.Name)
		case SortFilesFirst:
			if a.IsDir != b.IsDir {
				return !a.IsDir
			}
			return NaturalLess(a.Name, b.Name)
		default: // SortDefault: directories first
			if a.IsDir != b.IsDir {
				return a.IsDir
			}
			return NaturalLess(a.Name, b.Name)
		}
	})
}
