package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// MessageKey represents a translation key.
type MessageKey string

// catalog stores language -> key -> translated text.
type catalog map[string]string

var (
	currentMu   sync.RWMutex
	currentLang = "en"
	catalogs    = make(map[string]catalog)
	supported   []string
	loadOnce    sync.Once
	loadError   error
)

//go:embed locales/*.json
var localeFS embed.FS

// Init loads embedded locale resources once.
func init() {
	load()
}

// SetLanguage switches the active language.
func SetLanguage(code string) error {
	load()
	if loadError != nil {
		return loadError
	}

	normalized := Normalize(code)
	if normalized == "" {
		normalized = "en"
	}

	if _, ok := catalogs[normalized]; !ok {
		return fmt.Errorf("unsupported language %q", code)
	}

	currentMu.Lock()
	currentLang = normalized
	currentMu.Unlock()
	return nil
}

// CurrentLanguage returns the active language.
func CurrentLanguage() string {
	currentMu.RLock()
	defer currentMu.RUnlock()
	return currentLang
}

// T returns translated text for the given key.
//
// If a key does not exist in active locale, fallback to English.
// If still missing, the key itself is returned.
func T(key MessageKey, args ...any) string {
	load()
	if loadError != nil {
		return string(key)
	}

	current := CurrentLanguage()
	if value, ok := catalogs[current][string(key)]; ok {
		if len(args) > 0 {
			return fmt.Sprintf(value, args...)
		}
		return value
	}

	if value, ok := catalogs["en"][string(key)]; ok {
		if len(args) > 0 {
			return fmt.Sprintf(value, args...)
		}
		return value
	}

	if len(args) > 0 {
		return fmt.Sprintf(string(key), args...)
	}
	return string(key)
}

// SupportedLanguages returns registered locale codes, sorted.
func SupportedLanguages() []string {
	load()
	if loadError != nil {
		return []string{"en"}
	}

	languages := make([]string, len(supported))
	copy(languages, supported)
	return languages
}

func isJSONFile(name string) bool {
	return filepath.Ext(name) == ".json"
}

func loadCatalogFromReader(readFn func(path string) ([]byte, error), fileName string, merge bool) error {
	raw, err := readFn(fileName)
	if err != nil {
		return err
	}

	messages := make(catalog)
	if err := json.Unmarshal(raw, &messages); err != nil {
		return err
	}

	language := strings.TrimSuffix(filepath.Base(fileName), ".json")
	if !merge {
		catalogs[language] = messages
		return nil
	}

	target, ok := catalogs[language]
	if !ok {
		target = make(catalog)
		catalogs[language] = target
	}

	for key, value := range messages {
		target[key] = value
	}

	return nil
}

func loadEmbeddedCatalogs() error {
	return fs.WalkDir(localeFS, "locales", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry == nil || entry.IsDir() || !isJSONFile(entry.Name()) {
			return nil
		}

		return loadCatalogFromReader(localeFS.ReadFile, path, false)
	})
}

func loadExternalCatalogs(dir string) error {
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry == nil || entry.IsDir() || !isJSONFile(entry.Name()) {
			return nil
		}

		return loadCatalogFromReader(os.ReadFile, path, true)
	})
}

func rebuildSupportedLanguageList() {
	languages := make([]string, 0, len(catalogs))
	for language := range catalogs {
		languages = append(languages, language)
	}

	// Deterministic iteration for CLI help and diagnostics.
	sort.Strings(languages)
	supported = languages
}

// Normalize normalizes locale inputs to supported language keys.
// - Accepts BCP 47 styles such as en-US, ko-KR.
// - Maps zh-hans / zh-hant to zh.
func Normalize(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return "en"
	}

	if idx := strings.Index(code, "."); idx > 0 {
		code = code[:idx]
	}

	if code == "c" || code == "posix" {
		return "en"
	}

	code = strings.ReplaceAll(code, "_", "-")
	switch code {
	case "zh-hans", "zh-hant", "zh-cn", "zh-sg", "zh-tw", "zh-hk":
		return "zh"
	}

	if idx := strings.IndexRune(code, '-'); idx > 0 {
		code = code[:idx]
	}

	return code
}

func load() {
	loadOnce.Do(func() {
		catalogs = make(map[string]catalog)
		err := loadEmbeddedCatalogs()
		if err != nil {
			loadError = err
			return
		}

		if localeDir := strings.TrimSpace(os.Getenv("TRAFFIC_LOCALES_DIR")); localeDir != "" {
			err = loadExternalCatalogs(localeDir)
		}

		if err != nil {
			loadError = err
		}
		rebuildSupportedLanguageList()
		if _, ok := catalogs[currentLang]; !ok {
			if _, fallbackExists := catalogs["en"]; fallbackExists {
				currentLang = "en"
			}
		}
	})
}

func resetForTests() {
	currentMu.Lock()
	defer currentMu.Unlock()

	currentLang = "en"
	catalogs = make(map[string]catalog)
	supported = nil
	loadError = nil
	loadOnce = sync.Once{}
}
