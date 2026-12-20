package fstree

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/textenc"
)

// Options controls filtering, sorting, and compacting of the tree.
type Options struct {
	Exclude        []string
	ShowHidden     bool
	HideIgnored    bool
	CompactFolders bool
	Sort           string
}

// Entry is a lightweight directory entry returned by async os.ReadDir commands.
type Entry struct {
	RawName   string
	Path      string
	IsDir     bool
	IsSymlink bool
}

// DirLoadedMsg carries the result of an asynchronous single-directory read.
type DirLoadedMsg struct {
	Path    string
	Gen     uint64
	Entries []Entry
	Err     error
}

// Node represents a file or directory in the lazy-loaded filesystem tree.
type Node struct {
	Path      string
	RawName   string // exact OS filename for filesystem operations
	Name      string // NFC-normalized display name
	IsDir     bool
	IsSymlink bool
	Parent    *Node
	Children  []*Node
	Loaded    bool
	Loading   bool
	Expanded  bool
	LoadErr   error
}

// RowKind distinguishes regular nodes from synthetic loading/error rows.
type RowKind int

const (
	RowNode RowKind = iota
	RowLoading
	RowError
)

// Row is a single flattened item in the visible list rendered by the explorer.
type Row struct {
	Kind  RowKind
	Node  *Node   // leaf node for RowNode; parent directory for RowLoading/RowError
	Chain []*Node // compacted folder chain for RowNode (length >= 1)
	Label string  // display label (NFC, e.g. "cmd/codeview")
	Depth int
	Err   error
}

// Expanded reports whether this row (its leaf node) is currently expanded.
func (r Row) Expanded() bool {
	if r.Kind != RowNode || r.Node == nil {
		return false
	}
	return r.Node.Expanded
}

// IsDir reports whether this row represents a directory.
func (r Row) IsDir() bool {
	return r.Kind == RowNode && r.Node != nil && r.Node.IsDir
}

// Tree maintains the lazy-loaded node hierarchy and its cached flat visible row list.
type Tree struct {
	Root      *Node
	Opts      Options
	Filter    string
	Visible   []Row
	Gen       uint64
	IsIgnored func(absPath string) bool

	byPath map[string]*Node
}

// New creates a new Tree rooted at rootPath without reading the filesystem yet.
func New(rootPath string, opts Options) *Tree {
	if opts.Sort == "" {
		opts.Sort = SortDefault
	}
	rawBase := filepath.Base(rootPath)
	root := &Node{
		Path:     rootPath,
		RawName:  rawBase,
		Name:     textenc.NormalizeNFC(rawBase),
		IsDir:    true,
		Expanded: true,
		Loading:  true,
	}
	t := &Tree{
		Root:   root,
		Opts:   opts,
		byPath: map[string]*Node{rootPath: root},
	}
	t.RebuildVisible()
	return t
}

// ReadDirEntries reads a single directory level without descending into subdirectories
// or following symlinks recursively.
func ReadDirEntries(dirPath string) ([]Entry, error) {
	dirEntries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		rawName := de.Name()
		fullPath := filepath.Join(dirPath, rawName)
		isSymlink := de.Type()&os.ModeSymlink != 0
		isDir := de.IsDir()
		if isSymlink {
			// Check target type once without recursing.
			if info, statErr := os.Stat(fullPath); statErr == nil && info.IsDir() {
				isDir = true
			}
		}
		entries = append(entries, Entry{
			RawName:   rawName,
			Path:      fullPath,
			IsDir:     isDir,
			IsSymlink: isSymlink,
		})
	}
	return entries, nil
}

// LoadDirCmd returns a tea.Cmd that asynchronously reads dirPath.
func LoadDirCmd(dirPath string, gen uint64) tea.Cmd {
	return func() tea.Msg {
		entries, err := ReadDirEntries(dirPath)
		return DirLoadedMsg{
			Path:    dirPath,
			Gen:     gen,
			Entries: entries,
			Err:     err,
		}
	}
}

// LoadRootCmd returns the initial async command to read only the root directory.
func (t *Tree) LoadRootCmd() tea.Cmd {
	t.Root.Loading = true
	return LoadDirCmd(t.Root.Path, t.Gen)
}

// FindByPath returns the loaded node at path, if present.
func (t *Tree) FindByPath(path string) *Node {
	return t.byPath[path]
}

// ApplyDirLoaded integrates a DirLoadedMsg into the node tree and rebuilds visible rows.
// Returns true if the message applied to an existing node in this tree.
func (t *Tree) ApplyDirLoaded(msg DirLoadedMsg) bool {
	if msg.Gen < t.Gen {
		return false
	}
	node, ok := t.byPath[msg.Path]
	if !ok || !node.IsDir {
		return false
	}

	node.Loading = false
	node.Loaded = true
	node.LoadErr = msg.Err
	if msg.Err != nil {
		node.Children = nil
		t.RebuildVisible()
		return true
	}

	// Preserve existing expanded/loaded child subtrees across reloads.
	prevByPath := make(map[string]*Node, len(node.Children))
	for _, c := range node.Children {
		prevByPath[c.Path] = c
	}

	children := make([]*Node, 0, len(msg.Entries))
	for _, e := range msg.Entries {
		if t.isExcluded(e.RawName) {
			continue
		}
		if existing, ok := prevByPath[e.Path]; ok && existing.IsDir == e.IsDir && existing.IsSymlink == e.IsSymlink {
			existing.Parent = node
			children = append(children, existing)
			continue
		}
		child := &Node{
			Path:      e.Path,
			RawName:   e.RawName,
			Name:      textenc.NormalizeNFC(e.RawName),
			IsDir:     e.IsDir,
			IsSymlink: e.IsSymlink,
			Parent:    node,
		}
		t.byPath[child.Path] = child
		children = append(children, child)
	}

	SortNodes(children, t.Opts.Sort)
	node.Children = children
	t.RebuildVisible()
	return true
}

// ExpandRow expands a directory row, triggering async loading if not yet loaded.
func (t *Tree) ExpandRow(row Row) tea.Cmd {
	if row.Kind != RowNode || row.Node == nil || !row.Node.IsDir {
		return nil
	}
	for _, n := range row.Chain {
		n.Expanded = true
	}
	leaf := row.Node
	leaf.Expanded = true
	if !leaf.Loaded && !leaf.Loading {
		leaf.Loading = true
		t.RebuildVisible()
		return LoadDirCmd(leaf.Path, t.Gen)
	}
	t.RebuildVisible()
	return nil
}

// CollapseRow collapses a directory row (all nodes in a compacted chain).
func (t *Tree) CollapseRow(row Row) {
	if row.Kind != RowNode || row.Node == nil || !row.Node.IsDir {
		return
	}
	for _, n := range row.Chain {
		n.Expanded = false
	}
	row.Node.Expanded = false
	t.RebuildVisible()
}

// ToggleRow expands a collapsed directory row or collapses an expanded one.
func (t *Tree) ToggleRow(row Row) tea.Cmd {
	if row.Kind != RowNode || row.Node == nil || !row.Node.IsDir {
		return nil
	}
	if row.Node.Expanded {
		t.CollapseRow(row)
		return nil
	}
	return t.ExpandRow(row)
}

// CollapseAll collapses all expanded folders under the root.
func (t *Tree) CollapseAll() {
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			c.Expanded = false
			walk(c)
		}
	}
	walk(t.Root)
	t.RebuildVisible()
}

// ToggleHidden flips ShowHidden and rebuilds the visible list.
func (t *Tree) ToggleHidden() {
	t.Opts.ShowHidden = !t.Opts.ShowHidden
	t.RebuildVisible()
}

// SetHideIgnored updates HideIgnored and rebuilds the visible list.
func (t *Tree) SetHideIgnored(hide bool) {
	t.Opts.HideIgnored = hide
	t.RebuildVisible()
}

// ExpandedDirs returns the absolute paths of the root and all currently expanded directories.
func (t *Tree) ExpandedDirs() []string {
	var dirs []string
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil || !n.IsDir {
			return
		}
		if n == t.Root || n.Expanded {
			dirs = append(dirs, n.Path)
			for _, c := range n.Children {
				if c.IsDir && c.Expanded {
					walk(c)
				}
			}
		}
	}
	walk(t.Root)
	return dirs
}

// IsDirExpanded reports whether dirPath is the root or a currently expanded directory in the tree.
func (t *Tree) IsDirExpanded(dirPath string) bool {
	n := t.byPath[dirPath]
	if n == nil || !n.IsDir {
		return false
	}
	return n == t.Root || n.Expanded
}

// ReloadDirCmd returns a tea.Cmd to reload a single directory if it is currently loaded/expanded.
func (t *Tree) ReloadDirCmd(dirPath string) tea.Cmd {
	n := t.byPath[dirPath]
	if n == nil || !n.IsDir {
		return nil
	}
	if n != t.Root && !n.Expanded {
		return nil
	}
	return LoadDirCmd(n.Path, t.Gen)
}

// SetFilter updates the filter query (NFC-normalized) and rebuilds the visible list.
func (t *Tree) SetFilter(query string) {
	t.Filter = textenc.NormalizeNFC(query)
	t.RebuildVisible()
}

// ReloadExpandedCmd increments generation and returns async load commands for
// the root and every currently expanded directory.
func (t *Tree) ReloadExpandedCmd() tea.Cmd {
	t.Gen++
	gen := t.Gen
	var cmds []tea.Cmd
	var walk func(n *Node)
	walk = func(n *Node) {
		if !n.IsDir {
			return
		}
		if n == t.Root || n.Expanded {
			n.Loading = true
			cmds = append(cmds, LoadDirCmd(n.Path, gen))
			for _, c := range n.Children {
				if c.IsDir && c.Expanded {
					walk(c)
				}
			}
		}
	}
	walk(t.Root)
	t.RebuildVisible()
	return tea.Batch(cmds...)
}

// IsEmpty reports whether the root directory has finished loading with zero visible entries.
func (t *Tree) IsEmpty() bool {
	if !t.Root.Loaded || t.Root.Loading || t.Root.LoadErr != nil {
		return false
	}
	return len(t.visibleChildren(t.Root)) == 0
}

// RebuildVisible recomputes t.Visible from the current node tree, options, and filter.
func (t *Tree) RebuildVisible() {
	t.Visible = t.Visible[:0]
	if !t.Root.Expanded {
		return
	}
	if t.Filter != "" {
		t.flattenFiltered(t.Root, 0, strings.ToLower(t.Filter))
		return
	}
	if t.Root.Loading && !t.Root.Loaded {
		t.Visible = append(t.Visible, Row{
			Kind:  RowLoading,
			Node:  t.Root,
			Depth: 0,
		})
		return
	}
	if t.Root.LoadErr != nil {
		t.Visible = append(t.Visible, Row{
			Kind:  RowError,
			Node:  t.Root,
			Depth: 0,
			Err:   t.Root.LoadErr,
		})
		return
	}
	for _, child := range t.visibleChildren(t.Root) {
		t.flattenNode(child, 0)
	}
}

func (t *Tree) flattenNode(n *Node, depth int) {
	chain := []*Node{n}
	label := n.Name
	leaf := n

	if t.Opts.CompactFolders && leaf.IsDir && !leaf.IsSymlink {
		for leaf.Loaded && !leaf.Loading && leaf.LoadErr == nil {
			vc := t.visibleChildren(leaf)
			if len(vc) == 1 && vc[0].IsDir && !vc[0].IsSymlink {
				leaf = vc[0]
				chain = append(chain, leaf)
				label += "/" + leaf.Name
			} else {
				break
			}
		}
	}

	t.Visible = append(t.Visible, Row{
		Kind:  RowNode,
		Node:  leaf,
		Chain: chain,
		Label: label,
		Depth: depth,
	})

	if !leaf.IsDir || !leaf.Expanded {
		return
	}
	if leaf.Loading && !leaf.Loaded {
		t.Visible = append(t.Visible, Row{
			Kind:  RowLoading,
			Node:  leaf,
			Depth: depth + 1,
		})
		return
	}
	if leaf.LoadErr != nil {
		t.Visible = append(t.Visible, Row{
			Kind:  RowError,
			Node:  leaf,
			Depth: depth + 1,
			Err:   leaf.LoadErr,
		})
		return
	}
	for _, child := range t.visibleChildren(leaf) {
		t.flattenNode(child, depth+1)
	}
}

func (t *Tree) flattenFiltered(parent *Node, depth int, lowerQuery string) bool {
	matchedAny := false
	for _, child := range t.visibleChildren(parent) {
		selfMatch := strings.Contains(strings.ToLower(child.Name), lowerQuery)
		startIdx := len(t.Visible)
		row := Row{
			Kind:  RowNode,
			Node:  child,
			Chain: []*Node{child},
			Label: child.Name,
			Depth: depth,
		}
		t.Visible = append(t.Visible, row)

		descMatch := false
		if child.IsDir && child.Loaded && child.LoadErr == nil {
			descMatch = t.flattenFiltered(child, depth+1, lowerQuery)
		}

		if selfMatch || descMatch {
			matchedAny = true
		} else {
			t.Visible = t.Visible[:startIdx]
		}
	}
	return matchedAny
}

func (t *Tree) visibleChildren(n *Node) []*Node {
	if len(n.Children) == 0 {
		return nil
	}
	out := make([]*Node, 0, len(n.Children))
	for _, c := range n.Children {
		if !t.Opts.ShowHidden && strings.HasPrefix(c.RawName, ".") {
			continue
		}
		if t.Opts.HideIgnored && t.IsIgnored != nil && t.IsIgnored(c.Path) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (t *Tree) isExcluded(rawName string) bool {
	nfcName := textenc.NormalizeNFC(rawName)
	for _, pat := range t.Opts.Exclude {
		if pat == "" {
			continue
		}
		if m, err := filepath.Match(pat, rawName); err == nil && m {
			return true
		}
		if nfcName != rawName {
			if m, err := filepath.Match(pat, nfcName); err == nil && m {
				return true
			}
		}
	}
	return false
}
