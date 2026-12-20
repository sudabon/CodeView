package textenc

import (
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestWidthAndTruncate(t *testing.T) {
	t.Run("ASCII and Japanese widths", func(t *testing.T) {
		if w := Width("hello"); w != 5 {
			t.Errorf("Width(hello) = %d, want 5", w)
		}
		if w := Width("日本語"); w != 6 {
			t.Errorf("Width(日本語) = %d, want 6", w)
		}
		if w := Width("aあb"); w != 4 {
			t.Errorf("Width(aあb) = %d, want 4", w)
		}
	})

	t.Run("wide character boundary pads with space", func(t *testing.T) {
		got := Truncate("あいう", 3)
		if got != "あ " {
			t.Errorf("Truncate(あいう, 3) = %q, want %q", got, "あ ")
		}
		if w := Width(got); w != 3 {
			t.Errorf("Width(%q) = %d, want 3", got, w)
		}
	})

	t.Run("emoji and combining characters", func(t *testing.T) {
		// e + combining acute accent = width 1
		comb := "e\u0301"
		if w := Width(comb); w != 1 {
			t.Errorf("Width(e+combining) = %d, want 1", w)
		}
		got := Truncate("😀あ", 3)
		if Width(got) != 3 {
			t.Errorf("Width(Truncate(😀あ, 3)) = %d, want 3 (got %q)", Width(got), got)
		}
		if strings.ContainsRune(got, 'あ') {
			t.Errorf("Truncate(😀あ, 3) should not include 'あ', got %q", got)
		}
	})

	t.Run("FitWidth always returns exact width", func(t *testing.T) {
		for _, in := range []string{"", "abc", "日本語ファイル.go", "😀🎉test", "e\u0301x"} {
			for _, w := range []int{1, 2, 3, 5, 10, 20} {
				got := FitWidth(in, w)
				if gw := Width(got); gw != w {
					t.Errorf("Width(FitWidth(%q, %d)) = %d, want %d (got %q)", in, w, gw, w, got)
				}
			}
		}
	})
}

func TestNormalizeNFC(t *testing.T) {
	nfd := norm.NFD.String("データ.txt")
	if nfd == "データ.txt" {
		t.Fatal("expected NFD to differ from NFC for データ.txt")
	}
	got := NormalizeNFC(nfd)
	if got != "データ.txt" {
		t.Errorf("NormalizeNFC(%q) = %q, want %q", nfd, got, "データ.txt")
	}
}

func TestSanitize(t *testing.T) {
	t.Run("ESC sequence neutralized", func(t *testing.T) {
		got := Sanitize("\x1b[2Jhello\x1b[0m")
		if strings.ContainsRune(got, 0x1b) {
			t.Fatalf("Sanitize left raw ESC in %q", got)
		}
		if got != "␛[2Jhello␛[0m" {
			t.Errorf("Sanitize = %q, want %q", got, "␛[2Jhello␛[0m")
		}
	})

	t.Run("C0, DEL, C1 neutralized while tab and newline preserved", func(t *testing.T) {
		in := "a\x00\x07\tb\n\x7f\u0080\u009b[31m"
		got := Sanitize(in)
		want := "a^@^G\tb\n^?\\u0080\\u009B[31m"
		if got != want {
			t.Errorf("Sanitize = %q, want %q", got, want)
		}
	})

	t.Run("SanitizeSingleLine escapes tab and newline too", func(t *testing.T) {
		in := "bad\tname\n\x1b[31m.txt"
		got := SanitizeSingleLine(in)
		want := "bad^Iname^J␛[31m.txt"
		if got != want {
			t.Errorf("SanitizeSingleLine = %q, want %q", got, want)
		}
	})
}

func TestExpandTabs(t *testing.T) {
	if got := ExpandTabs("\tfoo", 4); got != "    foo" {
		t.Errorf("ExpandTabs = %q, want %q", got, "    foo")
	}
	if got := ExpandTabs("a\tb", 4); got != "a   b" {
		t.Errorf("ExpandTabs = %q, want %q", got, "a   b")
	}
	// Japanese char is width 2, so tab aligns to col 4 (2 spaces)
	if got := ExpandTabs("あ\tb", 4); got != "あ  b" {
		t.Errorf("ExpandTabs(wide) = %q, want %q", got, "あ  b")
	}
}

func TestSliceColumns(t *testing.T) {
	if got := SliceColumns("abcdefgh", 4, 4); got != "efgh" {
		t.Errorf("SliceColumns = %q, want efgh", got)
	}
	// "あいう" cols: あ(0-1), い(2-3), う(4-5)
	// offset 1, width 3 -> right half of あ is space, then い(2 cols) = " い"
	if got := SliceColumns("あいう", 1, 3); got != " い" {
		t.Errorf("SliceColumns(wide left straddle) = %q, want %q", got, " い")
	}
	// offset 0, width 3 -> "あ "
	if got := SliceColumns("あいう", 0, 3); got != "あ " {
		t.Errorf("SliceColumns(wide right straddle) = %q, want %q", got, "あ ")
	}
}
