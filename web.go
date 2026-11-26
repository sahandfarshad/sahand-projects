package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

//go:embed install.sh
var installScript string

type Server struct {
	st       *Store
	tpl      map[string]*template.Template
	assetVer string
	limiter  *loginLimiter
	sums     sumCache
}

func NewServer(st *Store) (*Server, error) {
	s := &Server{st: st, tpl: map[string]*template.Template{}, limiter: newLoginLimiter()}
	h := sha256.New()
	for _, f := range []string{"web/static/site.css", "web/static/site.js", "web/static/admin.css", "web/static/admin.js"} {
		b, _ := webFS.ReadFile(f)
		h.Write(b)
	}
	s.assetVer = hex.EncodeToString(h.Sum(nil))[:10]
	for _, p := range []string{"home", "app", "notfound", "admin", "login"} {
		t, err := template.New("").Funcs(template.FuncMap{"inc": func(i int) int { return i + 1 }}).ParseFS(webFS, "web/templates/layout.html", "web/templates/"+p+".html")
		if err != nil {
			return nil, err
		}
		s.tpl[p] = t
	}
	return s, nil
}

// ---- request helpers ----

var hostRe = regexp.MustCompile(`^[A-Za-z0-9.\-]+(:[0-9]{1,5})?$|^\[[0-9A-Fa-f:.]+\](:[0-9]{1,5})?$`)

// baseURL is the portal address as the visitor reached it, so install
// commands are right on every server and behind any proxy.
func (s *Server) baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])); p == "http" || p == "https" {
		scheme = p
	}
	host := r.Host
	if xf := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); xf != "" {
		host = xf
	}
	if !hostRe.MatchString(host) {
		host = s.st.Cfg.PublicHost // Cfg only changes through the menu + restart
		if host == "" {
			host = "127.0.0.1"
		}
		host = fmt.Sprintf("%s:%d", host, s.st.Cfg.Port)
	}
	// drop default ports
	if (scheme == "http" && strings.HasSuffix(host, ":80")) || (scheme == "https" && strings.HasSuffix(host, ":443")) {
		host = host[:strings.LastIndex(host, ":")]
	}
	return scheme + "://" + host
}

func langOf(w http.ResponseWriter, r *http.Request) string {
	if q := r.URL.Query().Get("lang"); validLang(q) {
		http.SetCookie(w, &http.Cookie{Name: "lang", Value: q, Path: "/", MaxAge: 365 * 86400, SameSite: http.SameSiteLaxMode})
		return q
	}
	if c, err := r.Cookie("lang"); err == nil && validLang(c.Value) {
		return c.Value
	}
	return defaultLang
}

func themeOf(r *http.Request) string {
	if c, err := r.Cookie("theme"); err == nil && (c.Value == "dark" || c.Value == "light") {
		return c.Value
	}
	return ""
}

func secHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
}

func installCmd(base, slug string) string {
	return "bash <(curl -fsSL " + base + "/i/" + slug + ")"
}

// ---- view models ----

type fileView struct {
	Name, Label, Platform, Size, SHA, URL string
}

type installStep struct {
	Title, Cmd, Note string
}

type platView struct{ Key, Label string }

type appView struct {
	Slug, Name, Short, Version, Kind, KindLabel, Icon, Initial, Updated, UpdatedISO, Source, InstallNote string
	Desc, Changelog                                                                                      template.HTML
	Platforms                                                                                            []platView
	CardFiles, Files                                                                                     []fileView
	Screens                                                                                              []string
	Install                                                                                              []installStep
}

type pageData struct {
	Lang, Dir, Theme, Title, Desc, Base, AssetVer, Path, CloneCmd, Year string
	SiteName, Tagline, Owner, Intro, Ring                               string
	Links                                                               []platView
	Apps                                                                []*appView
	App                                                                 *appView
	AppCount                                                            string
	Admin                                                               map[string]any
}

func (p *pageData) T(key string) string { return T(p.Lang, key) }
func (p *pageData) Num(s string) string { return num(p.Lang, s) }
func (p *pageData) Tn(key string, n any) string {
	return strings.ReplaceAll(T(p.Lang, key), "{n}", num(p.Lang, fmt.Sprint(n)))
}
func (p *pageData) Langs() []langInfo            { return Langs }
func (p *pageData) LangName() string             { return langSet[p.Lang].Name }
func (p *pageData) AdminJSON() map[string]string { return adminStrings(p.Lang) }

func (s *Server) view(a *App, lang, base string, full bool) *appView {
	v := &appView{Slug: a.Slug, Name: a.Name.Get(lang), Short: a.Short.Get(lang), Version: a.Version, Kind: a.Kind,
		KindLabel: T(lang, "kind."+orStr(a.Kind, "app")), Source: a.Source, InstallNote: a.InstallNote.Get(lang)}
	if a.Updated != "" {
		v.Updated, v.UpdatedISO = prettyDate(lang, a.Updated), a.Updated
	}
	if a.Icon != "" {
		v.Icon = "/m/" + a.Slug + "/" + a.Icon
	}
	if r := []rune(strings.TrimSpace(a.Name.Get("en"))); len(r) > 0 {
		v.Initial = strings.ToUpper(string(r[0]))
	}
	for _, p := range platformsOf(a) {
		v.Platforms = append(v.Platforms, platView{p, T(lang, "p."+p)})
	}
	for _, f := range a.Files {
		fv := fileView{Name: f.Name, Label: f.Label.Get(lang), Platform: f.Platform, Size: sizeFor(lang, f.Size), SHA: f.SHA256,
			URL: "/f/" + a.Slug + "/" + pathEscape(f.Name)}
		if fv.Label == "" {
			fv.Label = f.Name
		}
		v.Files = append(v.Files, fv)
		if f.OnCard {
			v.CardFiles = append(v.CardFiles, fv)
		}
	}
	if len(v.CardFiles) == 0 && len(v.Files) <= 3 {
		v.CardFiles = v.Files
	}
	if a.Installer != "" {
		for _, req := range a.Requires {
			if ra := s.st.App(req); ra != nil && ra.Installer != "" {
				v.Install = append(v.Install, installStep{Title: ra.Name.Get(lang), Cmd: installCmd(base, req), Note: ra.InstallNote.Get(lang)})
			}
		}
		v.Install = append(v.Install, installStep{Title: v.Name, Cmd: installCmd(base, a.Slug), Note: v.InstallNote})
	}
	if full {
		v.Desc = Markdown(a.Description.Get(lang))
		v.Changelog = Markdown(a.Changelog.Get(lang))
		for _, sc := range a.Screenshots {
			v.Screens = append(v.Screens, "/m/"+a.Slug+"/"+pathEscape(sc))
		}
	}
	return v
}

func pathEscape(n string) string {
	return strings.ReplaceAll(template.URLQueryEscaper(n), "+", "%20")
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) *pageData {
	lang := langOf(w, r)
	site := s.st.C.Site
	p := &pageData{Lang: lang, Dir: "ltr", Theme: themeOf(r), Base: s.baseURL(r), AssetVer: s.assetVer, Path: r.URL.Path,
		SiteName: site.Name.Get(lang), Tagline: site.Tagline.Get(lang), Owner: site.Owner.Get(lang), Intro: site.Intro.Get(lang),
		Year: num(lang, fmt.Sprint(time.Now().Year()))}
	if isRTL(lang) {
		p.Dir = "rtl"
	}
	p.CloneCmd = installCmd(p.Base, "sahand-projects")
	p.Ring = strings.ToUpper(site.Name.Get("en") + " · Offline · Self-hosted · ")
	for _, l := range site.Links {
		p.Links = append(p.Links, platView{l.URL, l.Label.Get(lang)})
	}
	p.Title, p.Desc = p.SiteName, p.Tagline
	return p
}

func (s *Server) render(w http.ResponseWriter, name string, status int, p *pageData) {
	secHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	if err := s.tpl[name].ExecuteTemplate(w, "layout", p); err != nil {
		log.Printf("template %s: %v", name, err)
	}
}

// ---- routes ----

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	fileSrv := http.FileServer(http.FS(static))
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fileSrv.ServeHTTP(w, r)
	})
	mux.HandleFunc("/favicon.svg", s.favicon)
	mux.HandleFunc("/favicon.ico", s.favicon)
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "User-agent: *\nDisallow: /f/\nDisallow: /dl/\n")
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("/app/", s.handleApp)
	mux.HandleFunc("/i/", s.handleInstaller)
	mux.HandleFunc("/f/", s.handleFile("files"))
	mux.HandleFunc("/m/", s.handleFile("media"))
	mux.HandleFunc("/dl/", s.handleDL)
	mux.HandleFunc("/", s.handleRoot)
	return s.logMW(mux)
}

func (s *Server) logMW(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				log.Printf("panic %s: %v", r.URL.Path, e)
				http.Error(w, "internal error", 500)
			}
		}()
		h.ServeHTTP(w, r)
	})
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	s.st.mu.RLock()
	admin := s.st.Cfg.AdminPath
	s.st.mu.RUnlock()
	if admin != "" && (r.URL.Path == strings.TrimSuffix(admin, "/") || strings.HasPrefix(r.URL.Path, admin)) {
		s.handleAdmin(w, r)
		return
	}
	s.st.mu.RLock()
	defer s.st.mu.RUnlock()
	if r.URL.Path != "/" {
		s.notFound(w, r)
		return
	}
	p := s.page(w, r)
	for _, a := range s.st.visibleApps() {
		p.Apps = append(p.Apps, s.view(a, p.Lang, p.Base, false))
	}
	p.AppCount = num(p.Lang, fmt.Sprintf("%02d", len(p.Apps)))
	s.render(w, "home", 200, p)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	p.Title = T(p.Lang, "notFound")
	s.render(w, "notfound", 404, p)
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	s.st.mu.RLock()
	defer s.st.mu.RUnlock()
	slug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/app/"), "/")
	a := s.st.App(slug)
	if a == nil {
		s.notFound(w, r)
		return
	}
	p := s.page(w, r)
	p.App = s.view(a, p.Lang, p.Base, true)
	p.Title = p.App.Name + " — " + p.SiteName
	p.Desc = p.App.Short
	s.render(w, "app", 200, p)
}

// GET /i/<slug>: the app's installer with {{BASE}} set to this portal.
func (s *Server) handleInstaller(w http.ResponseWriter, r *http.Request) {
	slug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/i/"), "/")
	base := s.baseURL(r)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if slug == "sahand-projects" {
		io.WriteString(w, strings.ReplaceAll(installScript, "__SRC_BASE__", base))
		return
	}
	s.st.mu.RLock()
	a := s.st.App(slug)
	tplStr := ""
	if a != nil {
		tplStr = a.Installer
	}
	s.st.mu.RUnlock()
	if tplStr == "" {
		w.WriteHeader(404)
		fmt.Fprintf(w, "#!/bin/sh\necho 'No installer for %q on this server.' >&2\nexit 1\n", slug)
		return
	}
	out := strings.ReplaceAll(tplStr, "{{FILES}}", base+"/f/"+slug)
	out = strings.ReplaceAll(out, "{{BASE}}", base)
	out = strings.ReplaceAll(out, "\r\n", "\n")
	io.WriteString(w, out)
}

// /f/<slug>/<name> (downloads) and /m/<slug>/<name> (icon, screenshots).
func (s *Server) handleFile(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/"+kind[:1]+"/")
		slug, name, ok := strings.Cut(rest, "/")
		if !ok || !slugRe.MatchString(slug) || name == "" || safeName(name) != name {
			http.NotFound(w, r)
			return
		}
		dir := s.st.AppDir(slug)
		if kind == "media" {
			dir = s.st.MediaDir(slug)
		}
		p := filepath.Join(dir, name)
		f, err := os.Open(p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil || fi.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if kind == "files" {
			w.Header().Set("Cache-Control", "public, max-age=300")
			ext := strings.ToLower(path.Ext(name))
			if ext == ".apk" {
				w.Header().Set("Content-Type", "application/vnd.android.package-archive")
			} else if ext == "" || ext == ".exe" {
				w.Header().Set("Content-Type", "application/octet-stream")
			}
			if name != "SHA256SUMS" {
				w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
			}
		} else {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			if strings.HasSuffix(strings.ToLower(name), ".svg") {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
			}
		}
		http.ServeContent(w, r, name, fi.ModTime(), f)
	}
}

func (s *Server) favicon(w http.ResponseWriter, r *http.Request) {
	b, _ := webFS.ReadFile("web/static/favicon.svg")
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(b)
}

// ---- clone endpoints: binaries, checksums and the whole content ----

type sumCache struct {
	mu   sync.Mutex
	keys map[string]string // path|mtime|size -> sha
}

func (c *sumCache) sum(p string) (string, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	k := fmt.Sprintf("%s|%d|%d", p, fi.ModTime().UnixNano(), fi.Size())
	c.mu.Lock()
	if c.keys == nil {
		c.keys = map[string]string{}
	}
	if v, ok := c.keys[k]; ok {
		c.mu.Unlock()
		return v, nil
	}
	c.mu.Unlock()
	v, err := fileSHA256(p)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.keys[k] = v
	c.mu.Unlock()
	return v, nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// selfBinary finds the sahand-projects binary for an arch: bin/ in the data
// dir first (bundles keep both), else the running executable.
func selfBinary(dir, arch string) string {
	p := filepath.Join(dir, "bin", "sahand-projects-linux-"+arch)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if arch == runtime.GOARCH && runtime.GOOS == "linux" {
		if exe, err := os.Executable(); err == nil {
			return exe
		}
	}
	return ""
}

func (s *Server) handleDL(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/dl/")
	switch {
	case name == "SHA256SUMS":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		for _, arch := range []string{"amd64", "arm64"} {
			if p := selfBinary(s.st.Dir, arch); p != "" {
				if sum, err := s.sums.sum(p); err == nil {
					fmt.Fprintf(w, "%s  sahand-projects-linux-%s\n", sum, arch)
				}
			}
		}
	case name == "sahand-projects-linux-amd64" || name == "sahand-projects-linux-arm64":
		p := selfBinary(s.st.Dir, strings.TrimPrefix(name, "sahand-projects-linux-"))
		if p == "" {
			http.Error(w, "this server does not have that architecture", 404)
			return
		}
		f, err := os.Open(p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, _ := f.Stat()
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, name, fi.ModTime(), f)
	case name == "content.tar.gz":
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Cache-Control", "no-store")
		if err := writeContentTar(w, s.st, ""); err != nil {
			log.Printf("content.tar.gz: %v", err)
		}
	default:
		http.NotFound(w, r)
	}
}

// writeContentTar streams content.json + files/ as a tar.gz, each entry
// under prefix (e.g. "content/").
func writeContentTar(w io.Writer, st *Store, prefix string) error {
	gz, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	if err := addContentToTar(tw, st, prefix); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func addContentToTar(tw *tar.Writer, st *Store, prefix string) error {
	st.mu.RLock()
	cj, _ := jsonIndent(st.C)
	st.mu.RUnlock()
	if err := tw.WriteHeader(&tar.Header{Name: prefix + "content.json", Mode: 0o644, Size: int64(len(cj)), ModTime: time.Now()}); err != nil {
		return err
	}
	if _, err := tw.Write(cj); err != nil {
		return err
	}
	root := filepath.Join(st.Dir, "files")
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(st.Dir, p)
		if d.IsDir() || strings.HasSuffix(p, ".tmp") || strings.Contains(p, ".upload-") {
			return nil
		}
		return addFileToTar(tw, p, prefix+filepath.ToSlash(rel), 0o644)
	})
}

func addFileToTar(tw *tar.Writer, p, name string, mode int64) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}
