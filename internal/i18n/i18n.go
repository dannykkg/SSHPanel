// Package i18n holds the backend's own UI strings: tray menus, native dialog
// titles, system notifications and display data the Go side builds for the UI.
//
// Errors do NOT go through this package; they use internal/apperr codes and are
// translated by the frontend.
//
// Catalogs are split by area into msgs_<area>.go files, each registering its
// zh-CN and en entries from init(). Keys are "<area>.<name>" and templates use
// {name} placeholders.
package i18n

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"sshpanel/internal/apperr"
)

const (
	ZH = "zh-CN"
	EN = "en"
)

var (
	mu       sync.RWMutex
	catalogs = map[string]map[string]string{ZH: {}, EN: {}}
	current  atomic.Value // string
)

func init() {
	current.Store(detectSystemLang())
}

// Register adds entries to a language catalog. Call it from init() in msgs_<area>.go.
func Register(lang string, entries map[string]string) {
	mu.Lock()
	defer mu.Unlock()
	cat, ok := catalogs[lang]
	if !ok {
		cat = map[string]string{}
		catalogs[lang] = cat
	}
	for k, v := range entries {
		cat[k] = v
	}
}

// Normalize maps any language tag to a supported one ("zh*" -> zh-CN, everything else -> en).
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(l, "zh") {
		return ZH
	}
	return EN
}

// SetLang sets the active UI language. The frontend calls this with the language it resolved.
func SetLang(lang string) { current.Store(Normalize(lang)) }

// Lang returns the active UI language.
func Lang() string { return current.Load().(string) }

// T returns the active-language string for key, with {name} placeholders filled
// from kv (alternating names and values). Falls back to English, then to the key.
func T(key string, kv ...any) string {
	return TL(Lang(), key, kv...)
}

// TL is T for an explicit language.
func TL(lang, key string, kv ...any) string {
	mu.RLock()
	tmpl, ok := catalogs[Normalize(lang)][key]
	if !ok {
		tmpl, ok = catalogs[EN][key]
	}
	mu.RUnlock()
	if !ok {
		tmpl = key
	}
	if len(kv) == 0 {
		return tmpl
	}
	p := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			p[k] = kv[i+1]
		}
	}
	return apperr.Render(tmpl, p)
}

// detectSystemLang is a best-effort default used until the frontend reports its language.
func detectSystemLang() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(env); v != "" && v != "C" && v != "POSIX" {
			return Normalize(v)
		}
	}
	return ZH
}
