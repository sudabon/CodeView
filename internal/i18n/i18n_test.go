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

func TestJapaneseAndEnglishCatalogKeyParity(t *testing.T) {
	if len(jaCatalog) != len(enCatalog) {
		t.Errorf("catalog size mismatch: ja=%d en=%d", len(jaCatalog), len(enCatalog))
	}
	for k, jaVal := range jaCatalog {
		enVal, ok := enCatalog[k]
		if !ok {
			t.Errorf("key %q exists in jaCatalog but is missing from enCatalog", k)
		}
		if jaVal == "" {
			t.Errorf("key %q is empty in jaCatalog", k)
		}
		if enVal == "" {
			t.Errorf("key %q is empty in enCatalog", k)
		}
	}
	for k := range enCatalog {
		if _, ok := jaCatalog[k]; !ok {
			t.Errorf("key %q exists in enCatalog but is missing from jaCatalog", k)
		}
	}

	en := New("en")
	if en.Lang() != "en" {
		t.Errorf("en.Lang() = %q, want en", en.Lang())
	}
	for _, k := range AllKeys() {
		if got := en.T(k); got == "" || got == string(k) {
			t.Errorf("en.T(%q) = %q, want English translation", k, got)
		}
	}

	// Verify VS Code English headings required by i18n spec.
	wantHeadings := map[Key]string{
		KeyExplorerTitle:    "EXPLORER",
		KeySCMTitle:         "SOURCE CONTROL",
		KeySCMMergeChanges:  "Merge Changes",
		KeySCMStagedChanges: "Staged Changes",
		KeySCMChanges:       "Changes",
	}
	for k, want := range wantHeadings {
		if got := en.T(k); got != want {
			t.Errorf("en.T(%q) = %q, want %q", k, got, want)
		}
	}
}
