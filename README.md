# پروژه‌های سهند · Sahand's Projects

سایتی آرام و شیک برای همه‌ی کارهای من، که روی **سرور داخلی** اجرا می‌شود تا وقتی اینترنت بین‌الملل قطع است هم هر کسی بتواند برنامه‌ها را دانلود و نصب کند.
یک فایل اجرایی Go، بدون هیچ درخواست بیرونی از مرورگر (فونت‌ها، استایل و اسکریپت همه داخل همان فایل‌اند).

A quiet, premium showcase for all my work that runs on a **domestic server**, so anyone can download and install my apps even during an internet shutdown.
One static Go binary; the browser never makes an outside request (fonts, styles and scripts are all embedded).

---

## نصب / Install

هر سه روش یک اسکریپت‌اند و خودشان تشخیص می‌دهند از کجا نصب کنند. اسکریپت **پورت** را می‌پرسد (یک پورت آزاد پیشنهاد می‌دهد)، مسیر مخفی مدیریت و رمز تصادفی می‌سازد و در آخر منوی SSH را باز می‌کند.

All three ways run the same script, which detects its source. It **asks for a port** (a free one is suggested), creates a secret admin path and a random password, then opens the SSH menu.

### ۱. بدون اینترنت (بسته‌ی آفلاین) / Offline bundle

فایل `sahand-projects-offline-bundle.tar.gz` را از صفحه‌ی Releases (یا از منوی یک سرور دیگر، گزینه‌ی ۸) بگیرید و با scp به سرور ببرید:

Get `sahand-projects-offline-bundle.tar.gz` from Releases (or export it from any running server, menu option 8) and copy it over:

```bash
scp sahand-projects-offline-bundle.tar.gz root@SERVER:/root/
ssh root@SERVER
tar xzf sahand-projects-offline-bundle.tar.gz
bash sahand-projects/install.sh
```

بسته شامل باینری هر دو معماری (amd64 و arm64)، `install.sh`، `SHA256SUMS` و همه‌ی برنامه‌ها و فایل‌هاست.
The bundle holds both binaries (amd64, arm64), `install.sh`, `SHA256SUMS` and every app with its files.

### ۲. کپی از یک سرور دیگر / Clone another server

روی سرور تازه (با دسترسی root):  On the new server (as root):

```bash
bash <(curl -fsSL http://HOST:PORT/i/sahand-projects)
```

باینری و همه‌ی محتوا از همان سرور کپی می‌شوند؛ هیچ چیزی از گیت‌هاب گرفته نمی‌شود. این دستور پایین هر صفحه‌ی سایت و در منو (گزینه‌ی ۷) هم هست.
The binary and all content come from that server; nothing touches GitHub. The command is shown at the foot of every page and in the menu (option 7).

### ۳. از گیت‌هاب / From GitHub (when the internet is open)

```bash
bash <(curl -fsSL https://github.com/sahandfarshad/sahand-projects/releases/latest/download/install.sh)
```

آخرین نسخه را از Releases می‌گیرد، همراه با همه‌ی کارهای سهند (XrayOne، MiniMonitor، Server Desktop، Server Firefox، FastBlur، دفترچه هوشمند، و ریپوهای sahand363: Blendartai، CheckSpoof، LoadInMe، اتاق نخودی، Sahand-CorText و اپ اندرویدش، سهند میرور و همراهش، Sahand Tunnel، ZimZim) و Xray-core.
It takes the latest release with all of Sahand's works (XrayOne, MiniMonitor, Server Desktop, Server Firefox, FastBlur, Smart Notes, and the sahand363 repos: Blendartai, CheckSpoof, LoadInMe, Nokhodi Chat, Sahand-CorText and its Android app, Sahand Mirror and its companion, Sahand Tunnel, ZimZim) plus Xray-core.

سرورهای قبلی: منوی ۱۰ (Update) بعد از به‌روزرسانی می‌پرسد برنامه‌های تازه اضافه شوند یا نه؛ یا `sahand-projects add-apps`. برنامه‌ها و ویرایش‌های موجود دست نمی‌خورند؛ فقط برنامه‌هایی که آیکون ندارند آیکون می‌گیرند و پوسته‌ی سایه و ایمپورترش از لیست برداشته می‌شوند.
Existing servers: menu 10 (Update) offers to add the new apps afterwards, or run `sahand-projects add-apps`. Apps already there, and your edits, stay as they are; apps without an icon get one, and the Saayeh theme and its importer are taken off the list.

---

## منوی SSH / SSH menu

`sp` یا `sahand-projects` را روی سرور اجرا کنید. بالای منو آدرس سایت (`http://IP:PORT` یا `https://DOMAIN:PORT`)، آدرس مدیریت و نام کاربری نوشته شده است.

Run `sp` (or `sahand-projects`). The header shows the site address (`http://IP:PORT`, or `https://DOMAIN:PORT` with SSL), the admin URL and the username.

| # | گزینه | Option |
|---|---|---|
| 1 | وضعیت | Status |
| 2 | تغییر پورت (آزاد بودن بررسی می‌شود) | Change port (checked to be free) |
| 3 | دامنه و SSL با Let's Encrypt | Domain + SSL (Let's Encrypt) |
| 4 | حذف SSL و برگشت به HTTP | Remove SSL, back to HTTP |
| 5 | دیدن / عوض کردن رمز مدیریت | Show / reset admin password |
| 6 | تغییر مسیر مخفی مدیریت | Change the secret admin path |
| 7 | دستور کپی روی سرور دیگر | Clone command for another server |
| 8 | ساخت بسته‌ی آفلاین | Export the offline bundle |
| 9 | راه‌اندازی دوباره | Restart |
| 10 | به‌روزرسانی (از گیت‌هاب، یا اگر در دسترس نیست از یک سرور دیگر) | Update (from GitHub, or from another server when GitHub is unreachable) |
| 11 | حذف کامل | Uninstall |

**SSL:** دامنه باید به سرور اشاره کند و پورت ۸۰ برای حدود یک دقیقه آزاد و از اینترنت در دسترس باشد (چالش HTTP-01). بعد از آن سایت روی **همان پورت انتخابی** با HTTPS کار می‌کند و درخواست‌های http روی آن پورت به https هدایت می‌شوند. گواهی ۳۰ روز قبل از انقضا خودکار تمدید می‌شود. اگر کار نکرد، هیچ چیزی عوض نمی‌شود و علت دقیق نمایش داده می‌شود.

**SSL:** the domain must point at the server and port 80 must be free and reachable for about a minute (HTTP-01). The site then serves HTTPS on **the same port you chose**; plain http requests on that port are redirected. The certificate renews itself 30 days before expiry. If issuing fails, nothing changes and the exact reason is shown.

Commands: `sahand-projects [menu|serve|init|info|import|add-apps|seed|bundle|update|uninstall|version]`.

---

## سایت / The site

- صفحه‌ی اصلی: معرفی کوتاه و کارت هر برنامه با آیکن، نسخه، پلتفرم‌ها و دکمه‌ی دانلود مستقیم (EXE، APK، Linux…).
- صفحه‌ی هر برنامه: تصاویر (با lightbox)، توضیح کامل (Markdown)، تغییرات، فایل‌ها با حجم و SHA-256، و برای برنامه‌های سروری جعبه‌ی دستور نصب با دکمه‌ی کپی.
- ۱۵ زبان با انتخابگر همیشه‌پیدا (انگلیسی پیش‌فرض؛ فارسی، عربی و اردو راست‌به‌چپ)؛ انتخاب در کوکی ذخیره می‌شود. متن‌های برنامه‌ها فارسی و انگلیسی وارد می‌شوند و زبان‌های دیگر متن انگلیسی را نشان می‌دهند. منوی SSH انگلیسی است. پوسته‌ی روشن و تاریک. فونت‌ها: Vazirmatn، Inter، Cormorant Garamond و JetBrains Mono (همه با مجوز OFL، داخل باینری).

- Home: a short hero, then a card per app with icon, version, platforms and direct download buttons.
- App page: screenshot gallery (lightbox), full description (Markdown), changelog, files with size and SHA-256, and for server apps an install box with copy buttons.
- 15 languages with an always-visible picker (English by default; Persian, Arabic and Urdu right-to-left), remembered in a cookie: English, فارسی, العربية, اردو, Türkçe, Türkmençe, Русский, Беларуская, 中文, 조선어, မြန်မာ, Tiếng Việt, Español, አማርኛ, ትግርኛ. App texts are entered in Persian and English; other languages show the English text. The SSH menu is English. light and dark. Fonts: Vazirmatn, Inter, Cormorant Garamond, JetBrains Mono (all SIL OFL, embedded).

### دستورهای نصب / Install commands

دستورها از آدرسی ساخته می‌شوند که بازدیدکننده با آن آمده (Host و `X-Forwarded-Proto`)، پس روی هر سرور و پشت هر پروکسی درست‌اند و هرگز به گیت‌هاب اشاره نمی‌کنند.

Commands are built from the address the visitor used (Host and `X-Forwarded-Proto`), so they are right on every server and behind any proxy, and never point to GitHub.

| Path | |
|---|---|
| `/i/<app>` | the app's installer; `{{BASE}}` → this site, `{{FILES}}` → `{{BASE}}/f/<app>` |
| `/f/<app>/<file>` | downloads (HTTP Range / resume supported) |
| `/i/sahand-projects` | installer that clones this server |
| `/dl/…` | binaries, `SHA256SUMS` and `content.tar.gz` for clones and updates |

XrayOne's page shows two steps: first `/i/xray-core` (installs Xray-core from this site in the layout of the official XTLS script, which XrayOne expects), then `/i/xray-one` (XrayOne's own `install.sh`, pointed at this site, checksum check kept).

Every other installer is the app's own script with a short shim at its top: `curl`, `wget` and `git clone` send each GitHub address (release assets, the releases API, raw files, the source) to this site instead, so the script itself runs unchanged. What lives outside GitHub (Docker for Smart Notes, Caddy for Sahand Tunnel) still needs its own source.

### مدیریت / Admin

آدرس: `http://HOST:PORT/<مسیر مخفی>/`. افزودن، ویرایش، حذف و جابه‌جایی برنامه‌ها، متن‌های دو زبانه، آپلود آیکن، تصویر و فایل‌های بزرگ (با نوار پیشرفت)، اسکریپت نصب و تنظیمات سایت. ورود با رمز (bcrypt)، کوکی نشست و قفل موقت بعد از ۵ تلاش اشتباه.

At `http://HOST:PORT/<secret path>/`: add, edit, delete and reorder apps, both-language texts, upload icons, screenshots and large files (with progress), installer templates and site settings. bcrypt login, signed session cookie, 10-minute lockout after 5 wrong tries.

---

## فایل‌ها / Files

| Path | |
|---|---|
| `/usr/local/bin/sahand-projects`, `/usr/local/bin/sp` | binary and menu shortcut |
| `/var/lib/sahand-projects/config.json` | port, admin path, login hash, SSL (root only) |
| `/var/lib/sahand-projects/content.json` | site settings and apps |
| `/var/lib/sahand-projects/files/<app>/` | downloads; `media/` holds icon and screenshots |
| `/var/lib/sahand-projects/bin/` | binaries for both arches (served to clones) |
| `/etc/systemd/system/sahand-projects.service` | service |

## Build

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o sahand-projects .
SP_DIR=./data ./sahand-projects seed ./data      # fetch starter apps from GitHub
SP_DIR=./data ./sahand-projects init --port 8080
SP_DIR=./data ./sahand-projects serve
```

Releases are built by GitHub Actions on `v*` tags: `sahand-projects-linux-amd64`, `sahand-projects-linux-arm64`, `install.sh`, `SHA256SUMS` and `sahand-projects-offline-bundle.tar.gz`.
