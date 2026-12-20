package textenc

import (
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"
)

func TestDecodeEncodings(t *testing.T) {
	jp := "こんにちは世界\n日本語テスト"

	sjisBytes, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(jp))
	if err != nil {
		t.Fatal(err)
	}
	eucBytes, err := japanese.EUCJP.NewEncoder().Bytes([]byte(jp))
	if err != nil {
		t.Fatal(err)
	}
	utf16LEBytes, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(jp))
	if err != nil {
		t.Fatal(err)
	}
	utf16BEBytes, err := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewEncoder().Bytes([]byte(jp))
	if err != nil {
		t.Fatal(err)
	}

	// Ambiguous 2-byte sequence valid in both Shift_JIS and EUC-JP (0xE0 0xA1) -> tie favors Shift_JIS.
	tieBytes := []byte{0xE0, 0xA1}

	// Latin-1 text with accented characters isolated by ASCII -> invalid in UTF-8, Shift_JIS, and EUC-JP.
	latin1Bytes := []byte("caf\xe9 na\xefve r\xe9sum\xe9 \xfcber\n")

	tests := []struct {
		name     string
		input    []byte
		wantEnc  string
		wantText string
	}{
		{
			name:     "empty is UTF-8",
			input:    nil,
			wantEnc:  EncodingUTF8,
			wantText: "",
		},
		{
			name:     "plain UTF-8",
			input:    []byte(jp),
			wantEnc:  EncodingUTF8,
			wantText: jp,
		},
		{
			name:     "UTF-8 with BOM",
			input:    append([]byte{0xEF, 0xBB, 0xBF}, []byte(jp)...),
			wantEnc:  EncodingUTF8BOM,
			wantText: jp,
		},
		{
			name:     "UTF-16 LE with BOM",
			input:    utf16LEBytes,
			wantEnc:  EncodingUTF16LE,
			wantText: jp,
		},
		{
			name:     "UTF-16 BE with BOM",
			input:    utf16BEBytes,
			wantEnc:  EncodingUTF16BE,
			wantText: jp,
		},
		{
			name:     "Shift_JIS",
			input:    sjisBytes,
			wantEnc:  EncodingShiftJIS,
			wantText: jp,
		},
		{
			name:     "EUC-JP",
			input:    eucBytes,
			wantEnc:  EncodingEUCJP,
			wantText: jp,
		},
		{
			name:    "Shift_JIS vs EUC-JP tie favors Shift_JIS",
			input:   tieBytes,
			wantEnc: EncodingShiftJIS,
		},
		{
			name:     "Latin-1 fallback with question mark",
			input:    latin1Bytes,
			wantEnc:  EncodingLatin1,
			wantText: "café naïve résumé über\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotText, gotEnc := Decode(tt.input, false)
			if gotEnc != tt.wantEnc {
				t.Errorf("encoding = %q, want %q", gotEnc, tt.wantEnc)
			}
			if tt.wantText != "" && gotText != tt.wantText {
				t.Errorf("text = %q, want %q", gotText, tt.wantText)
			}
		})
	}
}

func TestDecodeTruncatedTrailingMultibyte(t *testing.T) {
	t.Run("truncated UTF-8 mid-character stays UTF-8", func(t *testing.T) {
		full := []byte("こんにちは")
		// Cut off the last byte of the final 3-byte character.
		cut := full[:len(full)-1]
		gotText, gotEnc := Decode(cut, true)
		if gotEnc != EncodingUTF8 {
			t.Fatalf("encoding = %q, want %q", gotEnc, EncodingUTF8)
		}
		if gotText != "こんにち" {
			t.Errorf("text = %q, want %q", gotText, "こんにち")
		}
	})

	t.Run("truncated Shift_JIS trailing lead byte", func(t *testing.T) {
		full, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte("こんにちは"))
		if err != nil {
			t.Fatal(err)
		}
		cut := full[:len(full)-1]
		gotText, gotEnc := Decode(cut, true)
		if gotEnc != EncodingShiftJIS {
			t.Fatalf("encoding = %q, want %q", gotEnc, EncodingShiftJIS)
		}
		if gotText != "こんにち" {
			t.Errorf("text = %q, want %q", gotText, "こんにち")
		}
	})

	t.Run("truncated EUC-JP trailing lead byte", func(t *testing.T) {
		full, err := japanese.EUCJP.NewEncoder().Bytes([]byte("日本語テスト"))
		if err != nil {
			t.Fatal(err)
		}
		cut := full[:len(full)-1]
		gotText, gotEnc := Decode(cut, true)
		if gotEnc != EncodingEUCJP {
			t.Fatalf("encoding = %q, want %q", gotEnc, EncodingEUCJP)
		}
		if gotText != "日本語テス" {
			t.Errorf("text = %q, want %q", gotText, "日本語テス")
		}
	})

	t.Run("truncated UTF-16LE odd trailing byte", func(t *testing.T) {
		full, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte("ABC"))
		if err != nil {
			t.Fatal(err)
		}
		cut := full[:len(full)-1]
		gotText, gotEnc := Decode(cut, true)
		if gotEnc != EncodingUTF16LE {
			t.Fatalf("encoding = %q, want %q", gotEnc, EncodingUTF16LE)
		}
		if gotText != "AB" {
			t.Errorf("text = %q, want %q", gotText, "AB")
		}
	})
}

func TestHasUTF16BOM(t *testing.T) {
	if !HasUTF16BOM([]byte{0xFF, 0xFE, 'A', 0x00}) {
		t.Errorf("expected true for UTF-16LE BOM")
	}
	if !HasUTF16BOM([]byte{0xFE, 0xFF, 0x00, 'A'}) {
		t.Errorf("expected true for UTF-16BE BOM")
	}
	if HasUTF16BOM([]byte{0xEF, 0xBB, 0xBF, 'A'}) {
		t.Errorf("expected false for UTF-8 BOM")
	}
	if HasUTF16BOM([]byte{0x7F, 'E', 'L', 'F', 0x00}) {
		t.Errorf("expected false for ELF binary")
	}
}
