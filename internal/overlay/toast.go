package overlay

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// ToastDuration is the display lifetime of a toast notification (SPEC §9).
const ToastDuration = 3 * time.Second

// ToastKind classifies the severity/color of a toast notification.
type ToastKind int

const (
	ToastInfo ToastKind = iota
	ToastSuccess
	ToastWarning
	ToastError
)

// ToastExpireMsg is emitted after ToastDuration to clear a matching toast.
type ToastExpireMsg struct {
	Seq uint64
}

// Toast holds the current transient notification shown in the status bar center.
type Toast struct {
	Message   string
	Kind      ToastKind
	Seq       uint64
	ExpiresAt time.Time
	Now       func() time.Time
}

// NewToast constructs a Toast controller with an optional clock function.
func NewToast(now func() time.Time) Toast {
	if now == nil {
		now = time.Now
	}
	return Toast{Now: now}
}

func (t Toast) clock() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Show displays a new toast, replacing any active toast, and returns a tea.Cmd
// that emits ToastExpireMsg after ToastDuration.
func (t Toast) Show(msg string, kind ToastKind) (Toast, tea.Cmd) {
	t.Seq++
	t.Message = msg
	t.Kind = kind
	t.ExpiresAt = t.clock().Add(ToastDuration)
	seq := t.Seq
	cmd := tea.Tick(ToastDuration, func(time.Time) tea.Msg {
		return ToastExpireMsg{Seq: seq}
	})
	return t, cmd
}

// Update handles ToastExpireMsg, clearing the toast only if its sequence matches
// and the expiration time has been reached.
func (t Toast) Update(msg tea.Msg) Toast {
	if exp, ok := msg.(ToastExpireMsg); ok {
		if exp.Seq == t.Seq && !t.clock().Before(t.ExpiresAt) {
			t.Message = ""
		}
	}
	return t
}

// Active reports whether the toast should currently be displayed.
func (t Toast) Active() bool {
	if t.Message == "" {
		return false
	}
	return t.clock().Before(t.ExpiresAt)
}
