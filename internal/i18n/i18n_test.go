package i18n

import "testing"

func TestAllKeysExistInJapaneseCatalog(t *testing.T) {
	cat := New("ja")
	for _, k := range AllKeys() {
		got := cat.T(k)
		if got == "" {
			t.Errorf("key %q has empty translation in ja catalog", k)
		}
		if got == string(k) {
			t.Errorf("key %q is missing from ja catalog", k)
		}
	}
}

func TestUndefinedKeyReturnsKeyName(t *testing.T) {
	cat := New("ja")
	const missing Key = "nonexistent.key"
	if got := cat.T(missing); got != string(missing) {
		t.Errorf("T(%q) = %q, want %q", missing, got, string(missing))
	}
}

func TestDefaultJapaneseStrings(t *testing.T) {
	if got := T(KeyExplorerTitle); got != "エクスプローラー" {
		t.Errorf("KeyExplorerTitle = %q, want エクスプローラー", got)
	}
	if got := T(KeyExplorerEmpty); got != "フォルダーは空です" {
		t.Errorf("KeyExplorerEmpty = %q, want フォルダーは空です", got)
	}
}
