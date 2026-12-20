package termcap

import (
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestCapsResponsesAndTimeout(t *testing.T) {
	t.Run("unresponded capabilities become unsupported on timeout", func(t *testing.T) {
		c := New()
		c, handled := c.Update(TimeoutMsg{})
		if !handled {
			t.Fatal("TimeoutMsg should be handled")
		}
		if !c.Finalized {
			t.Errorf("Finalized = false, want true")
		}
		if c.TrueColor() {
			t.Errorf("TrueColor = true, want false when unresponded")
		}
		if c.ColorProfile != colorprofile.ANSI256 {
			t.Errorf("ColorProfile = %v, want ANSI256 fallback", c.ColorProfile)
		}
		if c.KeyboardDisambiguation {
			t.Errorf("KeyboardDisambiguation = true, want false")
		}
		if c.AllMotionMouse {
			t.Errorf("AllMotionMouse = true, want false")
		}
		if c.SGRMouse {
			t.Errorf("SGRMouse = true, want false")
		}
		if !c.HasDarkBackground {
			t.Errorf("HasDarkBackground = false, want true default")
		}
	})

	t.Run("query responses populate capabilities", func(t *testing.T) {
		c := New()
		var ok bool

		c, ok = c.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		if !ok || !c.TrueColor() {
			t.Errorf("TrueColor = %v (handled=%v), want true", c.TrueColor(), ok)
		}

		c, ok = c.Update(tea.KeyboardEnhancementsMsg{Flags: ansi.KittyDisambiguateEscapeCodes | ansi.KittyReportEventTypes})
		if !ok || !c.KeyboardDisambiguation || !c.KeyboardEventTypes {
			t.Errorf("Keyboard enhancements not captured: %+v", c)
		}

		c, ok = c.Update(tea.TerminalVersionMsg{Name: "ghostty 1.1.0"})
		if !ok || c.TerminalVersion != "ghostty 1.1.0" {
			t.Errorf("TerminalVersion = %q, want ghostty 1.1.0", c.TerminalVersion)
		}

		c, ok = c.Update(tea.BackgroundColorMsg{Color: color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}})
		if !ok || !c.HasBackgroundColor || c.HasDarkBackground {
			t.Errorf("BackgroundColorMsg light not detected: %+v", c)
		}

		c, ok = c.Update(tea.ModeReportMsg{Mode: ansi.ModeMouseAnyEvent, Value: ansi.ModeSet})
		if !ok || !c.AllMotionMouse {
			t.Errorf("ModeMouseAnyEvent not detected: %+v", c)
		}

		c, ok = c.Update(tea.ModeReportMsg{Mode: ansi.ModeMouseExtSgr, Value: ansi.ModeNotRecognized})
		if !ok || c.SGRMouse {
			t.Errorf("ModeMouseExtSgr should be false when not recognized: %+v", c)
		}

		c, _ = c.Update(TimeoutMsg{})
		if !c.Finalized || !c.TrueColor() {
			t.Errorf("Timeout should preserve already confirmed truecolor: %+v", c)
		}
	})

	t.Run("unrelated message is not handled", func(t *testing.T) {
		c := New()
		_, handled := c.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		if handled {
			t.Errorf("WindowSizeMsg should not be handled by termcap")
		}
	})

	t.Run("OSC 8 and OSC 52 allowlist by XTVERSION", func(t *testing.T) {
		cases := []struct {
			version string
			want    bool
		}{
			{"", false},
			{"ghostty 1.1.0", true},
			{"Tabghostty 0.2.0", true},
			{"Rex 0.4.1", true},
			{"kitty(0.37.0)", true},
			{"WezTerm 20240203", true},
			{"xterm(388)", false},
			{"Apple_Terminal", false},
		}
		for _, tc := range cases {
			c := New()
			if tc.version != "" {
				c, _ = c.Update(tea.TerminalVersionMsg{Name: tc.version})
			}
			if c.SupportsOSC8() != tc.want || c.SupportsOSC52() != tc.want {
				t.Errorf("version %q: OSC8=%v OSC52=%v, want %v", tc.version, c.SupportsOSC8(), c.SupportsOSC52(), tc.want)
			}
		}
	})
}
