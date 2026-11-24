package main

import (
	"fmt"
	"strings"
)

var uiText = map[string]L{
	"works":         {"آثار", "Works"},
	"worksLead":     {"هر برنامه را مستقیم از همین سرور بگیرید.", "Take any of them straight from this server."},
	"details":       {"جزئیات", "Details"},
	"download":      {"دانلود", "Download"},
	"downloads":     {"دانلودها", "Downloads"},
	"install":       {"نصب", "Install"},
	"installServer": {"نصب روی سرور", "Install on a server"},
	"installLead":   {"این دستور را روی سرور لینوکسی (با دسترسی root) اجرا کنید. همه‌چیز از همین سایت دانلود می‌شود، نه از گیت‌هاب.", "Run this on a Linux server as root. Everything is fetched from this site, never from GitHub."},
	"installSteps":  {"به همین ترتیب اجرا کنید:", "Run in this order:"},
	"step":          {"مرحله", "Step"},
	"copy":          {"کپی", "Copy"},
	"copied":        {"کپی شد", "Copied"},
	"screens":       {"تصاویر", "Screenshots"},
	"about":         {"درباره", "About"},
	"changelog":     {"تغییرات", "Changelog"},
	"version":       {"نسخه", "Version"},
	"size":          {"حجم", "Size"},
	"updated":       {"به‌روزرسانی", "Updated"},
	"back":          {"همه‌ی آثار", "All works"},
	"theme":         {"تغییر پوسته", "Toggle theme"},
	"langSwitch":    {"English", "فارسی"},
	"langLabel":     {"Switch to English", "تغییر به فارسی"},
	"mirrorTitle":   {"یک نسخه‌ی دیگر بسازید", "Run a mirror"},
	"mirrorLead":    {"با این دستور، همین سایت با همه‌ی برنامه‌ها روی سرور شما هم راه می‌افتد.", "This one line brings up this same site, with every download, on your own server."},
	"offline":       {"بدون وابستگی به اینترنت بین‌الملل", "Independent of the international internet"},
	"files":         {"فایل", "files"},
	"noApps":        {"هنوز اثری منتشر نشده است.", "Nothing published yet."},
	"close":         {"بستن", "Close"},
	"prev":          {"قبلی", "Previous"},
	"next":          {"بعدی", "Next"},
	"source":        {"کد منبع", "Source"},
	"checksum":      {"SHA-256", "SHA-256"},
	"skip":          {"پرش به محتوا", "Skip to content"},
	"notFound":      {"این صفحه پیدا نشد.", "This page could not be found."},
	"home":          {"خانه", "Home"},
	"verify":        {"برای اطمینان از سالم بودن فایل، هش SHA-256 آن را مقایسه کنید.", "Compare the SHA-256 hash to be sure the file arrived intact."},
	"kind.app":      {"برنامه", "App"},
	"kind.server":   {"سرور", "Server"},
	"kind.tool":     {"ابزار", "Tool"},
	"p.windows":     {"ویندوز", "Windows"},
	"p.android":     {"اندروید", "Android"},
	"p.linux":       {"لینوکس", "Linux"},
	"p.macos":       {"مک", "macOS"},
	"p.ios":         {"iOS", "iOS"},
	"p.web":         {"وب", "Web"},
	"p.other":       {"سایر", "Other"},
}

func T(lang, key string) string {
	if l, ok := uiText[key]; ok {
		return l.Get(lang)
	}
	return key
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
	return fmt.Sprintf("%d %s %d", d, enMonths[m-1], y)
}
