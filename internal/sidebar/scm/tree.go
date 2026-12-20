package scm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sudabon/codeview/internal/git"
	"github.com/sudabon/codeview/internal/i18n"
)

const (
	ViewModeList = "list"
	ViewModeTree = "tree"
)

// FolderCollapseKey returns the stable map key for persisting a folder's collapsed state
// across status refreshes (Design D11).
func FolderCollapseKey(sec git.SCMSection, folderPath string) string {
	return fmt.Sprintf("%d\x00%s", sec, folderPath)
}

type dirNode struct {
	name    string
	path    string
	subDirs map[string]*dirNode
	files   []git.SCMItem
}

func newDirNode(name, fullPath string) *dirNode {
	return &dirNode{
		name:    name,
		path:    fullPath,
		subDirs: make(map[string]*dirNode),
	}
}

// BuildTreeRows constructs a directory-tree flattened row slice per section with
// compact folders applied (SPEC §7.1, Design D11).
func BuildTreeRows(
	status git.DerivedStatus,
	collapsed map[git.SCMSection]bool,
	collapsedFolders map[string]bool,
	cat i18n.Catalog,
) []Row {
	var rows []Row
	addSection := func(sec git.SCMSection, title string, items []git.SCMItem) {
		if len(items) == 0 {
			return
		}
		rows = append(rows, Row{
			Kind:    RowSectionHeader,
			Section: sec,
			Title:   title,
			Count:   len(items),
		})
		if collapsed[sec] {
			return
		}

		root := newDirNode("", "")
		for _, it := range items {
			clean := strings.TrimSuffix(it.NFCPath, "/")
			parts := strings.Split(clean, "/")
			if len(parts) <= 1 {
				root.files = append(root.files, it)
				continue
			}
			cur := root
			for i := 0; i < len(parts)-1; i++ {
				seg := parts[i]
				child, ok := cur.subDirs[seg]
				if !ok {
					p := seg
					if cur.path != "" {
						p = cur.path + "/" + seg
					}
					child = newDirNode(seg, p)
					cur.subDirs[seg] = child
				}
				cur = child
			}
			cur.files = append(cur.files, it)
		}

		flattenDirChildren(sec, root, 0, collapsedFolders, &rows)
	}

	addSection(git.SectionMerge, cat.T(i18n.KeySCMMergeChanges), status.MergeChanges)
	addSection(git.SectionStaged, cat.T(i18n.KeySCMStagedChanges), status.StagedChanges)
	addSection(git.SectionChanges, cat.T(i18n.KeySCMChanges), status.Changes)
	return rows
}

func flattenDirChildren(
	sec git.SCMSection,
	parent *dirNode,
	depth int,
	collapsedFolders map[string]bool,
	out *[]Row,
) {
	// Sort subdirectories deterministically (case-insensitive, then exact).
	dirs := make([]*dirNode, 0, len(parent.subDirs))
	for _, d := range parent.subDirs {
		dirs = append(dirs, d)
	}
	sort.Slice(dirs, func(i, j int) bool {
		li, lj := strings.ToLower(dirs[i].name), strings.ToLower(dirs[j].name)
		if li != lj {
			return li < lj
		}
		return dirs[i].name < dirs[j].name
	})

	for _, d := range dirs {
		// Compact single-child directory chains with no direct files (SPEC §7.1).
		label := d.name
		cur := d
		for len(cur.files) == 0 && len(cur.subDirs) == 1 {
			var only *dirNode
			for _, sub := range cur.subDirs {
				only = sub
			}
			label = label + "/" + only.name
			cur = only
		}

		items := collectDirItems(cur)
		*out = append(*out, Row{
			Kind:        RowFolder,
			Section:     sec,
			FolderPath:  cur.path,
			FolderLabel: label,
			Depth:       depth,
			Items:       items,
			Count:       len(items),
		})
		if !collapsedFolders[FolderCollapseKey(sec, cur.path)] {
			flattenDirChildren(sec, cur, depth+1, collapsedFolders, out)
		}
	}

	// Sort direct files deterministically.
	files := make([]git.SCMItem, len(parent.files))
	copy(files, parent.files)
	sort.Slice(files, func(i, j int) bool {
		li, lj := strings.ToLower(files[i].NFCPath), strings.ToLower(files[j].NFCPath)
		if li != lj {
			return li < lj
		}
		return files[i].NFCPath < files[j].NFCPath
	})
	for _, it := range files {
		*out = append(*out, Row{
			Kind:    RowItem,
			Section: sec,
			Depth:   depth,
			Item:    it,
		})
	}
}

func collectDirItems(n *dirNode) []git.SCMItem {
	var out []git.SCMItem
	dirs := make([]*dirNode, 0, len(n.subDirs))
	for _, d := range n.subDirs {
		dirs = append(dirs, d)
	}
	sort.Slice(dirs, func(i, j int) bool {
		return dirs[i].name < dirs[j].name
	})
	for _, d := range dirs {
		out = append(out, collectDirItems(d)...)
	}
	files := make([]git.SCMItem, len(n.files))
	copy(files, n.files)
	sort.Slice(files, func(i, j int) bool {
		return files[i].NFCPath < files[j].NFCPath
	})
	out = append(out, files...)
	return out
}
