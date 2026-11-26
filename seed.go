package main

// `sahand-projects seed <dir>` builds the starter content from the latest
// GitHub releases (run at bundle-build time, never committed): XrayOne,
// MiniMonitor, the works in seed_more.go, and Xray-core (unlisted, for
// XrayOne's step-one installer).

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed seed
var seedFS embed.FS

type ghRelease struct {
	Tag       string `json:"tag_name"`
	Name      string `json:"name"`
	Published string `json:"published_at"`
	Assets    []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

var ghClient = &http.Client{Timeout: 30 * time.Minute}

func ghGet(u string) (*http.Response, error) {
	do := func(auth bool) (*http.Response, error) {
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("User-Agent", "sahand-projects-seed")
		if t := os.Getenv("GITHUB_TOKEN"); auth && t != "" && strings.Contains(u, "api.github.com") {
			req.Header.Set("Authorization", "Bearer "+t)
		}
		return ghClient.Do(req)
	}
	var resp *http.Response
	var err error
	for try := 0; try < 4; try++ { // GitHub has short hiccups (502/503); retry them
		if try > 0 {
			time.Sleep(time.Duration(try*3) * time.Second)
		}
		resp, err = do(true)
		if err == nil && resp.StatusCode == http.StatusUnauthorized { // a bad token: public repos work without one
			resp.Body.Close()
			resp, err = do(false)
		}
		if err == nil && resp.StatusCode < 500 {
			break
		}
		if err == nil && try < 3 {
			resp.Body.Close()
		}
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	return resp, nil
}

func latestRelease(repo string) (*ghRelease, error) {
	resp, err := ghGet("https://api.github.com/repos/" + repo + "/releases/latest")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r ghRelease
	return &r, json.NewDecoder(resp.Body).Decode(&r)
}

func ghText(u string) (string, error) {
	resp, err := ghGet(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(b), err
}

// fetchAsset downloads one release asset into dir, returning size and SHA-256.
func fetchAsset(r *ghRelease, name, dir string) (int64, string, error) {
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && fi.Size() == a.Size {
			sum, err := fileSHA256(p)
			fmt.Printf("  cached  %s\n", name)
			return fi.Size(), sum, err
		}
		fmt.Printf("  fetch   %s (%s)\n", name, humanSize(a.Size))
		resp, err := ghGet(a.URL)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		f, err := os.Create(p + ".tmp")
		if err != nil {
			return 0, "", err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(f, h), resp.Body)
		f.Close()
		if err != nil {
			return 0, "", err
		}
		if a.Size > 0 && n != a.Size {
			return 0, "", fmt.Errorf("%s: got %d bytes, expected %d", name, n, a.Size)
		}
		return n, hex.EncodeToString(h.Sum(nil)), os.Rename(p+".tmp", p)
	}
	return 0, "", errors.New("release " + r.Tag + " has no asset " + name)
}

func writeSeedFile(dst, name string) error {
	b, err := seedFS.ReadFile("seed/" + name)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func buildSeed(out string) error {
	st, err := OpenStore(out)
	if err != nil {
		return err
	}
	c := defaultContent()
	// keep site settings of an existing content.json
	if _, err := os.Stat(filepath.Join(out, "content.json")); err == nil {
		c.Site = st.C.Site
	}
	xo, err := seedXrayOne(st)
	if err != nil {
		return fmt.Errorf("XrayOne: %w", err)
	}
	mm, err := seedMiniMonitor(st)
	if err != nil {
		return fmt.Errorf("MiniMonitor: %w", err)
	}
	xc, err := seedXrayCore(st)
	if err != nil {
		return fmt.Errorf("Xray-core: %w", err)
	}
	c.Apps = []*App{xo, mm}
	seeded := map[string]bool{xo.Slug: true, mm.Slug: true, xc.Slug: true}
	for _, w := range moreWorks {
		fmt.Println(w.Name.En)
		a, err := seedWork(st, w)
		if err != nil {
			return fmt.Errorf("%s: %w", w.Name.En, err)
		}
		c.Apps = append(c.Apps, a)
		seeded[a.Slug] = true
	}
	c.Apps = append(c.Apps, xc)
	// apps added by hand earlier stay, after the seeded ones
	for _, a := range st.C.Apps {
		if !seeded[a.Slug] {
			c.Apps = append(c.Apps, a)
		}
	}
	st.C = c
	if err := st.SaveContent(); err != nil {
		return err
	}
	fmt.Printf("Seed ready in %s: %d apps\n", out, len(c.Apps))
	return nil
}

func pubDate(r *ghRelease) string {
	if len(r.Published) >= 10 {
		return r.Published[:10]
	}
	return today()
}

func seedXrayOne(st *Store) (*App, error) {
	const gh = "sahandfarshad/xray-one"
	r, err := latestRelease(gh)
	if err != nil {
		return nil, err
	}
	dir := st.AppDir("xray-one")
	os.MkdirAll(st.MediaDir("xray-one"), 0o755)
	a := &App{Slug: "xray-one", Kind: "server", Version: strings.TrimPrefix(r.Tag, "v"), Updated: pubDate(r),
		Source: "github.com/" + gh, Requires: []string{"xray-core"}, Screenshots: []string{}}
	a.Name = L{"XrayOne", "XrayOne"}
	a.Short = L{"پنل سبک و مینیمال که کنار هسته‌ی Xray می‌نشیند، نه روی آن.", "A light, minimal panel that sits beside the Xray core — never on top of it."}
	a.Description = L{xrayOneFa, xrayOneEn}
	a.InstallNote = L{"پنل؛ بعد از نصب، منوی SSH آن باز می‌شود", "the panel; its SSH menu opens when it is done"}
	for _, f := range []struct{ name, arch string }{{"xray-one-linux-amd64", "x64"}, {"xray-one-linux-arm64", "arm64"}} {
		n, sum, err := fetchAsset(r, f.name, dir)
		if err != nil {
			return nil, err
		}
		a.Files = append(a.Files, File{Name: f.name, Platform: "linux", Arch: f.arch, Size: n, SHA256: sum, OnCard: true,
			Label: L{"لینوکس " + f.arch, "Linux " + f.arch}})
	}
	if _, _, err := fetchAsset(r, "SHA256SUMS", dir); err != nil {
		return nil, err
	}
	sh, err := ghText("https://raw.githubusercontent.com/" + gh + "/" + r.Tag + "/install.sh")
	if err != nil {
		return nil, err
	}
	if a.Installer, err = rewriteXrayOneInstaller(sh); err != nil {
		return nil, err
	}
	if readme, err := ghText("https://raw.githubusercontent.com/" + gh + "/" + r.Tag + "/README.md"); err == nil {
		a.Changelog = changelogFromReadme(readme, 4)
	}
	if !repoIcon(st, "xray-one", gh, "icon.svg", a) {
		if err := writeSeedFile(filepath.Join(st.MediaDir("xray-one"), "icon.svg"), "xray-one.svg"); err != nil {
			return nil, err
		}
		a.Icon = "icon.svg"
	}
	return a, nil
}

var (
	reBaseIf   = regexp.MustCompile(`(?m)^if \[ "\$VER" = "latest" \]; then BASE=.*\n(else BASE=.*\n)?`)
	reBaseLine = regexp.MustCompile(`(?m)^\s*BASE="https://github\.com[^"]*"\s*$`)
)

// rewriteXrayOneInstaller points XrayOne's install.sh at this portal; the
// checksum check stays as it is.
func rewriteXrayOneInstaller(sh string) (string, error) {
	out := reBaseIf.ReplaceAllString(sh, "BASE=\"{{FILES}}\"\n")
	out = reBaseLine.ReplaceAllString(out, "BASE=\"{{FILES}}\"")
	if !strings.Contains(out, `BASE="{{FILES}}"`) {
		return "", errors.New("could not find BASE= in XrayOne's install.sh")
	}
	if strings.Contains(out, "github.com/$REPO/releases") {
		return "", errors.New("install.sh still downloads from GitHub after rewrite")
	}
	if !strings.Contains(out, "sha256sum -c") {
		return "", errors.New("install.sh has no checksum check")
	}
	if i := strings.Index(out, "\n"); strings.HasPrefix(out, "#!") && i > 0 {
		out = out[:i+1] + "# Served by Sahand's Projects: every download comes from {{BASE}}\n" + out[i+1:]
	}
	return out, nil
}

var (
	reVerHead = regexp.MustCompile(`^##\s+v?(\d+(?:\.\d+)*)\s*$`)
	rePersian = regexp.MustCompile(`[\x{0600}-\x{06FF}]`)
)

// changelogFromReadme turns the README's "## vX.Y" sections into a
// bilingual changelog (newest first): Persian lines go to fa, the rest to en.
func changelogFromReadme(readme string, keep int) L {
	type sec struct {
		ver    string
		fa, en []string
	}
	var secs []*sec
	var cur *sec
	for _, ln := range strings.Split(readme, "\n") {
		if m := reVerHead.FindStringSubmatch(strings.TrimSpace(ln)); m != nil {
			cur = &sec{ver: m[1]}
			secs = append(secs, cur)
			continue
		}
		if strings.HasPrefix(ln, "## ") {
			cur = nil
			continue
		}
		if cur == nil || strings.TrimSpace(ln) == "" {
			continue
		}
		if !rePersian.MatchString(ln) {
			cur.en = append(cur.en, ln)
			continue
		}
		// "English. / فارسی." lines: split them between the two languages
		bullet := ""
		body := strings.TrimSpace(ln)
		if strings.HasPrefix(body, "- ") {
			bullet, body = "- ", body[2:]
		}
		var faParts, enParts []string
		for _, part := range strings.Split(body, " / ") {
			if rePersian.MatchString(part) {
				faParts = append(faParts, strings.TrimSpace(part))
			} else {
				enParts = append(enParts, strings.TrimSpace(part))
			}
		}
		if len(enParts) > 0 {
			cur.en = append(cur.en, bullet+strings.Join(enParts, " / "))
		}
		cur.fa = append(cur.fa, bullet+strings.Join(faParts, " / "))
	}
	vkey := func(v string) []int {
		var k []int
		for _, p := range strings.Split(v, ".") {
			n, _ := strconv.Atoi(p)
			k = append(k, n)
		}
		for len(k) < 3 {
			k = append(k, 0)
		}
		return k
	}
	sort.SliceStable(secs, func(i, j int) bool {
		a, b := vkey(secs[i].ver), vkey(secs[j].ver)
		for x := 0; x < 3; x++ {
			if a[x] != b[x] {
				return a[x] > b[x]
			}
		}
		return false
	})
	if len(secs) > keep {
		secs = secs[:keep]
	}
	var fa, en strings.Builder
	for _, s := range secs {
		en.WriteString("### " + s.ver + "\n\n" + strings.Join(s.en, "\n") + "\n\n")
		fa.WriteString("### " + s.ver + "\n\n")
		if len(s.fa) > 0 {
			fa.WriteString(strings.Join(s.fa, "\n") + "\n\n")
		} else {
			fa.WriteString(strings.Join(s.en, "\n") + "\n\n")
		}
	}
	return L{strings.TrimSpace(fa.String()), strings.TrimSpace(en.String())}
}

func seedMiniMonitor(st *Store) (*App, error) {
	const gh = "sahandfarshad/mini-monitoring"
	r, err := latestRelease(gh)
	if err != nil {
		return nil, err
	}
	dir := st.AppDir("minimonitor")
	os.MkdirAll(st.MediaDir("minimonitor"), 0o755)
	a := &App{Slug: "minimonitor", Kind: "app", Version: strings.TrimPrefix(r.Tag, "v"), Updated: pubDate(r),
		Source: "github.com/" + gh, Screenshots: []string{}}
	a.Name = L{"MiniMonitor", "MiniMonitor"}
	a.Short = L{"ویجت کوچک ویندوز و اندروید برای دیدن لحظه‌ای سرعت شبکه، CPU و RAM سرورها.", "A tiny Windows & Android widget: live network speed, CPU and RAM of your servers."}
	a.Description = L{miniFa, miniEn}
	for _, as := range r.Assets {
		n := strings.ToLower(as.Name)
		var f File
		switch {
		case strings.HasSuffix(n, ".apk"):
			f = File{Platform: "android", Label: L{"اندروید APK", "Android APK"}}
		case strings.HasSuffix(n, ".exe"):
			f = File{Platform: "windows", Arch: "x64", Label: L{"ویندوز EXE", "Windows EXE"}}
		case strings.Contains(n, "windows") && strings.HasSuffix(n, ".zip"):
			f = File{Platform: "windows", Arch: "x64", Label: L{"ویندوز ۶۴ بیتی", "Windows x64"}}
		default:
			continue
		}
		size, sum, err := fetchAsset(r, as.Name, dir)
		if err != nil {
			return nil, err
		}
		f.Name, f.Size, f.SHA256, f.OnCard = as.Name, size, sum, true
		a.Files = append(a.Files, f)
	}
	sort.SliceStable(a.Files, func(i, j int) bool { return a.Files[i].Platform == "windows" && a.Files[j].Platform != "windows" })
	if len(a.Files) == 0 {
		return nil, errors.New("no EXE/ZIP/APK in release " + r.Tag)
	}
	resp, err := ghGet("https://raw.githubusercontent.com/" + gh + "/" + r.Tag + "/icon.png")
	if err == nil {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if len(b) > 0 && os.WriteFile(filepath.Join(st.MediaDir("minimonitor"), "icon.png"), b, 0o644) == nil {
			a.Icon = "icon.png"
		}
	}
	return a, nil
}

func seedXrayCore(st *Store) (*App, error) {
	const gh = "XTLS/Xray-core"
	r, err := latestRelease(gh)
	if err != nil {
		return nil, err
	}
	dir := st.AppDir("xray-core")
	os.MkdirAll(st.MediaDir("xray-core"), 0o755)
	a := &App{Slug: "xray-core", Kind: "server", Version: strings.TrimPrefix(r.Tag, "v"), Updated: pubDate(r), Hidden: true,
		Source: "github.com/" + gh, Screenshots: []string{}}
	a.Name = L{"Xray-core", "Xray-core"}
	a.Short = L{"هسته‌ی رسمی Xray (پروژه‌ی XTLS)، برای نصب بدون گیت‌هاب.", "The official Xray core by Project X (XTLS), for installs without GitHub."}
	a.Description = L{xrayCoreFa, xrayCoreEn}
	a.InstallNote = L{"هسته‌ی Xray، با همان چیدمان اسکریپت رسمی XTLS", "the Xray core, in the official XTLS layout"}
	var sums strings.Builder
	for _, f := range []struct{ name, arch string }{{"Xray-linux-64.zip", "x64"}, {"Xray-linux-arm64-v8a.zip", "arm64"}} {
		n, sum, err := fetchAsset(r, f.name, dir)
		if err != nil {
			return nil, err
		}
		// cross-check with the official .dgst file when it is there
		if dg, err := ghTextAsset(r, f.name+".dgst"); err == nil {
			if !strings.Contains(strings.ToLower(dg), sum) {
				return nil, errors.New(f.name + ": SHA-256 does not match the official .dgst")
			}
		}
		a.Files = append(a.Files, File{Name: f.name, Platform: "linux", Arch: f.arch, Size: n, SHA256: sum, OnCard: true,
			Label: L{"لینوکس " + f.arch, "Linux " + f.arch}})
		fmt.Fprintf(&sums, "%s  %s\n", sum, f.name)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
		return nil, err
	}
	b, err := seedFS.ReadFile("seed/xray-core-install.sh")
	if err != nil {
		return nil, err
	}
	a.Installer = string(b)
	if err := writeSeedFile(filepath.Join(st.MediaDir("xray-core"), "icon.svg"), "xray-core.svg"); err != nil {
		return nil, err
	}
	a.Icon = "icon.svg"
	return a, nil
}

func ghTextAsset(r *ghRelease, name string) (string, error) {
	for _, a := range r.Assets {
		if a.Name == name {
			return ghText(a.URL)
		}
	}
	return "", errors.New("no asset " + name)
}

const xrayOneEn = `XrayOne is a light, minimal panel that sits **beside** a headless Xray core. It never replaces the binary or ` + "`xray.service`" + `, and ` + "`config.json`" + ` stays the single source of truth — so Xray, and tools like Muse99, keep working exactly as before. Remove the panel and nothing about Xray changes.

## What it does

- **Finds your Xray** on its own: binary, version, service state and the real config path. Inbounds made by hand show up as they are.
- **Inbounds** — VLESS, VMess, Trojan and Shadowsocks 2022 over TCP, WS, gRPC, XHTTP and HTTPUpgrade, with REALITY, TLS or none. Quick setup offers twenty ready-made types, each with a free port.
- **Clients** — expiry, traffic limits, share links, QR codes and a subscription page that shows usage, days left and one-tap "Add to app" buttons.
- **Rotating tunnels** between a main and a middle server: WS, XHTTP, REALITY, WireGuard, mKCP, GRE, FRP, Backhaul and SSH. A middle server judges each way by real traffic and moves on by itself when one is blocked.
- **Safe by design** — every change is backed up, tested with ` + "`xray run -test`" + ` and rolled back if Xray rejects it. Key order and unknown fields are kept, so hand edits survive.
- Secret path, bcrypt login with lockout, SSL from the SSH menu, Persian and English, light and dark.

## Install

Install **Xray-core first** (step 1), then the panel (step 2). Both commands download everything from this site, so they work even when GitHub is out of reach. The panel installs with no questions: a free random port, a secret path and a random password, then its SSH menu opens. Run ` + "`xray-one`" + ` on the server any time to change them.`

const xrayOneFa = `XrayOne پنلی سبک و مینیمال است که **کنار** هسته‌ی Xray می‌نشیند، نه روی آن. باینری و سرویس ` + "`xray`" + ` دست نمی‌خورند و ` + "`config.json`" + ` تنها منبع حقیقت می‌ماند؛ پس Xray و ابزارهایی مثل Muse99 درست مثل قبل کار می‌کنند. اگر پنل را پاک کنید، در Xray هیچ چیز عوض نمی‌شود.

## امکانات

- **پیدا کردن خودکار Xray**: باینری، نسخه، وضعیت سرویس و مسیر واقعی کانفیگ. اینباندهایی که دستی ساخته‌اید همان‌طور که هستند نشان داده می‌شوند.
- **اینباندها**: VLESS، VMess، Trojan و Shadowsocks 2022 روی TCP، WS، gRPC، XHTTP و HTTPUpgrade، با REALITY، TLS یا بدون آن. «ساخت سریع» بیست نوع آماده دارد که هر کدام پورت آزاد خودش را می‌گیرد.
- **کاربران**: تاریخ انقضا، سقف ترافیک، لینک اشتراک‌گذاری، QR و صفحه‌ی اشتراکی که مصرف، روزهای باقی‌مانده و دکمه‌ی «افزودن به برنامه» را نشان می‌دهد.
- **تانل چرخشی** بین سرور اصلی و سرور میانی: WS، XHTTP، REALITY، WireGuard، mKCP، GRE، FRP، Backhaul و SSH. سرور میانی هر مسیر را با ترافیک واقعی می‌سنجد و اگر مسدود شد، خودش سراغ مسیر بعدی می‌رود.
- **ایمن از پایه**: از هر تغییر نسخه‌ی پشتیبان گرفته می‌شود، با ` + "`xray run -test`" + ` آزمایش می‌شود و اگر Xray نپذیرد، به حالت قبل برمی‌گردد. ترتیب کلیدها و فیلدهای ناشناخته حفظ می‌شوند.
- مسیر مخفی، ورود با bcrypt و قفل موقت، SSL از منوی SSH، فارسی و انگلیسی، روشن و تاریک.

## نصب

**اول Xray-core** (مرحله‌ی ۱) و بعد پنل (مرحله‌ی ۲) را نصب کنید. هر دو دستور همه‌چیز را از همین سایت دانلود می‌کنند، پس وقتی گیت‌هاب در دسترس نیست هم کار می‌کنند. پنل بدون هیچ سؤالی نصب می‌شود: پورت آزاد تصادفی، مسیر مخفی و رمز تصادفی؛ و بعد منوی SSH باز می‌شود. هر وقت خواستید روی سرور ` + "`xray-one`" + ` را اجرا کنید تا تنظیمات را عوض کنید.`

const miniEn = `MiniMonitor is a tiny, always-on-top widget that shows the **live network speed, CPU and RAM** of your Linux servers — on Windows and on Android.

## Why it is different

- **Agentless, near-zero load.** Nothing is installed on the server. One SSH session per server runs a loop made only of shell built-ins — no process is spawned per sample — and prints a single line of twelve numbers each tick. That is about 9 KB a minute from the server at a one-second interval, which you can stretch up to sixty.
- **Password or private key.** Secrets are encrypted with Windows DPAPI on Windows and kept in the app's private storage on Android.
- **Three sizes** — a one-line strip, medium and large — each with its own scale. Colours, opacity, chart span, units and always-on-top are yours to adjust.

## Use

- Press **+** to add a server; servers stack below each other.
- Right-click (long-press on Android) a server to edit, resize, move, pause or delete it. Double-click to edit.

The server only needs Linux with ` + "`bash`" + ` and ` + "`/proc`" + `.`

const miniFa = `MiniMonitor ویجتی کوچک و همیشه‌رو است که **سرعت لحظه‌ای شبکه، CPU و RAM** سرورهای لینوکسی شما را نشان می‌دهد؛ روی ویندوز و اندروید.

## چه چیزی آن را متفاوت می‌کند

- **بدون نصب روی سرور، تقریباً بدون بار.** هیچ چیزی روی سرور نصب نمی‌شود. برای هر سرور فقط یک نشست SSH باز می‌ماند که حلقه‌ای ساخته‌شده فقط از دستورهای داخلی shell را اجرا می‌کند (برای هر نمونه هیچ پردازه‌ی تازه‌ای ساخته نمی‌شود) و در هر تیک یک خط دوازده‌عددی می‌فرستد. با فاصله‌ی یک‌ثانیه‌ای حدود ۹ کیلوبایت در دقیقه؛ فاصله تا شصت ثانیه قابل تنظیم است.
- **رمز عبور یا کلید خصوصی.** روی ویندوز با DPAPI رمزنگاری می‌شود و روی اندروید در فضای خصوصی برنامه می‌ماند.
- **سه اندازه**: یک نوار تک‌خطی، متوسط و بزرگ، هر کدام با مقیاس خودش. رنگ‌ها، شفافیت، بازه‌ی نمودار، واحدها و همیشه‌رو بودن قابل تنظیم‌اند.

## استفاده

- با **+** سرور اضافه کنید؛ سرورها زیر هم قرار می‌گیرند.
- روی هر سرور راست‌کلیک کنید (در اندروید لمس طولانی) تا ویرایش، تغییر اندازه، جابه‌جایی، توقف یا حذف کنید. دوبار کلیک برای ویرایش.

سرور فقط به لینوکس با ` + "`bash`" + ` و ` + "`/proc`" + ` نیاز دارد.`

const xrayCoreEn = `The official **Xray-core** by Project X (XTLS), mirrored here so servers can install it without reaching GitHub.

The installer puts it in the same layout as the official XTLS/Xray-install script — ` + "`/usr/local/bin/xray`" + `, geodata in ` + "`/usr/local/share/xray`" + `, config in ` + "`/usr/local/etc/xray/config.json`" + ` and the ` + "`xray`" + ` systemd service — which is exactly where XrayOne looks for it. Running it again updates the binary and geodata and never touches your config.`

const xrayCoreFa = `هسته‌ی رسمی **Xray-core** از پروژه‌ی XTLS که این‌جا نگه داشته شده تا سرورها بدون دسترسی به گیت‌هاب نصبش کنند.

نصب‌کننده آن را با همان چیدمان اسکریپت رسمی XTLS نصب می‌کند: ` + "`/usr/local/bin/xray`" + `، فایل‌های geo در ` + "`/usr/local/share/xray`" + `، کانفیگ در ` + "`/usr/local/etc/xray/config.json`" + ` و سرویس ` + "`xray`" + `؛ یعنی دقیقاً جایی که XrayOne دنبالش می‌گردد. اجرای دوباره، باینری و فایل‌های geo را به‌روز می‌کند و به کانفیگ دست نمی‌زند.`
