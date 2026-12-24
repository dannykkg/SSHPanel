package i18n

import "testing"

func TestTFallbacks(t *testing.T) {
	Register(ZH, map[string]string{"test.hello": "你好，{name}"})
	Register(EN, map[string]string{"test.hello": "Hello, {name}", "test.only_en": "English only"})

	if got := TL(ZH, "test.hello", "name", "Ada"); got != "你好，Ada" {
		t.Fatalf("zh = %q", got)
	}
	if got := TL("en-US", "test.hello", "name", "Ada"); got != "Hello, Ada" {
		t.Fatalf("en = %q", got)
	}
	if got := TL(ZH, "test.only_en"); got != "English only" {
		t.Fatalf("fallback to en = %q", got)
	}
	if got := TL(ZH, "test.missing"); got != "test.missing" {
		t.Fatalf("fallback to key = %q", got)
	}
}

func TestSetLang(t *testing.T) {
	prev := Lang()
	defer SetLang(prev)
	SetLang("zh-Hans-CN")
	if Lang() != ZH {
		t.Fatalf("Lang() = %q", Lang())
	}
	SetLang("fr")
	if Lang() != EN {
		t.Fatalf("Lang() = %q", Lang())
	}
}
