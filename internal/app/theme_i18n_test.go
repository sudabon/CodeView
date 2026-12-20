package app

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/sudabon/codeview/internal/config"
	"github.com/sudabon/codeview/internal/termcap"
)

func TestGoldenLightThemeColored(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.UI.Theme = "light"
	cfg.NoGit = true

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "internal", "app", "model.go"),
		PlainTheme:  false,
	}, 100, 24)

	got := h.m.View().Content
	if got == "" {
		t.Fatalf("explicit light theme should render immediately without waiting")
	}
	// Verify Light Modern RGB sequences: EditorBg #FFFFFF (255;255;255), SidebarBg #F8F8F8 (248;248;248).
	if !strings.Contains(got, "48;2;255;255;255") {
		t.Errorf("expected Light editor background #FFFFFF (48;2;255;255;255) in colored output")
	}
	if !strings.Contains(got, "48;2;248;248;248") {
		t.Errorf("expected Light sidebar background #F8F8F8 (48;2;248;248;248) in colored output")
	}

	goldenPath := filepath.Join("..", "..", "testdata", "golden", "theme_light_color_100x24.txt")
	if *updateGolden {
		if err := os.WriteFile(goldenPath, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("missing golden file %s (run with -update): %v", goldenPath, err)
	}
	want := strings.TrimSuffix(string(wantBytes), "\n")
	if got != want {
		t.Errorf("theme_light_color_100x24 mismatch")
	}
}

func TestAutoThemeTimingAndLuminance(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	lightBG := color.RGBA{R: 0xFA, G: 0xFA, B: 0xFA, A: 0xFF} // #FAFAFA (luminance > 0.5)
	darkBG := color.RGBA{R: 0x1E, G: 0x1E, B: 0x1E, A: 0xFF}  // #1E1E1E (luminance < 0.5)

	newAutoModel := func(themeMode string) Model {
		cfg := config.Default()
		cfg.UI.Icons = "ascii"
		cfg.UI.Theme = themeMode
		cfg.NoGit = true
		m := New(Options{
			Config:     cfg,
			RootDir:    root,
			PlainTheme: false,
		})
		next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
		return next.(Model)
	}

	t.Run("auto holds first draw up to 100ms then switches immediately on light bg before 100ms", func(t *testing.T) {
		m := newAutoModel("auto")
		if m.View().Content != "" {
			t.Fatalf("expected empty first View() while waiting up to 100ms for BackgroundColorMsg")
		}
		next, _ := m.Update(tea.BackgroundColorMsg{Color: lightBG})
		m = next.(Model)
		if !m.Theme.IsLight {
			t.Fatalf("expected Light theme after #FAFAFA BackgroundColorMsg")
		}
		if m.View().Content == "" {
			t.Fatalf("expected non-empty View() once BackgroundColorMsg arrived")
		}
	})

	t.Run("auto renders Dark after 100ms wait and switches to Light if response arrives before 500ms", func(t *testing.T) {
		m := newAutoModel("auto")
		if m.View().Content != "" {
			t.Fatalf("expected empty View() before 100ms timeout")
		}
		// 100ms elapses: starts rendering in Dark.
		next, _ := m.Update(termcap.ThemeWaitTimeoutMsg{})
		m = next.(Model)
		if m.Theme.IsLight {
			t.Fatalf("expected Dark theme when 100ms wait expires without response")
		}
		if m.View().Content == "" {
			t.Fatalf("expected non-empty Dark View() after 100ms wait timeout")
		}
		// Response arrives between 100ms and 500ms -> switches to Light.
		next, _ = m.Update(tea.BackgroundColorMsg{Color: lightBG})
		m = next.(Model)
		if !m.Theme.IsLight {
			t.Fatalf("expected switch to Light when response arrives before 500ms timeout")
		}
	})

	t.Run("auto ignores response arriving after 500ms timeout and stays Dark", func(t *testing.T) {
		m := newAutoModel("auto")
		next, _ := m.Update(termcap.ThemeWaitTimeoutMsg{})
		m = next.(Model)
		next, _ = m.Update(termcap.TimeoutMsg{})
		m = next.(Model)
		// Late response after 500ms cutoff.
		next, _ = m.Update(tea.BackgroundColorMsg{Color: lightBG})
		m = next.(Model)
		if m.Theme.IsLight {
			t.Fatalf("expected theme to stay Dark when BackgroundColorMsg arrives after 500ms")
		}
	})

	t.Run("auto stays Dark on dark background #1E1E1E", func(t *testing.T) {
		m := newAutoModel("auto")
		next, _ := m.Update(tea.BackgroundColorMsg{Color: darkBG})
		m = next.(Model)
		if m.Theme.IsLight {
			t.Fatalf("expected Dark theme for #1E1E1E background")
		}
		if m.View().Content == "" {
			t.Fatalf("expected rendered View() after dark BackgroundColorMsg")
		}
	})

	t.Run("explicit dark/light ignores terminal BackgroundColorMsg", func(t *testing.T) {
		mDark := newAutoModel("dark")
		if mDark.View().Content == "" {
			t.Fatalf("explicit dark must render immediately")
		}
		next, _ := mDark.Update(tea.BackgroundColorMsg{Color: lightBG})
		if next.(Model).Theme.IsLight {
			t.Fatalf("explicit dark must ignore light BackgroundColorMsg")
		}

		mLight := newAutoModel("light")
		if !mLight.Theme.IsLight || mLight.View().Content == "" {
			t.Fatalf("explicit light must render immediately in Light mode")
		}
		next, _ = mLight.Update(tea.BackgroundColorMsg{Color: darkBG})
		if !next.(Model).Theme.IsLight {
			t.Fatalf("explicit light must ignore dark BackgroundColorMsg")
		}
	})
}

func TestGoldenLangEnglish(t *testing.T) {
	root := makeDeterministicFixtureDir(t)
	cfg := config.Default()
	cfg.UI.Icons = "ascii"
	cfg.UI.Lang = "en"
	cfg.NoGit = true

	fixedNow := func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }

	h := newHarness(t, Options{
		Config:      cfg,
		RootDir:     root,
		InitialFile: filepath.Join(root, "internal", "app", "model.go"),
		PlainTheme:  true,
		Now:         fixedNow,
	}, 100, 24)

	expView := h.m.RenderString()
	if !strings.Contains(expView, "EXPLORER") {
		t.Errorf("expected EXPLORER heading in --lang en view:\n%s", expView)
	}
	if !strings.Contains(expView, "?:help") {
		t.Errorf("expected ?:help hint in --lang en statusbar:\n%s", expView)
	}
	assertGolden(t, "lang_en_explorer_100x24", expView, 100, 24)

	// Verify SCM English headings in a real git repo.
	repo := initSampleGitRepo(t)
	scmCfg := config.Default()
	scmCfg.UI.Icons = "ascii"
	scmCfg.UI.Lang = "en"
	hSCM := newGitHarness(t, Options{
		Config:      scmCfg,
		RootDir:     repo,
		InitialView: "scm",
		PlainTheme:  true,
		Now:         fixedNow,
	}, 120, 24)

	scmView := hSCM.m.RenderString()
	for _, want := range []string{"SOURCE CONTROL", "Staged Changes", "v Changes", "?:help"} {
		if !strings.Contains(scmView, want) {
			t.Errorf("expected %q in --lang en SCM view:\n%s", want, scmView)
		}
	}
	assertGolden(t, "lang_en_scm_120x24", scmView, 120, 24)
}
