package overlay

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestToastExpirationAndReplacement(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	toast := NewToast(func() time.Time { return now })

	if toast.Active() {
		t.Fatal("initial toast should not be active")
	}

	var cmd tea.Cmd
	toast, cmd = toast.Show("読み込みエラー", ToastError)
	if cmd == nil {
		t.Fatal("Show should return expiration tick cmd")
	}
	if !toast.Active() || toast.Message != "読み込みエラー" || toast.Kind != ToastError {
		t.Fatalf("unexpected toast state: %+v", toast)
	}
	firstSeq := toast.Seq

	// At +2s, toast is still active even if a premature tick arrives.
	now = now.Add(2 * time.Second)
	toast = toast.Update(ToastExpireMsg{Seq: firstSeq})
	if !toast.Active() {
		t.Fatal("toast should remain active before 3 seconds")
	}

	// Replace with a second toast at +2s.
	toast, _ = toast.Show("再読み込みしました", ToastSuccess)
	if !toast.Active() || toast.Message != "再読み込みしました" || toast.Kind != ToastSuccess {
		t.Fatalf("toast replacement failed: %+v", toast)
	}
	secondSeq := toast.Seq

	// At +3s (original expiry), old seq tick must NOT clear the new toast.
	now = now.Add(1 * time.Second)
	toast = toast.Update(ToastExpireMsg{Seq: firstSeq})
	if !toast.Active() || toast.Message != "再読み込みしました" {
		t.Fatalf("stale expire tick cleared newer toast: %+v", toast)
	}

	// At +5s (3s after second toast), new seq tick clears the toast.
	now = now.Add(2 * time.Second)
	toast = toast.Update(ToastExpireMsg{Seq: secondSeq})
	if toast.Active() || toast.Message != "" {
		t.Fatalf("toast should be cleared after 3s: %+v", toast)
	}
}

func TestInputBarLifecycle(t *testing.T) {
	bar := NewInputBar()
	if bar.Active() {
		t.Fatal("new InputBar should be inactive")
	}

	bar, _ = bar.Open("/", "絞り込み...", "")
	if !bar.Active() {
		t.Fatal("Open should activate InputBar")
	}

	// Typing 'q' adds to input instead of cancelling.
	bar, _, act := bar.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if act != InputChanged || bar.Value() != "q" {
		t.Fatalf("typing 'q': act=%v val=%q, want InputChanged/\"q\"", act, bar.Value())
	}

	// Enter submits while keeping value.
	bar, _, act = bar.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if act != InputSubmitted || bar.Value() != "q" {
		t.Fatalf("enter: act=%v val=%q", act, bar.Value())
	}

	// Esc cancels and closes.
	bar, _, act = bar.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if act != InputCancelled || bar.Active() || bar.Value() != "" {
		t.Fatalf("esc: act=%v active=%v val=%q", act, bar.Active(), bar.Value())
	}
}
