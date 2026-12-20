package termcap

import (
	"image/color"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// QueryTimeout is the maximum duration to wait for terminal capability query responses.
const QueryTimeout = 500 * time.Millisecond

// InitialThemeWait is the maximum duration to hold the first render while waiting
// for a background color response in `ui.theme = auto` mode (Design D8).
const InitialThemeWait = 100 * time.Millisecond

// TimeoutMsg is delivered once QueryTimeout has elapsed after startup.
type TimeoutMsg struct{}

// ThemeWaitTimeoutMsg is delivered once InitialThemeWait (100ms) has elapsed.
type ThemeWaitTimeoutMsg struct{}

// RelativeLuminance computes the WCAG sRGB relative luminance in [0, 1] for c.
func RelativeLuminance(c color.Color) float64 {
	if c == nil {
		return 0
	}
	r16, g16, b16, _ := c.RGBA()
	lin := func(u uint32) float64 {
		v := float64(u) / 65535.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r16) + 0.7152*lin(g16) + 0.0722*lin(b16)
}

// IsLightColor reports whether c has relative luminance > 0.5 (Design D8).
func IsLightColor(c color.Color) bool {
	return RelativeLuminance(c) > 0.5
}

// Caps holds terminal capabilities detected strictly via terminal query responses
// (never by inspecting the TERM environment variable).
type Caps struct {
	Finalized bool

	ColorProfile    colorprofile.Profile
	HasColorProfile bool

	KeyboardDisambiguation  bool
	KeyboardEventTypes      bool
	HasKeyboardEnhancements bool

	TerminalVersion    string
	HasTerminalVersion bool

	HasDarkBackground  bool
	HasBackgroundColor bool

	SGRMouse       bool
	AllMotionMouse bool
	FocusEvents    bool
	SyncOutput     bool
}

// New returns an initial Caps value with safe defaults before queries settle.
func New() Caps {
	return Caps{
		ColorProfile:      colorprofile.Unknown,
		HasDarkBackground: true,
	}
}

// TrueColor reports whether the terminal has confirmed 24-bit color support.
func (c Caps) TrueColor() bool {
	return c.HasColorProfile && c.ColorProfile == colorprofile.TrueColor
}

// oscAllowedTerminals is the allowlist of terminal version prefixes/identifiers
// known to support OSC 8 hyperlinks and OSC 52 clipboard writes (Design D8).
var oscAllowedTerminals = []string{
	"ghostty",
	"tabghostty",
	"rex",
	"kitty",
	"wezterm",
	"iterm2",
	"alacritty",
}

func (c Caps) matchesOSCAllowlist() bool {
	if !c.HasTerminalVersion || c.TerminalVersion == "" {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(c.TerminalVersion))
	for _, allowed := range oscAllowedTerminals {
		if strings.HasPrefix(v, allowed) || strings.Contains(v, allowed) {
			return true
		}
	}
	return false
}

// SupportsOSC8 reports whether the terminal is known to support OSC 8 hyperlinks.
func (c Caps) SupportsOSC8() bool {
	return c.matchesOSCAllowlist()
}

// SupportsOSC52 reports whether the terminal is known to support OSC 52 clipboard writes.
func (c Caps) SupportsOSC52() bool {
	return c.matchesOSCAllowlist()
}

// QueryCmd returns a Bubble Tea command that queries terminal capabilities
// and schedules the 500ms cutoff timer.
func QueryCmd() tea.Cmd {
	return tea.Batch(
		tea.RequestCapability("RGB"),
		tea.RequestCapability("Tc"),
		tea.RequestTerminalVersion,
		tea.RequestBackgroundColor,
		tea.Raw(ansi.RequestModeMouseExtSgr),
		tea.Raw(ansi.RequestModeMouseAnyEvent),
		tea.Raw(ansi.RequestModeFocusEvent),
		tea.Raw(ansi.RequestModeSynchronizedOutput),
		tea.Tick(QueryTimeout, func(time.Time) tea.Msg {
			return TimeoutMsg{}
		}),
	)
}

// Update processes terminal capability responses and the cutoff timeout.
// It returns the updated Caps and true if the message was handled by termcap.
func (c Caps) Update(msg tea.Msg) (Caps, bool) {
	switch msg := msg.(type) {
	case tea.ColorProfileMsg:
		c.ColorProfile = msg.Profile
		c.HasColorProfile = true
		return c, true

	case tea.KeyboardEnhancementsMsg:
		c.HasKeyboardEnhancements = true
		c.KeyboardDisambiguation = msg.SupportsKeyDisambiguation()
		c.KeyboardEventTypes = msg.SupportsEventTypes()
		return c, true

	case tea.TerminalVersionMsg:
		c.TerminalVersion = msg.Name
		c.HasTerminalVersion = true
		return c, true

	case tea.BackgroundColorMsg:
		// Ignore background color responses arriving after the 500ms cutoff (Design D8).
		if c.Finalized {
			return c, true
		}
		c.HasDarkBackground = !IsLightColor(msg.Color)
		c.HasBackgroundColor = true
		return c, true

	case tea.ModeReportMsg:
		supported := !msg.Value.IsNotRecognized()
		switch msg.Mode {
		case ansi.ModeMouseExtSgr:
			c.SGRMouse = supported
		case ansi.ModeMouseAnyEvent:
			c.AllMotionMouse = supported
		case ansi.ModeFocusEvent:
			c.FocusEvents = supported
		case ansi.ModeSynchronizedOutput:
			c.SyncOutput = supported
		}
		return c, true

	case TimeoutMsg:
		c.Finalized = true
		if !c.HasColorProfile {
			c.ColorProfile = colorprofile.ANSI256
		}
		return c, true
	}

	return c, false
}
