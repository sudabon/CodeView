package theme

import (
	"path/filepath"
	"strings"
)

// IconSet holds the glyphs used across the UI for a given icon mode.
type IconSet struct {
	Mode string

	Explorer    string
	SCM         string
	ActiveBar   string
	BorderV     string
	ChevronOpen string
	ChevronShut string
	FolderOpen  string
	FolderShut  string
	DefaultFile string
	CollapseAll string
	Refresh     string
	Branch      string
	Symlink     string
	Loading     string
	Dot         string
	Ahead       string
	Behind      string
	ViewList    string
	ViewTree    string

	fileByName map[string]string
	fileByExt  map[string]string
}

// Icons returns the IconSet for "nerd", "unicode", or "ascii".
// Unknown modes fall back to "nerd".
func Icons(mode string) IconSet {
	switch mode {
	case "ascii":
		return asciiIcons()
	case "unicode":
		return unicodeIcons()
	default:
		return nerdIcons()
	}
}

// FileIcon returns the icon for a filename in this IconSet.
func (ic IconSet) FileIcon(name string) string {
	if ic.Mode != "nerd" {
		return ic.DefaultFile
	}
	lower := strings.ToLower(name)
	if v, ok := ic.fileByName[lower]; ok {
		return v
	}
	ext := strings.ToLower(filepath.Ext(lower))
	if v, ok := ic.fileByExt[ext]; ok {
		return v
	}
	return ic.DefaultFile
}

func asciiIcons() IconSet {
	return IconSet{
		Mode:        "ascii",
		Explorer:    "E",
		SCM:         "G",
		ActiveBar:   "|",
		BorderV:     "|",
		ChevronOpen: "v",
		ChevronShut: ">",
		FolderOpen:  "",
		FolderShut:  "",
		DefaultFile: "",
		CollapseAll: "-",
		Refresh:     "R",
		Branch:      "*",
		Symlink:     "->",
		Loading:     "...",
		Dot:         "*",
		Ahead:       "+",
		Behind:      "-",
		ViewList:    "L",
		ViewTree:    "T",
	}
}

func unicodeIcons() IconSet {
	return IconSet{
		Mode:        "unicode",
		Explorer:    "▤",
		SCM:         "⎇",
		ActiveBar:   "▎",
		BorderV:     "│",
		ChevronOpen: "▾",
		ChevronShut: "▸",
		FolderOpen:  "",
		FolderShut:  "",
		DefaultFile: "",
		CollapseAll: "⊟",
		Refresh:     "↻",
		Branch:      "⎇",
		Symlink:     "→",
		Loading:     "…",
		Dot:         "●",
		Ahead:       "↑",
		Behind:      "↓",
		ViewList:    "≡",
		ViewTree:    "⊞",
	}
}

func nerdIcons() IconSet {
	return IconSet{
		Mode:        "nerd",
		Explorer:    "\ueaf0", // nf-cod-files
		SCM:         "\uea68", // nf-cod-source_control
		ActiveBar:   "▎",
		BorderV:     "│",
		ChevronOpen: "▾",
		ChevronShut: "▸",
		FolderOpen:  "\ue5fe", // nf-custom-folder_open
		FolderShut:  "\ue5ff", // nf-custom-folder
		DefaultFile: "\uf15b", // nf-fa-file
		CollapseAll: "\ueac5", // nf-cod-collapse_all
		Refresh:     "\ueb37", // nf-cod-refresh
		Branch:      "\ue0a0", // nf-pl-branch
		Symlink:     "→",
		Loading:     "…",
		Dot:         "●",
		Ahead:       "↑",
		Behind:      "↓",
		ViewList:    "\ueb83", // nf-cod-list_flat
		ViewTree:    "\ueb84", // nf-cod-list_tree
		fileByName: map[string]string{
			"dockerfile":      "\uf308", // Docker
			"makefile":        "\ue673", // Make
			"go.mod":          "\ue627", // Go
			"go.sum":          "\ue627", // Go
			"package.json":    "\ue71e", // npm/Node
			"cargo.toml":      "\ue7a8", // Rust
			"readme.md":       "\ue73e", // Markdown
			".gitignore":      "\ue702", // Git
			".gitattributes":  "\ue702", // Git
			".gitmodules":     "\ue702", // Git
			".env":            "\uf462", // Env
			".editorconfig":   "\ue652", // EditorConfig
			"license":         "\uf2c2", // License
			"cmakelists.txt":  "\ue615", // Config
		},
		fileByExt: map[string]string{
			".go":      "\ue627", // Go
			".ts":      "\ue628", // TypeScript
			".tsx":     "\ue7ba", // React TS
			".js":      "\ue74e", // JavaScript
			".jsx":     "\ue7ba", // React JS
			".mjs":     "\ue74e", // JavaScript
			".cjs":     "\ue74e", // JavaScript
			".json":    "\ue60b", // JSON
			".md":      "\ue73e", // Markdown
			".yaml":    "\ue6a8", // YAML
			".yml":     "\ue6a8", // YAML
			".toml":    "\ue6b2", // TOML
			".py":      "\ue73c", // Python
			".rs":      "\ue7a8", // Rust
			".c":       "\ue61e", // C
			".h":       "\ue61e", // C Header
			".cpp":     "\ue61d", // C++
			".cc":      "\ue61d", // C++
			".hpp":     "\ue61d", // C++ Header
			".java":    "\ue738", // Java
			".rb":      "\ue791", // Ruby
			".php":     "\ue73d", // PHP
			".sh":      "\uf489", // Shell
			".bash":    "\uf489", // Bash
			".zsh":     "\uf489", // Zsh
			".html":    "\ue736", // HTML
			".css":     "\ue749", // CSS
			".scss":    "\ue603", // SCSS
			".sql":     "\ue706", // SQL
			".xml":     "\ue619", // XML
			".svg":     "\uf1c5", // Image/SVG
			".png":     "\uf1c5", // Image
			".jpg":     "\uf1c5", // Image
			".jpeg":    "\uf1c5", // Image
			".gif":     "\uf1c5", // Image
			".webp":    "\uf1c5", // Image
			".vue":     "\ue6a0", // Vue
			".svelte":  "\ue697", // Svelte
			".proto":   "\ue6b1", // Protobuf
			".graphql": "\ue662", // GraphQL
			".lock":    "\uf023", // Lock
			".txt":     "\uf15c", // Text
		},
	}
}
