package textenc

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/unicode"
)

// Display names for detected text encodings (SPEC §15.4).
const (
	EncodingUTF8     = "UTF-8"
	EncodingUTF8BOM  = "UTF-8 with BOM"
	EncodingUTF16LE  = "UTF-16 LE"
	EncodingUTF16BE  = "UTF-16 BE"
	EncodingShiftJIS = "Shift JIS"
	EncodingEUCJP    = "EUC-JP"
	EncodingLatin1   = "Latin-1 ?"
)

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	utf16LEBOM = []byte{0xFF, 0xFE}
	utf16BEBOM = []byte{0xFE, 0xFF}
)

// HasUTF16BOM reports whether data starts with a UTF-16LE or UTF-16BE byte order mark.
// Used before NUL-byte binary detection so UTF-16 text files are not rejected as binary.
func HasUTF16BOM(data []byte) bool {
	return bytes.HasPrefix(data, utf16LEBOM) || bytes.HasPrefix(data, utf16BEBOM)
}

// Decode detects the character encoding of data and decodes it to UTF-8 text.
// Detection order (SPEC §15.4, Design D5):
//  1. BOM (UTF-8 / UTF-16LE / UTF-16BE)
//  2. Valid UTF-8
//  3. Shift_JIS vs EUC-JP (fewer U+FFFD replacement chars; tie favors Shift_JIS),
//     falling back to Latin-1 if both have excessive decode errors
//  4. Latin-1 (ISO-8859-1), marked uncertain with "?"
//
// When truncated is true (e.g., 1MB prefix of a large file), trailing bytes that
// belong to a split multi-byte character are trimmed before detection and decoding.
func Decode(data []byte, truncated bool) (text string, encoding string) {
	if len(data) == 0 {
		return "", EncodingUTF8
	}

	// 1. BOM checks
	if bytes.HasPrefix(data, utf8BOM) {
		body := data[len(utf8BOM):]
		if truncated {
			body = trimTrailingIncompleteUTF8(body)
		}
		return string(body), EncodingUTF8BOM
	}
	if bytes.HasPrefix(data, utf16LEBOM) {
		body := data[len(utf16LEBOM):]
		if truncated {
			body = trimTrailingIncompleteUTF16(body, true)
		}
		dec := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewDecoder()
		out, err := dec.Bytes(body)
		if err != nil {
			return string(body), EncodingUTF16LE
		}
		return string(out), EncodingUTF16LE
	}
	if bytes.HasPrefix(data, utf16BEBOM) {
		body := data[len(utf16BEBOM):]
		if truncated {
			body = trimTrailingIncompleteUTF16(body, false)
		}
		dec := unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder()
		out, err := dec.Bytes(body)
		if err != nil {
			return string(body), EncodingUTF16BE
		}
		return string(out), EncodingUTF16BE
	}

	// 2. Valid UTF-8
	utf8Cand := data
	if truncated {
		utf8Cand = trimTrailingIncompleteUTF8(data)
	}
	if utf8.Valid(utf8Cand) {
		return string(utf8Cand), EncodingUTF8
	}

	// 3. Shift_JIS vs EUC-JP
	sjisData := data
	eucData := data
	if truncated {
		sjisData = trimTrailingIncompleteShiftJIS(data)
		eucData = trimTrailingIncompleteEUCJP(data)
	}

	sjisOut, sjisErr := japanese.ShiftJIS.NewDecoder().Bytes(sjisData)
	eucOut, eucErr := japanese.EUCJP.NewDecoder().Bytes(eucData)

	sjisStr := string(sjisOut)
	eucStr := string(eucOut)
	sjisBad := countReplacements(sjisStr)
	eucBad := countReplacements(eucStr)
	if sjisErr != nil {
		sjisBad += len(sjisData)
	}
	if eucErr != nil {
		eucBad += len(eucData)
	}

	nonASCII := countNonASCII(data)
	bestBad := min(sjisBad, eucBad)

	// Accept Shift_JIS or EUC-JP when error ratio among non-ASCII bytes is <= 10%.
	// Ties favor Shift_JIS per SPEC §15.4.
	if nonASCII > 0 && bestBad*10 <= nonASCII {
		if sjisBad <= eucBad {
			return sjisStr, EncodingShiftJIS
		}
		return eucStr, EncodingEUCJP
	}

	// 4. Fallback: Latin-1 (ISO-8859-1) marked uncertain with "?".
	latinOut, err := charmap.ISO8859_1.NewDecoder().Bytes(data)
	if err != nil {
		return string(data), EncodingLatin1
	}
	return string(latinOut), EncodingLatin1
}

func countReplacements(s string) int {
	return strings.Count(s, string(utf8.RuneError))
}

func countNonASCII(data []byte) int {
	n := 0
	for _, b := range data {
		if b >= 0x80 {
			n++
		}
	}
	return n
}

// trimTrailingIncompleteUTF8 strips up to 3 trailing bytes if they form an
// incomplete UTF-8 multi-byte sequence cut off at a truncation boundary.
func trimTrailingIncompleteUTF8(data []byte) []byte {
	n := len(data)
	if n == 0 {
		return data
	}
	// Walk back over up to 3 continuation bytes (10xxxxxx) to find a lead byte.
	start := max(n-3, 0)
	for i := n - 1; i >= start; i-- {
		b := data[i]
		if b < 0x80 {
			// ASCII byte terminates any sequence.
			return data
		}
		if b&0xC0 == 0xC0 {
			// Lead byte found at i; check how many bytes it expects.
			expected := utf8LeadLen(b)
			if expected > 0 && n-i < expected {
				return data[:i]
			}
			return data
		}
	}
	return data
}

func utf8LeadLen(b byte) int {
	switch {
	case b&0xE0 == 0xC0:
		return 2
	case b&0xF0 == 0xE0:
		return 3
	case b&0xF8 == 0xF0:
		return 4
	default:
		return 0
	}
}

// trimTrailingIncompleteUTF16 removes a trailing odd byte or unpaired high surrogate.
func trimTrailingIncompleteUTF16(data []byte, littleEndian bool) []byte {
	if len(data)%2 == 1 {
		data = data[:len(data)-1]
	}
	if len(data) >= 2 {
		var last uint16
		if littleEndian {
			last = uint16(data[len(data)-2]) | uint16(data[len(data)-1])<<8
		} else {
			last = uint16(data[len(data)-2])<<8 | uint16(data[len(data)-1])
		}
		if last >= 0xD800 && last <= 0xDBFF {
			data = data[:len(data)-2]
		}
	}
	return data
}

// trimTrailingIncompleteShiftJIS scans from the last ASCII byte (or start) to see
// if the final byte is an unpaired Shift_JIS 2-byte lead byte.
func trimTrailingIncompleteShiftJIS(data []byte) []byte {
	n := len(data)
	if n == 0 {
		return data
	}
	start := n - 1
	for start > 0 && data[start-1] >= 0x80 && n-start < 64 {
		start--
	}
	i := start
	for i < n {
		b := data[i]
		if (b >= 0x81 && b <= 0x9F) || (b >= 0xE0 && b <= 0xFC) {
			if i+1 == n {
				return data[:i]
			}
			i += 2
		} else {
			i++
		}
	}
	return data
}

// trimTrailingIncompleteEUCJP scans from the last ASCII byte (or start) to see
// if the final 1-2 bytes form an incomplete 2-byte or 3-byte EUC-JP sequence.
func trimTrailingIncompleteEUCJP(data []byte) []byte {
	n := len(data)
	if n == 0 {
		return data
	}
	start := n - 1
	for start > 0 && data[start-1] >= 0x80 && n-start < 64 {
		start--
	}
	i := start
	for i < n {
		b := data[i]
		switch {
		case b == 0x8F: // 3-byte JIS X 0212
			if i+3 > n {
				return data[:i]
			}
			i += 3
		case b == 0x8E || (b >= 0xA1 && b <= 0xFE): // 2-byte EUC-JP
			if i+2 > n {
				return data[:i]
			}
			i += 2
		default:
			i++
		}
	}
	return data
}
