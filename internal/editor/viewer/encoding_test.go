package viewer

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"

	"github.com/sudabon/codeview/internal/textenc"
)

func TestLoadFileUTF16BOMNotBinaryAndExecRemainsBinary(t *testing.T) {
	tmp := t.TempDir()

	// UTF-16LE with BOM contains NUL bytes for ASCII characters inside first 8KB.
	utf16LEPath := filepath.Join(tmp, "notes_utf16le.txt")
	utf16LEData, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().Bytes([]byte("Hello\r\nこんにちは\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(utf16LEPath, utf16LEData, 0o644); err != nil {
		t.Fatal(err)
	}

	msg := LoadFile(utf16LEPath, "notes_utf16le.txt", 10, 1)
	if msg.Kind != KindText {
		t.Fatalf("UTF-16LE Kind = %v, want KindText", msg.Kind)
	}
	if msg.Encoding != textenc.EncodingUTF16LE {
		t.Errorf("Encoding = %q, want %q", msg.Encoding, textenc.EncodingUTF16LE)
	}
	if msg.LineEnding != "CRLF" {
		t.Errorf("LineEnding = %q, want CRLF", msg.LineEnding)
	}
	if len(msg.Lines) != 2 || msg.Lines[0] != "Hello" || msg.Lines[1] != "こんにちは" {
		t.Errorf("Lines = %#v, want [Hello こんにちは]", msg.Lines)
	}

	// Shift_JIS text file.
	sjisPath := filepath.Join(tmp, "sjis.txt")
	sjisData, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte("こんにちは\n日本語テスト\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sjisPath, sjisData, 0o644); err != nil {
		t.Fatal(err)
	}
	smsg := LoadFile(sjisPath, "sjis.txt", 10, 2)
	if smsg.Kind != KindText || smsg.Encoding != textenc.EncodingShiftJIS {
		t.Fatalf("Shift_JIS load = (Kind=%v, Enc=%q), want (KindText, Shift JIS)", smsg.Kind, smsg.Encoding)
	}
	if len(smsg.Lines) != 2 || smsg.Lines[0] != "こんにちは" || smsg.Lines[1] != "日本語テスト" {
		t.Errorf("Shift_JIS Lines = %#v", smsg.Lines)
	}

	// ELF executable binary with NUL bytes -> MUST still be classified as KindBinary.
	binPath := filepath.Join(tmp, "app.elf")
	if err := os.WriteFile(binPath, []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00, 0x00, 0x00}, 0o755); err != nil {
		t.Fatal(err)
	}
	bmsg := LoadFile(binPath, "app.elf", 10, 3)
	if bmsg.Kind != KindBinary {
		t.Fatalf("ELF binary Kind = %v, want KindBinary", bmsg.Kind)
	}
}
