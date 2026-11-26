package main

// The rest of Sahand's works, mirrored from their GitHub releases at
// bundle-build time. Each installer runs unchanged except for a small shim
// at its top: curl, wget and `git clone` are redirected so every GitHub URL
// (release assets, the releases API, raw files, the source) is served by
// this portal instead.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type assetRule struct {
	Re       string // regexp on the asset name
	Platform string
	Arch     string
	Label    L
}

type extraAsset struct{ Repo, Tag, Name string }

type wpZip struct {
	Ref, Folder, Name string // repo ref, top folder WordPress expects, zip name
	Label             L
}

type workSpec struct {
	Slug, Repo, Kind, Tag string // Tag "" = latest release
	Name, Short, Desc     L
	Note                  L
	Files                 []assetRule
	Extra                 []extraAsset
	Raw                   []string // repo paths (at RawRef) the installer fetches
	RawRef                string
	Installer             string // "raw:<path>" | "asset:<name>" | ""
	Source                string // ref of a source tarball for `git clone` ("" = none)
	WP                    *wpZip // WordPress theme/plugin zip built from the repo
}

const linuxFa, linuxEn = "لینوکس ", "Linux "

func linuxBins(prefix string) []assetRule {
	return []assetRule{
		{Re: "^" + regexp.QuoteMeta(prefix) + `(-linux)?-amd64(\.tar\.gz)?$`, Platform: "linux", Arch: "x64", Label: L{linuxFa + "x64", linuxEn + "x64"}},
		{Re: "^" + regexp.QuoteMeta(prefix) + `(-linux)?-arm64(\.tar\.gz)?$`, Platform: "linux", Arch: "arm64", Label: L{linuxFa + "arm64", linuxEn + "arm64"}},
	}
}

var moreWorks = []workSpec{
	{Slug: "server-desktop", Repo: "sahandfarshad/server-desktop", Kind: "server", Installer: "asset:install.sh",
		Name:  L{"Server Desktop", "Server Desktop"},
		Short: L{"دسکتاپ خیلی سبک لینوکس روی سرورها، با Remote Desktop ویندوز.", "A featherweight Linux desktop on your servers, reached with Windows Remote Desktop."},
		Desc: L{`پنل تحت وب که روی سرور اصلی نصب می‌شود و با رمز SSH روی سرورهای دیگر (یا همین سرور) دسکتاپ IceWM با xrdp نصب می‌کند.

- فایل ‎.rdp‎ آماده برای اتصال با Remote Desktop ویندوز
- پورت RDP دلخواه، کاربر دسکتاپ با sudo اختیاری، Firefox و فونت فارسی اختیاری
- عکس از صفحه با Ctrl+Alt+S
- منوی SSH با دستور ` + "`sd`" + `؛ آدرس پنل و RDP بالای منو`,
			`A web panel for your main server that installs an IceWM desktop with xrdp on other servers over SSH — or on itself.

- A ready-made .rdp file for Windows Remote Desktop
- Your choice of RDP port, desktop user with optional sudo, optional Firefox and Persian fonts
- Screenshots with Ctrl+Alt+S
- SSH menu with ` + "`sd`" + `; the panel and RDP addresses sit at its top`},
		Note:  L{"پنل؛ در حین نصب می‌پرسد دسکتاپ روی همین سرور هم نصب شود یا نه", "the panel; it asks whether to put a desktop on this server too"},
		Files: linuxBins("server-desktop")},
	{Slug: "server-firefox", Repo: "sahandfarshad/server-firefox", Kind: "server", Installer: "asset:install.sh",
		Name:  L{"Server Firefox", "Server Firefox"},
		Short: L{"Firefox روی سرورهای لینوکسی، از داخل مرورگر و با SSL.", "Firefox on your Linux servers, opened in any browser over SSL."},
		Desc: L{`پنل تحت وب برای نصب Firefox روی سرورهای دیگر با رمز SSH؛ هر سرور با دامنه‌ی خودش.

- noVNC، Nginx و گواهی Let's Encrypt؛ Firefox تمام‌صفحه و با اتصال خودکار
- ورود با نام کاربری و رمز برای هر سرور
- منوی SSH با دستور ` + "`sf`",
			`A web panel that installs Firefox on other servers over SSH, each one on its own domain.

- noVNC, Nginx and a Let's Encrypt certificate; full-screen Firefox that connects on its own
- A username and password per server
- SSH menu with ` + "`sf`"},
		Files: linuxBins("server-firefox")},
	{Slug: "fastblur", Repo: "sahandfarshad/fastblur", Kind: "app",
		Name:  L{"FastBlur", "FastBlur"},
		Short: L{"تار کردن خودکار اطلاعات حساس در ویدیو: لینک، رمز، ایمیل و کلید API.", "Auto-blurs sensitive info in videos — links, passwords, emails, API keys."},
		Desc: L{`برنامه‌ی ویندوزی (WPF، ‎.NET 8) برای آموزش‌های یوتیوب: اطلاعات حساس را خودش پیدا و تار می‌کند، بدون کار دستی در تدوین.

- کاملاً آفلاین؛ بدون API و بدون اینترنت
- ویدیوهای طولانی (۳۰ دقیقه و بیشتر) با پردازش جریانی
- ffmpeg و tesseract داخل خود فایل ZIP هستند؛ از حالت فشرده خارج کنید و ` + "`FastBlur.exe`" + ` را اجرا کنید`,
			`A Windows desktop app (WPF on .NET 8) for YouTube tutorials: it finds and blurs sensitive info for you, no manual editing.

- Fully offline — no API, no internet at runtime
- Long videos (30 minutes and more) are streamed, not loaded whole
- ffmpeg and tesseract ship inside the ZIP; unzip it and run ` + "`FastBlur.exe`"},
		Files: []assetRule{{Re: `windows.*\.zip$`, Platform: "windows", Arch: "x64", Label: L{"ویندوز ۶۴ بیتی", "Windows x64"}}}},
	{Slug: "smart-notes", Repo: "sahandfarshad/smart-notes", Kind: "app", Installer: "raw:install.sh", RawRef: "main",
		Extra: []extraAsset{{"sahandfarshad/smart-notes", "server-image", "smart-notes-image-amd64.tar.gz"}, {"sahandfarshad/smart-notes", "server-image", "smart-notes-image-arm64.tar.gz"}},
		Name:  L{"دفترچه هوشمند", "Smart Notes"},
		Short: L{"هر چیزی را کوتاه بنویس؛ هوش مصنوعی دسته، عنوان و تگ می‌سازد.", "Jot anything down; AI files it with a category, title and tags."},
		Desc: L{`هوش مصنوعی (Gemini یا هر سرویس سازگار با OpenAI / Anthropic) یادداشت را می‌خواند و دسته، زیردسته، عنوان، جزئیات و تگ‌های فارسی و انگلیسی می‌سازد.

- پنل وب روی سرور خودتان با Docker، بدون کامپایل
- اپ اندروید کاملاً آفلاین با امکان اتصال به سرور
- جستجوی لحظه‌ای فارسی و انگلیسی

برای نصب سرور بدون اینترنت بین‌الملل، Docker باید از قبل روی سرور نصب باشد؛ ایمیج برنامه از همین سایت دانلود می‌شود.`,
			`AI (Gemini, or any OpenAI- or Anthropic-compatible service) reads each note and gives it a category, subcategory, title, details and tags.

- A web panel on your own server with Docker, nothing to compile
- A fully offline Android app that can sync with the server
- Instant search in Persian and English

To install the server without the international internet, Docker must already be on the server; the app image comes from this site.`},
		Note:  L{"سرور (Docker)", "the server (Docker)"},
		Files: []assetRule{{Re: `\.apk$`, Platform: "android", Label: L{"اندروید APK", "Android APK"}}}},
	{Slug: "saayeh-theme", Repo: "sahandfarshad/saayeh-theme", Kind: "tool",
		WP:    &wpZip{Ref: "main", Folder: "saayeh", Name: "saayeh.zip", Label: L{"پوسته‌ی وردپرس (ZIP)", "WordPress theme (ZIP)"}},
		Name:  L{"پوسته‌ی سایه", "Saayeh Theme"},
		Short: L{"پوسته‌ی فروشگاهی مینیمال و راست‌چین ووکامرس برای پوشاک.", "A minimal right-to-left WooCommerce theme for clothing stores."},
		Desc: L{`پوسته با فونت وزیرمتن، رنگ‌های گرم و تایپوگرافی درشت.

- کشوی سبد خرید، علاقه‌مندی‌ها بدون افزونه، جستجوی زنده
- فیلتر سایز، رنگ و قیمت؛ تسویه‌حساب مرحله‌ای با فیلدهای ایرانی
- درگاه زرین‌پال داخلی
- پیش‌نیاز: وردپرس 6.4+، PHP 7.4+، ووکامرس 8+

نصب: پیشخوان وردپرس ← نمایش ← پوسته‌ها ← افزودن ← بارگذاری پوسته.`,
			`A theme with the Vazirmatn font, warm colours and large type.

- Cart drawer, wishlist without a plugin, live search
- Size, colour and price filters; step-by-step checkout with Iranian fields
- Built-in Zarinpal gateway
- Needs WordPress 6.4+, PHP 7.4+, WooCommerce 8+

Install: WordPress dashboard → Appearance → Themes → Add → Upload theme.`}},
	{Slug: "saayeh-demo-importer", Repo: "sahandfarshad/saayeh-demo-importer", Kind: "tool",
		WP:    &wpZip{Ref: "main", Folder: "saayeh-demo-importer", Name: "saayeh-demo-importer.zip", Label: L{"افزونه‌ی وردپرس (ZIP)", "WordPress plugin (ZIP)"}},
		Name:  L{"درون‌ریز دمو سایه", "Saayeh Demo Importer"},
		Short: L{"درون‌ریزی یک‌کلیکی دموی پوسته‌ی سایه، و حذف کامل آن با یک دکمه.", "One-click import of the Saayeh theme demo — and a clean one-click removal."},
		Desc: L{`افزونه‌ی وردپرس برای محصولات متغیر ووکامرس، دسته‌ها، ویژگی‌ها، برگه‌ها، نوشته‌ها، منوها، تنظیمات قالب، کوپن‌ها و حمل‌ونقل.

- رابط فارسی و راست‌چین
- درون‌ریزی مرحله‌به‌مرحله با نوار پیشرفت و «تلاش دوباره»؛ بعد از قطعی ادامه می‌دهد
- اجرای دوباره چیزی را تکراری نمی‌سازد
- پشتیبان از تنظیمات و بازگردانی کامل هنگام حذف دمو`,
			`A WordPress plugin for WooCommerce variable products, categories, attributes, pages, posts, menus, theme settings, coupons and shipping.

- Persian right-to-left interface
- Step-by-step import with progress and Retry; resumes after an interruption
- Running it again creates no duplicates
- Settings are backed up and fully restored when the demo is removed`}},
	{Slug: "blendartai", Repo: "sahand363/blendartai", Kind: "server", Installer: "raw:scripts/install.sh", RawRef: "main",
		Name:  L{"Blendartai", "Blendartai"},
		Short: L{"ترکیب‌گر تصویر با هوش مصنوعی: تصویر اول به سبک تصویر دوم.", "A self-hosted AI image mixer: the first image, in the style of the second."},
		Desc: L{`تصاویرتان را بدهید؛ Blendartai هر بار دو تصویر تصادفی برمی‌دارد، یک مدل تصویر اول را به سبک دومی توصیف می‌کند و مدل دیگری آن را می‌کشد، تا به تعدادی که خواسته‌اید برسد (پیش‌فرض ۱۰۰).

- مکث، ادامه یا توقف در هر لحظه
- پنل وب روی HTTP؛ SSL فقط از منوی SSH (` + "`sudo blendartai`" + `)`,
			`Drop in your images; Blendartai keeps picking two at random, has one AI model describe the first in the style of the second, has another draw it, and repeats up to the count you ask for (100 by default).

- Pause, resume or stop at any time
- Web panel on plain HTTP; SSL only from the SSH menu (` + "`sudo blendartai`" + `)`},
		Files: linuxBins("blendartai")},
	{Slug: "checkspoof", Repo: "sahand363/checkspoof", Kind: "tool", Installer: "raw:install.sh", RawRef: "main",
		Name:  L{"CheckSpoof", "CheckSpoof"},
		Short: L{"آزمایش واقعی IP Spoofing بین دو سرور مستقل.", "A real IP-spoofing test between two independent servers."},
		Desc: L{`دو سرور را با یک کانال کنترلی TLS 1.3 به هم وصل می‌کند و می‌سنجد که آیا بسته‌هایی با IP مبدأ جعلی واقعاً از سرور A خارج می‌شوند و بدون تغییر به سرور B می‌رسند.

روی **هر دو سرور** (Ubuntu/Debian، با root) نصب کنید.`,
			`Links two servers over an authenticated TLS 1.3 control channel and checks whether packets with a forged source IP really leave server A and reach server B unchanged.

Install it on **both servers** (Ubuntu/Debian, as root).`},
		Files: []assetRule{{Re: `^checkspoof$`, Platform: "linux", Arch: "x64", Label: L{linuxFa + "x64", linuxEn + "x64"}}, {Re: `^checkspoof-arm64$`, Platform: "linux", Arch: "arm64", Label: L{linuxFa + "arm64", linuxEn + "arm64"}}}},
	{Slug: "loadinme", Repo: "sahand363/loadinme", Kind: "server", Installer: "raw:install.sh", RawRef: "main",
		Name:  L{"LoadInMe", "LoadInMe"},
		Short: L{"اشتراک فایل و متن از VPS خودتان؛ فایل‌ها چپ، کلیپ‌بورد راست.", "Share files and text from your own VPS — files on the left, a clipboard on the right."},
		Desc: L{`یک صفحه‌ی وب با ورود امن.

- کشیدن و رها کردن فایل یا پوشه با نوار پیشرفت
- کلیپ‌بورد: Ctrl+V هر جای صفحه
- همه‌چیز بعد از ۲۴ ساعت پاک می‌شود، مگر «برای همیشه» را بزنید
- نسخه‌ی ویندوز هم دارد`,
			`One web page behind a login.

- Drag and drop files or whole folders, with progress
- Clipboard: press Ctrl+V anywhere on the page
- Everything expires after 24 hours unless you keep it forever
- Runs on Windows too`},
		Files: append(linuxBins("loadinme"), assetRule{Re: `windows-amd64\.exe$`, Platform: "windows", Arch: "x64", Label: L{"ویندوز EXE", "Windows EXE"}})},
	{Slug: "nokhodi-chat", Repo: "sahand363/nokhodi-chat", Kind: "server", Installer: "raw:install.sh", RawRef: "main",
		Name:  L{"اتاق نخودی", "Nokhodi Chat"},
		Short: L{"چت تحت وب خودمیزبان، سبک و فارسی، با اتاق‌ها و مدیر.", "A light, self-hosted Persian web chat with rooms and an operator."},
		Desc: L{`چت کامل و مدرن با Go (فقط کتابخانه‌ی استاندارد)، مخصوص سرور اوبونتو.

- رابط موبایل‌محور فارسی و راست‌چین
- پیام لحظه‌ای با SSE، ذخیره‌سازی JSON بدون پایگاه داده
- اتاق‌ها به سبک mIRC و یک OP مسئول
- منوی مدیریت با دستور ` + "`nokhodichat`",
			`A complete, modern chat in Go (standard library only), built for an Ubuntu server.

- Mobile-first Persian right-to-left interface
- Real-time messages over SSE, JSON storage, no database server
- mIRC-style rooms with one OP in charge
- Management menu with ` + "`nokhodichat`"},
		Files: []assetRule{{Re: `linux-amd64\.tar\.gz$`, Platform: "linux", Arch: "x64", Label: L{linuxFa + "x64", linuxEn + "x64"}}}},
	{Slug: "sahand-cortext", Repo: "sahand363/sahand-cortext", Kind: "server", Installer: "raw:install.sh", RawRef: "main", Source: "main",
		Name:  L{"Sahand-CorText", "Sahand-CorText"},
		Short: L{"فضای کاری شخصی و امن هوش مصنوعی روی سرور اوبونتوی خودتان.", "A private, single-user AI workspace on your own Ubuntu server."},
		Desc: L{`مرورگر فقط با سرور خودتان حرف می‌زند و درخواست‌ها به سرویس‌های هوش مصنوعی از سمت سرور فرستاده می‌شوند تا IP شما پنهان بماند.

- سرویس‌های زیاد در یک فهرست: Gemini، Anthropic، سرویس‌های سازگار با OpenAI و سرویس‌های دلخواه
- هماهنگی چند مدل، موتور مهارت که از صفحه‌های وب یاد می‌گیرد، ربات تلگرام و پرسونا
- اپ اندروید جداگانه: CorText Chat`,
			`Your browser talks only to your server; requests to AI providers leave from the server, keeping your IP private.

- Many providers in one registry: Gemini, Anthropic, OpenAI-compatible and custom endpoints
- Multi-model orchestration, a skills engine that learns from web pages, Telegram bots and personas
- Companion Android app: CorText Chat`},
		Files: []assetRule{{Re: `^sahand-cortext$`, Platform: "linux", Arch: "x64", Label: L{linuxFa + "x64", linuxEn + "x64"}}, {Re: `^sahand-cortext-arm64$`, Platform: "linux", Arch: "arm64", Label: L{linuxFa + "arm64", linuxEn + "arm64"}}}},
	{Slug: "cortext-chat", Repo: "sahand363/sahand-cortext-android", Kind: "app",
		Name:  L{"CorText Chat", "CorText Chat"},
		Short: L{"اپ اندروید برای چت اصلی Sahand-CorText.", "The Android app for Sahand-CorText's main chat."},
		Desc: L{`کلاینتی مینیمال فقط برای چت اصلی هاب Sahand-CorText؛ بقیه‌ی امکانات در پنل وب می‌مانند. برای استفاده، یک هاب Sahand-CorText در حال اجرا لازم است.

- سه صفحه: فهرست گفتگوها، گفتگو و تنظیمات
- بدون کتابخانه‌ی جانبی
- همان رنگ‌ها و فونت‌های پنل، روشن و تاریک`,
			`A minimal client for the main chat of a Sahand-CorText hub; everything else stays in the web panel. You need a running Sahand-CorText hub.

- Three screens: chat list, chat and settings
- No third-party libraries
- The panel's own colours and fonts, light and dark`},
		Files: []assetRule{{Re: `\.apk$`, Platform: "android", Label: L{"اندروید APK", "Android APK"}}}},
	{Slug: "sahand-mirror", Repo: "sahand363/sahand-mirror", Kind: "server", Installer: "asset:install.sh",
		Name:  L{"سهند میرور", "Sahand Mirror"},
		Short: L{"هاب داخلی برای روزهای قطعی: برنامه‌های گیت‌هاب را آینه می‌کند.", "An in-country hub for shutdowns that mirrors apps normally installed from GitHub."},
		Desc: L{`برنامه‌هایی مثل 3x-ui، zimzim، loadinme و blendartai را با ریلیز، اسکریپت نصب، سورس و فایل‌های لازم روی یک سرور داخل ایران آینه می‌کند تا وقتی فقط اینترنت ملی کار می‌کند، روی سرورهای دیگر با یک خط نصب شوند. اسکریپت‌های نصب بدون تغییر اجرا می‌شوند؛ هاب نقش github.com، api.github.com و raw.githubusercontent.com را بازی می‌کند.

- یک فایل اجرایی Go، پنل وب فارسی و راست‌چین، بدون CDN`,
			`Mirrors apps such as 3x-ui, zimzim, loadinme and blendartai — releases, install scripts, source and the files they need — onto a server inside Iran, so they install in one line when only the national internet works. Install scripts run unchanged: the hub plays github.com, api.github.com and raw.githubusercontent.com.

- One Go binary, a Persian right-to-left web panel, no CDN`},
		Files: linuxBins("sahand-mirror")},
	{Slug: "sahand-mirror-companion", Repo: "sahand363/sahand-mirror-companion", Kind: "server", Installer: "asset:install.sh",
		Name:  L{"همراه سهند میرور", "Sahand Mirror Companion"},
		Short: L{"همراه سهند میرور روی سرورهای مقصد: شبیه‌ساز اینترنت ملی و تست دسترسی.", "Sahand Mirror's companion on target servers: a national-internet simulator and reachability tests."},
		Desc: L{`یک منوی SSH و یک پنل وب فارسی:

- **شبیه‌ساز اینترنت ملی**: همه‌ی ارتباط‌های خروجی جز هاب قطع می‌شود و بعد از زمان تعیین‌شده خودکار وصل می‌شود
- **تست دسترسی**: GitHub، Google، Docker Hub، PyPI، Ubuntu، Let's Encrypt، Cloudflare، Telegram و هاب
- **فهرست برنامه‌های هاب** با دستور نصب یک‌خطی`,
			`An SSH menu and a Persian web panel:

- **National-internet simulator**: cuts every outbound connection except the hub, and reconnects after a set time
- **Reachability tests**: GitHub, Google, Docker Hub, PyPI, Ubuntu, Let's Encrypt, Cloudflare, Telegram and the hub
- **The hub's app list** with one-line install commands`},
		Files: linuxBins("sahand-mirror-companion")},
	{Slug: "sahand-tunnel", Repo: "sahand363/sahand-tunnel", Kind: "server", Tag: "dev", Installer: "raw:install.sh", RawRef: "main",
		Extra: []extraAsset{{"ParsaKSH/spoof-tunnel", "v3.0.2", "spoof-linux-amd64"}, {"ParsaKSH/spoof-tunnel", "v3.0.2", "spoof-linux-arm64"}},
		Name:  L{"Sahand Tunnel", "Sahand Tunnel"},
		Short: L{"تونل خودکار بین سرور ایران و سرورهای خارج، برای شبکه‌های پراختلال.", "Automatic tunnels between an Iran server and servers abroad, for disrupted networks."},
		Desc: L{`یک سرور ورودی (Master، ایران) را با توکن رمزنگاری‌شده‌ی ` + "`st1.`" + ` به یک یا چند سرور خروجی (Agent، خارج) وصل می‌کند. روش‌های انتقال را خودش آزمایش می‌کند، مناسب‌ترین را برمی‌گزیند و ترافیک سرویس‌هایی مثل X-UI، Xray، V2Ray، WireGuard و OpenVPN را عبور می‌دهد.

نصب پنل Master به Caddy نیاز دارد که از مخزن خودش دانلود می‌شود.`,
			`Links an entry server (Master, in Iran) to one or more exit servers (Agents, abroad) with an encrypted ` + "`st1.`" + ` token. It tests the transport methods itself, picks the best one, and carries traffic for services such as X-UI, Xray, V2Ray, WireGuard and OpenVPN.

The Master panel needs Caddy, which comes from Caddy's own repository.`},
		Files: linuxBins("sahand-tunnel")},
	{Slug: "zimzim", Repo: "sahand363/zimzim", Kind: "server", Installer: "raw:install.sh", RawRef: "main",
		Name:  L{"ZimZim", "ZimZim"},
		Short: L{"بی‌سیم کوچک خودمیزبان: لینک مخفی برای هر نفر، فشار بده و حرف بزن.", "A tiny self-hosted walkie-talkie: a secret link for everyone, hold to talk."},
		Desc: L{`یک فایل اجرایی Go، بدون پایگاه داده و بدون حساب ابری.

- برای هر نفر یک بی‌سیم با لینک مخفی، نام کاربری و رمز
- کدهای بی‌شمار با کلید روشن و خاموش؛ دو بی‌سیم با کد مشترک صدای هم را می‌شنوند
- نگه دار و حرف بزن، یا حالت LIVE
- صدا از طریق WebSocket سرور شما؛ پشت هر NAT کار می‌کند
- منو با دستور ` + "`zimzim`",
			`One Go binary, no database, no cloud accounts.

- A walkie for anyone, each with a secret link, username and password
- As many codes as you like, each with an on/off switch; walkies sharing a code hear each other
- Hold to talk, or flip LIVE
- Voice goes through your server over a WebSocket, so it works behind any NAT
- Menu with ` + "`zimzim`"},
		Files: []assetRule{
			{Re: `linux-amd64\.tar\.gz$`, Platform: "linux", Arch: "x64", Label: L{linuxFa + "x64", linuxEn + "x64"}},
			{Re: `linux-arm64\.tar\.gz$`, Platform: "linux", Arch: "arm64", Label: L{linuxFa + "arm64", linuxEn + "arm64"}},
			{Re: `linux-armv7\.tar\.gz$`, Platform: "linux", Arch: "armv7", Label: L{linuxFa + "armv7", linuxEn + "armv7"}}}},
}

func init() {
	// mirror/companion also ship armv7
	for i := range moreWorks {
		if s := &moreWorks[i]; s.Slug == "sahand-mirror" || s.Slug == "sahand-mirror-companion" {
			s.Files = append(s.Files, assetRule{Re: `linux-armv7\.tar\.gz$`, Platform: "linux", Arch: "armv7", Label: L{linuxFa + "armv7", linuxEn + "armv7"}})
		}
	}
}

func releaseByTag(repo, tag string) (*ghRelease, []byte, error) {
	u := "https://api.github.com/repos/" + repo + "/releases/latest"
	if tag != "" {
		u = "https://api.github.com/repos/" + repo + "/releases/tags/" + tag
	}
	resp, err := ghGet(u)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, nil, err
	}
	var r ghRelease
	return &r, raw, json.Unmarshal(raw, &r)
}

// ghFile downloads any URL into dir/name and returns its size and SHA-256.
func ghFile(u, dir, name string) (int64, string, error) {
	resp, err := ghGet(u)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<30))
	if err != nil {
		return 0, "", err
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return 0, "", err
	}
	sum, err := fileSHA256(p)
	return int64(len(b)), sum, err
}

func rawName(p string) string { return "raw__" + strings.ReplaceAll(p, "/", "__") }

func seedWork(st *Store, s workSpec) (*App, error) {
	dir := st.AppDir(s.Slug)
	os.MkdirAll(st.MediaDir(s.Slug), 0o755)
	a := &App{Slug: s.Slug, Kind: s.Kind, Source: "github.com/" + s.Repo, Screenshots: []string{},
		Name: s.Name, Short: s.Short, Description: s.Desc, InstallNote: s.Note}
	if s.WP == nil {
		r, raw, err := releaseByTag(s.Repo, s.Tag)
		if err != nil {
			return nil, err
		}
		a.Version, a.Updated = strings.TrimPrefix(r.Tag, "v"), pubDate(r)
		if s.Tag == "dev" {
			a.Version = "dev"
		}
		if i := strings.LastIndex(a.Version, "-v"); i >= 0 { // "android-v2.0.8"
			a.Version = a.Version[i+2:]
		}
		if a.Version == "latest" { // a rolling tag: the version is in its title
			if m := reNameVer.FindStringSubmatch(r.Name); m != nil {
				a.Version = m[1]
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "release.json"), raw, 0o644); err != nil {
			return nil, err
		}
		for _, as := range r.Assets { // mirror every asset; list the ones people download
			size, sum, err := fetchAsset(r, as.Name, dir)
			if err != nil {
				return nil, err
			}
			for _, rule := range s.Files {
				if regexp.MustCompile(rule.Re).MatchString(as.Name) {
					a.Files = append(a.Files, File{Name: as.Name, Label: rule.Label, Platform: rule.Platform, Arch: rule.Arch, Size: size, SHA256: sum, OnCard: true})
					break
				}
			}
		}
		if len(a.Files) == 0 {
			return nil, errors.New("no downloadable asset in release " + r.Tag)
		}
	}
	for _, x := range s.Extra {
		r, _, err := releaseByTag(x.Repo, x.Tag)
		if err != nil {
			return nil, err
		}
		if _, _, err := fetchAsset(r, x.Name, dir); err != nil {
			return nil, err
		}
	}
	for _, p := range s.Raw {
		if _, _, err := ghFile("https://raw.githubusercontent.com/"+s.Repo+"/"+s.RawRef+"/"+p, dir, rawName(p)); err != nil {
			return nil, err
		}
	}
	if s.Source != "" {
		if _, _, err := ghFile("https://codeload.github.com/"+s.Repo+"/tar.gz/refs/heads/"+s.Source, dir, "source.tar.gz"); err != nil {
			return nil, err
		}
	}
	if s.WP != nil {
		f, err := buildWPZip(s.Repo, s.WP, dir)
		if err != nil {
			return nil, err
		}
		a.Files = []File{f}
		a.Updated = today()
		a.Version = wpVersion(filepath.Join(dir, s.WP.Name))
	}
	if s.Installer != "" {
		var sh, self string
		var err error
		switch kind, p, _ := strings.Cut(s.Installer, ":"); kind {
		case "raw":
			self = p
			sh, err = ghText("https://raw.githubusercontent.com/" + s.Repo + "/" + s.RawRef + "/" + p)
		case "asset":
			var b []byte
			b, err = os.ReadFile(filepath.Join(dir, p))
			sh = string(b)
			self = p // the same script is often fetched from raw main too
		}
		if err != nil {
			return nil, err
		}
		a.Installer = withShim(sh, s.Slug, self)
	}
	return a, nil
}

var reNameVer = regexp.MustCompile(`v?(\d+\.\d+(?:\.\d+)?)`)

var reWPVersion = regexp.MustCompile(`(?mi)^\s*\*?\s*Version:\s*([0-9][0-9A-Za-z.\-]*)`)

// buildWPZip turns the repo's source into the zip WordPress installs: one
// top folder with the theme or plugin's own name, without dev-only files.
func buildWPZip(repo string, w *wpZip, dir string) (File, error) {
	resp, err := ghGet("https://codeload.github.com/" + repo + "/zip/refs/heads/" + w.Ref)
	if err != nil {
		return File{}, err
	}
	src, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	resp.Body.Close()
	if err != nil {
		return File{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(src), int64(len(src)))
	if err != nil {
		return File{}, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		_, rest, ok := strings.Cut(f.Name, "/")
		if !ok || rest == "" {
			continue
		}
		top := strings.SplitN(rest, "/", 2)[0]
		if strings.HasPrefix(top, ".") || top == "tests" || top == "node_modules" {
			continue
		}
		h := f.FileHeader
		h.Name = path.Join(w.Folder, rest)
		if f.FileInfo().IsDir() {
			h.Name += "/"
		}
		out, err := zw.CreateHeader(&h)
		if err != nil {
			return File{}, err
		}
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return File{}, err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if err != nil {
			return File{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return File{}, err
	}
	p := filepath.Join(dir, w.Name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		return File{}, err
	}
	sum, err := fileSHA256(p)
	fmt.Printf("  built   %s (%s)\n", w.Name, humanSize(int64(buf.Len())))
	return File{Name: w.Name, Label: w.Label, Platform: "web", Size: int64(buf.Len()), SHA256: sum, OnCard: true}, err
}

// wpVersion reads "Version:" from style.css or the main plugin file.
func wpVersion(zipPath string) string {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	for _, f := range zr.File {
		parts := strings.Split(f.Name, "/")
		if len(parts) != 2 || !(parts[1] == "style.css" || strings.HasSuffix(parts[1], ".php")) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(rc, 8192))
		rc.Close()
		if m := reWPVersion.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// installShim is placed right after the shebang of a mirrored installer.
const installShim = `# --- Sahand's Projects: every GitHub download below comes from {{BASE}} ---
SP_FILES="{{FILES}}"; SP_SELF_URL="{{BASE}}/i/@SLUG@"; SP_SELF_PATH="@SELF@"
sp_url() {
  case "$1" in
    https://github.com/*/releases/download/*|https://github.com/*/releases/latest/download/*) printf '%s\n' "$SP_FILES/${1##*/}" ;;
    https://api.github.com/repos/*/releases/latest|https://api.github.com/repos/*/releases/latest/) printf '%s\n' "$SP_FILES/release.json" ;;
    https://raw.githubusercontent.com/*)
      local p="${1#https://raw.githubusercontent.com/}"; p="${p#*/}"; p="${p#*/}"; p="${p#*/}"
      if [ "$p" = "$SP_SELF_PATH" ]; then printf '%s\n' "$SP_SELF_URL"; else printf '%s\n' "$SP_FILES/raw__${p//\//__}"; fi ;;
    *) printf '%s\n' "$1" ;;
  esac
}
curl() { local a=() x; for x in "$@"; do a+=("$(sp_url "$x")"); done; command curl "${a[@]}"; }
wget() { local a=() x; for x in "$@"; do a+=("$(sp_url "$x")"); done; command wget "${a[@]}"; }
git() {
  if [ "$1" = clone ]; then
    local x u="" d=""
    for x in "$@"; do case "$x" in https://github.com/*) u="$x" ;; -*|clone|[0-9]*) ;; *) [ -n "$u" ] && d="$x" ;; esac; done
    if [ -n "$u" ]; then
      [ -n "$d" ] || { d="${u##*/}"; d="${d%.git}"; }
      mkdir -p "$d" && command curl -fsSL "$SP_FILES/source.tar.gz" | tar -xz -C "$d" --strip-components=1
      return
    fi
  fi
  command git "$@"
}
export SP_FILES SP_SELF_URL SP_SELF_PATH; export -f sp_url curl wget git
# --- end of shim ---
`

func withShim(sh, slug, self string) string {
	shim := strings.NewReplacer("@SLUG@", slug, "@SELF@", self).Replace(installShim)
	sh = strings.ReplaceAll(sh, "\r\n", "\n")
	if strings.HasPrefix(sh, "#!") {
		i := strings.Index(sh, "\n")
		return sh[:i+1] + shim + sh[i+1:]
	}
	return "#!/usr/bin/env bash\n" + shim + sh
}
