package tabs

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/sudabon/codeview/internal/editor/viewer"
	"github.com/sudabon/codeview/internal/i18n"
	"github.com/sudabon/codeview/internal/textenc"
	"github.com/sudabon/codeview/internal/theme"
)

func makeViewerFactory() func() viewer.Model {
	return func() viewer.Model {
		return viewer.New(4, true, false, i18n.Default)
	}
}

func loadTab(m *Model, idx int, path string) {
	gen := m.Tabs[idx].Viewer.Gen
	m.ApplyFileLoaded(viewer.FileLoadedMsg{
		Path:       path,
		RelPath:    path,
		Gen:        gen,
		Kind:       viewer.KindText,
		Lines:      []string{"line 1", "line 2"},
		LineEnding: "LF",
		Encoding:   "UTF-8",
	})
}

func TestTabLifecyclePreviewPinnedMRUAndEviction(t *testing.T) {
	m := New(12)
	vf := makeViewerFactory()

	// 1. Open preview tab a.go.
	idx, needLoad, _ := m.OpenPreview("/repo/a.go", "a.go", vf)
	if idx != 0 || !needLoad || m.Len() != 1 || !m.Tabs[0].Preview {
		t.Fatalf("open preview a.go: idx=%d needLoad=%v len=%d", idx, needLoad, m.Len())
	}
	loadTab(&m, idx, "/repo/a.go")

	// 2. Preview b.go replaces preview tab in place (count stays 1).
	idx, needLoad, _ = m.OpenPreview("/repo/b.go", "b.go", vf)
	if idx != 0 || !needLoad || m.Len() != 1 || m.Tabs[0].Path != "/repo/b.go" || !m.Tabs[0].Preview {
		t.Fatalf("replace preview with b.go: idx=%d len=%d path=%q", idx, m.Len(), m.Tabs[0].Path)
	}
	loadTab(&m, idx, "/repo/b.go")

	// 3. Pin b.go via PinActive.
	if !m.PinActive() || m.Tabs[0].Preview {
		t.Fatal("PinActive should promote preview tab to pinned")
	}

	// 4. Open pinned c.go -> now 2 pinned tabs [b.go, c.go], active = c.go.
	idx, _, _ = m.OpenPinned("/repo/c.go", "c.go", vf)
	loadTab(&m, idx, "/repo/c.go")
	if m.Len() != 2 || m.ActiveIdx != 1 {
		t.Fatalf("after open pinned c.go: len=%d active=%d", m.Len(), m.ActiveIdx)
	}

	// 5. Previewing already-open pinned b.go activates b.go without creating a new tab.
	idx, needLoad, _ = m.OpenPreview("/repo/b.go", "b.go", vf)
	if idx != 0 || needLoad || m.Len() != 2 || m.ActiveIdx != 0 || m.Tabs[0].Preview {
		t.Fatalf("preview existing pinned b.go: idx=%d needLoad=%v len=%d preview=%v", idx, needLoad, m.Len(), m.Tabs[0].Preview)
	}

	// 6. Open preview d.go -> adds new preview tab [b.go, c.go, d.go*], active = d.go.
	idx, _, _ = m.OpenPreview("/repo/d.go", "d.go", vf)
	loadTab(&m, idx, "/repo/d.go")
	if m.Len() != 3 || !m.Tabs[2].Preview || m.ActiveIdx != 2 {
		t.Fatalf("open preview d.go: len=%d active=%d", m.Len(), m.ActiveIdx)
	}

	// 7. OpenPinned on existing preview d.go promotes it in place to pinned.
	idx, needLoad, _ = m.OpenPinned("/repo/d.go", "d.go", vf)
	if idx != 2 || needLoad || m.Len() != 3 || m.Tabs[2].Preview {
		t.Fatalf("promote d.go via OpenPinned: idx=%d needLoad=%v len=%d preview=%v", idx, needLoad, m.Len(), m.Tabs[2].Preview)
	}

	// 8. MRU close order: MRU is currently [d.go, b.go, c.go].
	// Closing active d.go must activate b.go (not c.go!).
	m.CloseActive()
	if m.Len() != 2 || m.Active().Path != "/repo/b.go" {
		t.Fatalf("after closing active d.go: len=%d active=%q, want /repo/b.go", m.Len(), m.Active().Path)
	}

	// Closing inactive tab c.go keeps b.go active.
	m.CloseIndex(1)
	if m.Len() != 1 || m.Active().Path != "/repo/b.go" {
		t.Fatalf("after closing inactive c.go: len=%d active=%q", m.Len(), m.Active().Path)
	}

	// Closing last tab results in empty editor state.
	m.CloseActive()
	if m.Len() != 0 || m.ActiveIdx != -1 || m.Active() != nil {
		t.Fatalf("after closing last tab: len=%d activeIdx=%d", m.Len(), m.ActiveIdx)
	}
}

func TestMaxTabsEvictsLRUPinnedTab(t *testing.T) {
	m := New(3)
	vf := makeViewerFactory()

	for i := 1; i <= 3; i++ {
		p := fmt.Sprintf("/repo/f%d.go", i)
		idx, _, _ := m.OpenPinned(p, fmt.Sprintf("f%d.go", i), vf)
		loadTab(&m, idx, p)
	}
	// MRU is [f3, f2, f1]. Touch f1 so f2 becomes LRU.
	m.Select(0)
	// MRU is [f1, f3, f2]. Open f4 -> f2 must be evicted.
	idx, _, _ := m.OpenPinned("/repo/f4.go", "f4.go", vf)
	loadTab(&m, idx, "/repo/f4.go")

	if m.Len() != 3 {
		t.Fatalf("Len = %d, want 3", m.Len())
	}
	if m.FindFile("/repo/f2.go") >= 0 {
		t.Fatal("expected LRU tab f2.go to be evicted")
	}
	for _, kept := range []string{"/repo/f1.go", "/repo/f3.go", "/repo/f4.go"} {
		if m.FindFile(kept) < 0 {
			t.Errorf("expected %s to remain open", kept)
		}
	}
}

func TestTabBarRenderingOverflowItalicAndHitTesting(t *testing.T) {
	m := New(12)
	vf := makeViewerFactory()

	idx, _, _ := m.OpenPinned("/repo/model.go", "model.go", vf)
	loadTab(&m, idx, "/repo/model.go")
	idx, _, _ = m.OpenPreview("/repo/main.go", "main.go", vf)
	loadTab(&m, idx, "/repo/main.go")

	// Plain render: " model.go × │ main.go × "
	plain := m.View(50, theme.Plain())
	if w := textenc.Width(plain); w != 50 {
		t.Fatalf("plain tab bar width = %d, want 50", w)
	}
	if !strings.HasPrefix(plain, " model.go × │ main.go × ") {
		t.Errorf("plain tab bar = %q", plain)
	}

	// Dark theme renders italic ANSI (3m) for preview tab main.go.
	styled := m.View(50, theme.Dark(true))
	if w := ansi.StringWidth(styled); w != 50 {
		t.Fatalf("styled tab bar width = %d, want 50", w)
	}
	if !strings.Contains(styled, "\x1b[") {
		t.Errorf("expected ANSI styles in Dark theme tab bar")
	}

	// HitTest: model.go slot is [0..12), '×' is at x=10; sep at 12; main.go is [13..24), '×' at x=22.
	if hit := m.HitTest(3, 50); hit.Kind != HitTab || hit.TabIndex != 0 {
		t.Errorf("HitTest(3) = %+v, want HitTab 0", hit)
	}
	if hit := m.HitTest(10, 50); hit.Kind != HitClose || hit.TabIndex != 0 {
		t.Errorf("HitTest(10) = %+v, want HitClose 0", hit)
	}
	if hit := m.HitTest(15, 50); hit.Kind != HitTab || hit.TabIndex != 1 {
		t.Errorf("HitTest(15) = %+v, want HitTab 1", hit)
	}
	if hit := m.HitTest(22, 50); hit.Kind != HitClose || hit.TabIndex != 1 {
		t.Errorf("HitTest(22) = %+v, want HitClose 1", hit)
	}

	// Overflow: open 8 tabs, activate rightmost -> '‹' appears on left and active tab is visible.
	for i := 0; i < 6; i++ {
		name := fmt.Sprintf("file_%02d.go", i)
		p := "/repo/" + name
		ti, _, _ := m.OpenPinned(p, name, vf)
		loadTab(&m, ti, p)
	}
	m.EnsureActiveVisible(40)
	ov := m.View(40, theme.Plain())
	if w := textenc.Width(ov); w != 40 {
		t.Fatalf("overflow tab bar width = %d, want 40", w)
	}
	if !strings.HasPrefix(ov, "‹ ") {
		t.Errorf("overflow tab bar with rightmost active should start with '‹ ': %q", ov)
	}
	if !strings.Contains(ov, "file_05.go") {
		t.Errorf("overflow tab bar should keep active tab file_05.go visible: %q", ov)
	}

	// Activate middle tab (index 3) -> both '‹' and '›' appear.
	m.Select(3)
	m.EnsureActiveVisible(40)
	mid := m.View(40, theme.Plain())
	if !strings.HasPrefix(mid, "‹ ") || !strings.HasSuffix(mid, " ›") {
		t.Errorf("middle active overflow should show both ‹ and ›: %q", mid)
	}
	if hit := m.HitTest(0, 40); hit.Kind != HitScrollLeft {
		t.Errorf("HitTest(0) = %+v, want HitScrollLeft", hit)
	}
	if hit := m.HitTest(39, 40); hit.Kind != HitScrollRight {
		t.Errorf("HitTest(39) = %+v, want HitScrollRight", hit)
	}
}
