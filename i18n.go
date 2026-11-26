package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed i18n.json
var i18nJSON []byte

type langInfo struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	English string `json:"english"`
	RTL     bool   `json:"rtl"`
}

// Langs is the picker order; strings[lang][key] holds every UI string.
var (
	Langs   []langInfo
	uiText  map[string]map[string]string
	langSet = map[string]langInfo{}
)

func init() {
	var d struct {
		Langs   []langInfo                   `json:"langs"`
		Strings map[string]map[string]string `json:"strings"`
	}
	if err := json.Unmarshal(i18nJSON, &d); err != nil {
		panic("i18n.json: " + err.Error())
	}
	Langs, uiText = d.Langs, d.Strings
	for _, l := range Langs {
		langSet[l.Code] = l
	}
}

const defaultLang = "en"

func validLang(c string) bool { _, ok := langSet[c]; return ok }
func isRTL(c string) bool     { return langSet[c].RTL }

func T(lang, key string) string {
	if s, ok := uiText[lang][key]; ok && s != "" {
		return s
	}
	if s, ok := uiText[defaultLang][key]; ok {
		return s
	}
	return key
}

// adminStrings returns the admin panel's strings ("a." keys) for lang.
func adminStrings(lang string) map[string]string {
	out := map[string]string{}
	for k := range uiText[defaultLang] {
		if strings.HasPrefix(k, "a.") {
			out[k[2:]] = T(lang, k)
		}
	}
	return out
}

var faDigits = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹", ".", "٫")

func num(lang, s string) string {
	if lang == "fa" {
		return faDigits.Replace(s)
	}
	return s
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func sizeFor(lang string, n int64) string {
	s := humanSize(n)
	if lang == "fa" {
		s = strings.NewReplacer(" GB", " گیگابایت", " MB", " مگابایت", " KB", " کیلوبایت", " B", " بایت").Replace(s)
		return faDigits.Replace(s)
	}
	return s
}

var (
	faMonths = []string{"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور", "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}
	enMonths = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
)

// toJalali converts a Gregorian date to the Solar Hijri calendar.
func toJalali(gy, gm, gd int) (int, int, int) {
	gdm := []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 355666 + 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 + gd + gdm[gm-1]
	jy := -1595 + 33*(days/12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	var jm, jd int
	if days < 186 {
		jm, jd = 1+days/31, 1+days%31
	} else {
		jm, jd = 7+(days-186)/30, 1+(days-186)%30
	}
	return jy, jm, jd
}

// prettyDate renders YYYY-MM-DD as "۳ آذر ۱۴۰۵" or "24 Nov 2026".
func prettyDate(lang, ymd string) string {
	var y, m, d int
	if n, _ := fmt.Sscanf(ymd, "%d-%d-%d", &y, &m, &d); n != 3 || m < 1 || m > 12 {
		return num(lang, ymd)
	}
	if lang == "fa" {
		jy, jm, jd := toJalali(y, m, d)
		return faDigits.Replace(fmt.Sprintf("%d %s %d", jd, faMonths[jm-1], jy))
	}
	if lang == "en" {
		return fmt.Sprintf("%d %s %d", d, enMonths[m-1], y)
	}
	// other languages: ISO here, localized in the browser via Intl (see site.js)
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}
