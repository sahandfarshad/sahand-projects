package main

import (
	"strings"
	"testing"
)

func TestLanguages(t *testing.T) {
	want := []string{"en", "fa", "ar", "ur", "tr", "tk", "ru", "be", "zh", "ko", "my", "vi", "es", "am", "ti"}
	if len(Langs) != len(want) {
		t.Fatalf("got %d languages, want %d", len(Langs), len(want))
	}
	for i, c := range want {
		if Langs[i].Code != c {
			t.Errorf("picker[%d] = %s, want %s", i, Langs[i].Code, c)
		}
		if got, rtl := isRTL(c), c == "fa" || c == "ar" || c == "ur"; got != rtl {
			t.Errorf("%s rtl = %v", c, got)
		}
	}
	for _, l := range Langs {
		for k, en := range uiText["en"] {
			s := uiText[l.Code][k]
			if s == "" {
				t.Errorf("%s: missing %s", l.Code, k)
			}
			if strings.Contains(en, "{n}") && !strings.Contains(s, "{n}") {
				t.Errorf("%s: %s lost {n}", l.Code, k)
			}
		}
	}
	if defaultLang != "en" || T("xx", "works") != "Works" {
		t.Error("English must be the default and fallback")
	}
	if (L{Fa: "ف", En: "E"}).Get("ru") != "E" || (L{Fa: "ف"}).Get("ru") != "ف" || (L{Fa: "ف", En: "E"}).Get("fa") != "ف" {
		t.Error("content fallback")
	}
}
