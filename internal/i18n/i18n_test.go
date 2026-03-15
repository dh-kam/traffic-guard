package i18n

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestNormalizeLanguageVariants(t *testing.T) {
	cases := map[string]string{
		"en-US":   "en",
		"ko_KR":   "ko",
		"zh-Hant": "zh",
		"C":       "en",
		"C.UTF-8": "en",
		"invalid": "invalid",
	}

	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSupportedLanguagesAndFallback(t *testing.T) {
	resetForTests()
	languages := SupportedLanguages()
	if len(languages) == 0 {
		t.Fatal("no supported languages")
	}

	if err := SetLanguage("ko"); err != nil {
		t.Fatalf("SetLanguage failed: %v", err)
	}

	if got := CurrentLanguage(); got != "ko" {
		t.Fatalf("current language = %q, want %q", got, "ko")
	}

	if got := T("cmd.query.header"); got == "cmd.query.header" {
		t.Fatal("translation key should not be returned as-is")
	}
}

func TestExternalLocaleDirectoryLoading(t *testing.T) {
	resetForTests()
	localeDir := t.TempDir()
	content := `{"cmd.storage.header_config":"[Spanish] Storage Configuration"}`
	localePath := filepath.Join(localeDir, "es.json")

	if err := os.WriteFile(localePath, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write locale file: %v", err)
	}
	t.Setenv("TRAFFIC_LOCALES_DIR", localeDir)

	languages := SupportedLanguages()
	if len(languages) == 0 {
		t.Fatal("no supported languages")
	}

	if !contains(languages, "es") {
		t.Fatalf("expected external locale to be loaded, got %v", languages)
	}

	if err := SetLanguage("es"); err != nil {
		t.Fatalf("SetLanguage failed: %v", err)
	}
	if got := T("cmd.storage.header_config"); got != "[Spanish] Storage Configuration" {
		// cmd.storage.header_config is available from embedded locales. External locale should override it.
		t.Fatalf("expected external translation override, got %q", got)
	}
}

func TestExternalLocaleDirectoryMergesPartialOverrides(t *testing.T) {
	resetForTests()
	localeDir := t.TempDir()
	content := `{"cmd.web.web_server_address":"[Japanese] Web server address: %s","cmd.storage.header_config":"[Japanese] Storage Config"}`
	localePath := filepath.Join(localeDir, "ja.json")

	if err := os.WriteFile(localePath, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write locale file: %v", err)
	}
	t.Setenv("TRAFFIC_LOCALES_DIR", localeDir)

	if err := SetLanguage("ja"); err != nil {
		t.Fatalf("SetLanguage failed: %v", err)
	}

	if got := T("cmd.web.web_server_address", "127.0.0.1:8080"); got != "[Japanese] Web server address: 127.0.0.1:8080" {
		t.Fatalf("expected overridden web_server_address translation, got %q", got)
	}

	if got := T("cmd.web.auth_enabled"); got != "🔒 認証: 有効" {
		t.Fatalf("expected embedded Japanese translation to remain, got %q", got)
	}
}

func TestSupportedLanguagesIncludeConfiguredLocales(t *testing.T) {
	resetForTests()
	t.Setenv("TRAFFIC_LOCALES_DIR", "")
	got := SupportedLanguages()
	expected := map[string]struct{}{
		"en": {},
		"ko": {},
		"ja": {},
		"zh": {},
		"es": {},
		"de": {},
		"fr": {},
		"ru": {},
		"hi": {},
	}

	for _, language := range got {
		delete(expected, language)
	}

	if len(expected) != 0 {
		t.Fatalf("supported languages missing: %v", expected)
	}
}

func TestSetLanguageFallsBackToEnglish(t *testing.T) {
	resetForTests()
	if err := SetLanguage("xx"); err == nil {
		t.Fatal("expected unsupported language to fail")
	}
	if got := CurrentLanguage(); got != "en" {
		t.Fatalf("current language = %q, want %q", got, "en")
	}
}

func TestTranslationFallsBackToEnglishAndFormatsArgs(t *testing.T) {
	resetForTests()
	catalogs = map[string]catalog{
		"en": {
			"hello":  "Hello %s",
			"shared": "English",
		},
		"ko": {
			"only_ko": "Korean",
		},
	}
	currentLang = "ko"
	loadOnce = sync.Once{}
	loadOnce.Do(func() {})

	if got := T("hello", "world"); got != "Hello world" {
		t.Fatalf("T(hello) = %q, want %q", got, "Hello world")
	}
	if got := T("missing"); got != "missing" {
		t.Fatalf("T(missing) = %q, want key fallback", got)
	}
}

func TestLoadCatalogFromReaderReplaceAndMerge(t *testing.T) {
	resetForTests()

	files := map[string][]byte{
		"en.json":       []byte(`{"hello":"Hello","goodbye":"Bye"}`),
		"ko.json":       []byte(`{"hello":"안녕"}`),
		"ko-merge.json": []byte(`{"goodbye":"잘가"}`),
	}

	readFn := func(path string) ([]byte, error) {
		raw, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return raw, nil
	}

	if err := loadCatalogFromReader(readFn, "en.json", false); err != nil {
		t.Fatalf("loadCatalogFromReader(en) failed: %v", err)
	}
	if err := loadCatalogFromReader(readFn, "ko.json", false); err != nil {
		t.Fatalf("loadCatalogFromReader(ko) failed: %v", err)
	}
	if err := loadCatalogFromReader(readFn, "ko-merge.json", true); err != nil {
		t.Fatalf("loadCatalogFromReader(ko merge) failed: %v", err)
	}

	if got := catalogs["ko-merge"]["goodbye"]; got != "잘가" {
		t.Fatalf("merged catalog missing key: %#v", catalogs["ko-merge"])
	}
	if got := catalogs["en"]["hello"]; got != "Hello" {
		t.Fatalf("unexpected english catalog: %#v", catalogs["en"])
	}
}

func TestLoadCatalogFromReaderReturnsInvalidJSONError(t *testing.T) {
	resetForTests()

	err := loadCatalogFromReader(func(path string) ([]byte, error) {
		return []byte("{"), nil
	}, "broken.json", false)
	if err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestLoadErrorFallsBackToEnglishOnly(t *testing.T) {
	resetForTests()
	t.Setenv("TRAFFIC_LOCALES_DIR", filepath.Join(t.TempDir(), "missing-locales"))

	languages := SupportedLanguages()
	if len(languages) != 1 || languages[0] != "en" {
		t.Fatalf("SupportedLanguages() = %v, want [en]", languages)
	}
	if err := SetLanguage("ko"); err == nil {
		t.Fatal("SetLanguage should fail when locale loading failed")
	}
	if got := T("cmd.query.header"); got != "cmd.query.header" {
		t.Fatalf("T should fall back to key when load failed, got %q", got)
	}
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
