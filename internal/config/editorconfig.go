package config

import (
	"strconv"
	"sync"

	"github.com/editorconfig/editorconfig-core-go/v2"
)

// EditorConfigResolver resolves .editorconfig settings (tab_width / indent_size)
// using a directory-level parsed-file cache that can be invalidated when
// .editorconfig changes on disk (Design D6).
type EditorConfigResolver struct {
	mu     sync.Mutex
	parser *editorconfig.CachedParser
}

// NewEditorConfigResolver returns a new resolver with an empty cache.
func NewEditorConfigResolver() *EditorConfigResolver {
	return &EditorConfigResolver{
		parser: editorconfig.NewCachedParser(),
	}
}

// Clear drops all cached .editorconfig parse results (called on watch events).
func (r *EditorConfigResolver) Clear() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.parser = editorconfig.NewCachedParser()
	r.mu.Unlock()
}

// TabSize resolves the effective tab display width for absPath according to SPEC §8.3:
// tab_width takes precedence over numeric indent_size; if neither is defined,
// fallback is returned.
func (r *EditorConfigResolver) TabSize(absPath string, fallback int) int {
	if fallback <= 0 {
		fallback = 4
	}
	if r == nil || absPath == "" {
		return fallback
	}

	r.mu.Lock()
	if r.parser == nil {
		r.parser = editorconfig.NewCachedParser()
	}
	ecCfg := &editorconfig.Config{
		Parser: r.parser,
	}
	def, err := ecCfg.Load(absPath)
	r.mu.Unlock()

	if err != nil || def == nil {
		return fallback
	}

	// Check explicit tab_width first, then numeric indent_size.
	if rawTW, ok := def.Raw["tab_width"]; ok && rawTW != "" && rawTW != "unset" {
		if n, err := strconv.Atoi(rawTW); err == nil && n > 0 {
			return n
		}
	}
	if def.IndentSize != "" && def.IndentSize != "tab" && def.IndentSize != "unset" {
		if n, err := strconv.Atoi(def.IndentSize); err == nil && n > 0 {
			return n
		}
	}
	if def.TabWidth > 0 {
		return def.TabWidth
	}
	return fallback
}
