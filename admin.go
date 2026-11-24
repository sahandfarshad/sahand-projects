package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ---- login rate limiting: 5 failures per IP -> 10 minute lockout ----

type loginLimiter struct {
	mu   sync.Mutex
	fail map[string][]time.Time
}

func newLoginLimiter() *loginLimiter { return &loginLimiter{fail: map[string][]time.Time{}} }

const (
	maxFails   = 5
	failWindow = 10 * time.Minute
)

func (l *loginLimiter) blocked(ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-failWindow)
	var keep []time.Time
	for _, t := range l.fail[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.fail[ip] = keep
	if len(keep) >= maxFails {
		return time.Until(keep[0].Add(failWindow)).Round(time.Second)
	}
	return 0
}

func (l *loginLimiter) failed(ip string) {
	l.mu.Lock()
	l.fail[ip] = append(l.fail[ip], time.Now())
	l.mu.Unlock()
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	delete(l.fail, ip)
	l.mu.Unlock()
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// ---- sessions: HMAC-signed cookie, invalidated by a password change ----

const sessionCookie = "sp_session"

func (s *Server) sign(user string, exp int64) string {
	m := hmac.New(sha256.New, []byte(s.st.Cfg.Secret))
	fmt.Fprintf(m, "%s|%d|%s", user, exp, s.st.Cfg.PassHash)
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Server) newSession(w http.ResponseWriter, r *http.Request) {
	s.st.mu.RLock()
	exp := time.Now().Add(7 * 24 * time.Hour).Unix()
	v := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d|%s", exp, s.sign(s.st.Cfg.User, exp))))
	path := s.st.Cfg.AdminPath
	s.st.mu.RUnlock()
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: v, Path: path, HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil, Expires: time.Unix(exp, 0)})
}

func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return false
	}
	es, sig, ok := strings.Cut(string(raw), "|")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(es, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	s.st.mu.RLock()
	want := s.sign(s.st.Cfg.User, exp)
	s.st.mu.RUnlock()
	return hmac.Equal([]byte(sig), []byte(want))
}

// ---- admin routes ----

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	s.st.mu.RLock()
	base := s.st.Cfg.AdminPath
	s.st.mu.RUnlock()
	if r.URL.Path == strings.TrimSuffix(base, "/") {
		http.Redirect(w, r, base, http.StatusFound)
		return
	}
	sub := strings.TrimPrefix(r.URL.Path, base)
	secHeaders(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	switch {
	case sub == "login" && r.Method == http.MethodPost:
		s.adminLogin(w, r, base)
		return
	case sub == "logout":
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: base, MaxAge: -1})
		http.Redirect(w, r, base, http.StatusFound)
		return
	}
	if !s.authed(r) {
		if strings.HasPrefix(sub, "api/") {
			jsonErr(w, 401, "unauthorized")
			return
		}
		p := s.page(w, r)
		p.Title = "Sign in"
		p.Admin = map[string]any{"Path": base, "Err": r.URL.Query().Get("e"), "Wait": r.URL.Query().Get("w")}
		s.render(w, "login", 200, p)
		return
	}
	if strings.HasPrefix(sub, "api/") {
		// CSRF: a custom header cannot be sent cross-site without CORS.
		if r.Header.Get("X-SP") != "1" {
			jsonErr(w, 403, "missing X-SP header")
			return
		}
		s.adminAPI(w, r, strings.TrimPrefix(sub, "api/"))
		return
	}
	if sub != "" {
		http.NotFound(w, r)
		return
	}
	p := s.page(w, r)
	p.Title = "Admin — " + p.SiteName
	p.Admin = map[string]any{"Path": base}
	s.render(w, "admin", 200, p)
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request, base string) {
	ip := clientIP(r)
	if d := s.limiter.blocked(ip); d > 0 {
		http.Redirect(w, r, base+"?e=locked&w="+strconv.Itoa(int((d+time.Minute-time.Second).Minutes())), http.StatusSeeOther)
		return
	}
	_ = r.ParseForm()
	user, pass := r.PostFormValue("user"), r.PostFormValue("pass")
	s.st.mu.RLock()
	okUser := hmac.Equal([]byte(user), []byte(s.st.Cfg.User))
	hash := s.st.Cfg.PassHash
	s.st.mu.RUnlock()
	okPass := bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass)) == nil
	if !okUser || !okPass {
		s.limiter.failed(ip)
		log.Printf("admin login failed from %s", ip)
		http.Redirect(w, r, base+"?e=bad", http.StatusSeeOther)
		return
	}
	s.limiter.reset(ip)
	s.newSession(w, r)
	http.Redirect(w, r, base, http.StatusSeeOther)
}

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	jsonOut(w, code, map[string]string{"error": msg})
}

func jsonIndent(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }

func (s *Server) state() map[string]any {
	return map[string]any{"site": s.st.C.Site, "apps": s.st.C.Apps, "version": version, "user": s.st.Cfg.User}
}

func (s *Server) adminAPI(w http.ResponseWriter, r *http.Request, p string) {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	switch {
	case p == "state" && r.Method == http.MethodGet:
		s.st.mu.RLock()
		defer s.st.mu.RUnlock()
		jsonOut(w, 200, s.state())

	case p == "site" && r.Method == http.MethodPut:
		var site Site
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&site); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		s.st.C.Site = site
		s.saveOut(w)

	case p == "order" && r.Method == http.MethodPost:
		var slugs []string
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&slugs); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		var out []*App
		seen := map[string]bool{}
		for _, sl := range slugs {
			if a := s.st.App(sl); a != nil && !seen[sl] {
				out, seen[sl] = append(out, a), true
			}
		}
		for _, a := range s.st.C.Apps {
			if !seen[a.Slug] {
				out = append(out, a)
			}
		}
		s.st.C.Apps = out
		s.saveOut(w)

	case p == "password" && r.Method == http.MethodPost:
		var b struct{ Old, New, User string }
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&b); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		if bcrypt.CompareHashAndPassword([]byte(s.st.Cfg.PassHash), []byte(b.Old)) != nil {
			jsonErr(w, 403, "current password is wrong")
			return
		}
		if len(b.New) < 8 {
			jsonErr(w, 400, "new password must be at least 8 characters")
			return
		}
		h, _ := bcrypt.GenerateFromPassword([]byte(b.New), bcrypt.DefaultCost)
		s.st.Cfg.PassHash = string(h)
		if u := strings.TrimSpace(b.User); u != "" {
			s.st.Cfg.User = u
		}
		if err := s.st.SaveCfg(); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		writePlainPass(s.st.Dir, "") // the generated one is no longer valid
		jsonOut(w, 200, map[string]bool{"ok": true})

	case p == "apps" && r.Method == http.MethodPost:
		var a App
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&a); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		a.Slug = strings.ToLower(strings.TrimSpace(a.Slug))
		if !validSlug(a.Slug) {
			jsonErr(w, 400, "slug: use a-z, 0-9 and -")
			return
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		if s.st.App(a.Slug) != nil {
			jsonErr(w, 409, "an app with this slug already exists")
			return
		}
		a.Files, a.Screenshots, a.Icon = []File{}, []string{}, ""
		if a.Kind == "" {
			a.Kind = "app"
		}
		a.Updated = today()
		_ = os.MkdirAll(s.st.MediaDir(a.Slug), 0o755)
		s.st.C.Apps = append(s.st.C.Apps, &a)
		s.saveOut(w)

	case len(parts) == 2 && parts[0] == "apps" && r.Method == http.MethodPut:
		var in App
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&in); err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		a := s.st.App(parts[1])
		if a == nil {
			jsonErr(w, 404, "no such app")
			return
		}
		a.Name, a.Short, a.Description, a.Changelog, a.InstallNote = in.Name, in.Short, in.Description, in.Changelog, in.InstallNote
		a.Version, a.Kind, a.Installer, a.Hidden, a.Source = strings.TrimSpace(in.Version), in.Kind, in.Installer, in.Hidden, strings.TrimSpace(in.Source)
		a.Updated = orStr(strings.TrimSpace(in.Updated), today())
		a.Requires = nil
		for _, rq := range in.Requires {
			if rq != a.Slug && s.st.App(rq) != nil {
				a.Requires = append(a.Requires, rq)
			}
		}
		// files: metadata only (labels, platform, card), order as given; size/hash stay server-side
		byName := map[string]File{}
		for _, f := range a.Files {
			byName[f.Name] = f
		}
		var files []File
		for _, f := range in.Files {
			if old, ok := byName[f.Name]; ok {
				old.Label, old.Platform, old.Arch, old.OnCard = f.Label, f.Platform, f.Arch, f.OnCard
				files = append(files, old)
				delete(byName, f.Name)
			}
		}
		for _, f := range a.Files {
			if _, left := byName[f.Name]; left {
				files = append(files, f)
			}
		}
		a.Files = files
		// screenshots: reorder only
		have := map[string]bool{}
		for _, sc := range a.Screenshots {
			have[sc] = true
		}
		var shots []string
		for _, sc := range in.Screenshots {
			if have[sc] {
				shots, have[sc] = append(shots, sc), false
			}
		}
		for _, sc := range a.Screenshots {
			if have[sc] {
				shots = append(shots, sc)
			}
		}
		a.Screenshots = shots
		s.saveOut(w)

	case len(parts) == 2 && parts[0] == "apps" && r.Method == http.MethodDelete:
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		slug := parts[1]
		var out []*App
		for _, a := range s.st.C.Apps {
			if a.Slug != slug {
				out = append(out, a)
			} else if validSlug(slug) {
				_ = os.RemoveAll(s.st.AppDir(slug))
			}
		}
		if out == nil {
			out = []*App{}
		}
		s.st.C.Apps = out
		s.saveOut(w)

	case len(parts) == 3 && parts[0] == "apps" && parts[2] == "upload" && r.Method == http.MethodPut:
		s.upload(w, r, parts[1])

	case len(parts) == 3 && parts[0] == "apps" && parts[2] == "file" && r.Method == http.MethodDelete:
		s.removeFile(w, r, parts[1])

	default:
		jsonErr(w, 404, "unknown endpoint")
	}
}

func (s *Server) saveOut(w http.ResponseWriter) {
	if err := s.st.SaveContent(); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOut(w, 200, s.state())
}

var imageExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".svg": true, ".avif": true}

// PUT api/apps/<slug>/upload?kind=file|icon|shot&name=<file name>
// The raw body is streamed to disk (no size limit, no memory buffering) and
// hashed on the way.
func (s *Server) upload(w http.ResponseWriter, r *http.Request, slug string) {
	kind := r.URL.Query().Get("kind")
	name := safeName(r.URL.Query().Get("name"))
	if name == "" || (kind != "file" && kind != "icon" && kind != "shot") {
		jsonErr(w, 400, "bad kind or name")
		return
	}
	s.st.mu.RLock()
	exists := s.st.App(slug) != nil
	s.st.mu.RUnlock()
	if !exists {
		jsonErr(w, 404, "no such app")
		return
	}
	dir := s.st.AppDir(slug)
	if kind != "file" {
		if !imageExt[strings.ToLower(filepath.Ext(name))] {
			jsonErr(w, 400, "images only: png, jpg, webp, gif, svg, avif")
			return
		}
		dir = s.st.MediaDir(slug)
		if kind == "icon" {
			name = "icon" + strings.ToLower(filepath.Ext(name))
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), r.Body)
	tmp.Close()
	if err != nil {
		os.Remove(tmp.Name())
		jsonErr(w, 400, "upload interrupted: "+err.Error())
		return
	}
	if n == 0 {
		os.Remove(tmp.Name())
		jsonErr(w, 400, "empty file")
		return
	}
	_ = os.Chmod(tmp.Name(), 0o644)
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		os.Remove(tmp.Name())
		jsonErr(w, 500, err.Error())
		return
	}
	sum := hex.EncodeToString(h.Sum(nil))
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.st.App(slug)
	if a == nil {
		jsonErr(w, 404, "no such app")
		return
	}
	switch kind {
	case "icon":
		if a.Icon != "" && a.Icon != name {
			os.Remove(filepath.Join(dir, a.Icon))
		}
		a.Icon = name
	case "shot":
		found := false
		for _, sc := range a.Screenshots {
			found = found || sc == name
		}
		if !found {
			a.Screenshots = append(a.Screenshots, name)
		}
	case "file":
		f := File{Name: name, Size: n, SHA256: sum, Platform: guessPlatform(name), OnCard: true}
		f.Arch = guessArch(name)
		f.Label = defaultLabel(f.Platform, f.Arch, name)
		replaced := false
		for i := range a.Files {
			if a.Files[i].Name == name {
				a.Files[i].Size, a.Files[i].SHA256 = n, sum
				replaced = true
			}
		}
		if !replaced {
			a.Files = append(a.Files, f)
		}
		a.Updated = today()
	}
	s.saveOut(w)
}

func (s *Server) removeFile(w http.ResponseWriter, r *http.Request, slug string) {
	kind := r.URL.Query().Get("kind")
	name := safeName(r.URL.Query().Get("name"))
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.st.App(slug)
	if a == nil || name == "" {
		jsonErr(w, 404, "not found")
		return
	}
	switch kind {
	case "file":
		var keep []File
		for _, f := range a.Files {
			if f.Name != name {
				keep = append(keep, f)
			}
		}
		a.Files = keep
		os.Remove(filepath.Join(s.st.AppDir(slug), name))
	case "shot":
		var keep []string
		for _, sc := range a.Screenshots {
			if sc != name {
				keep = append(keep, sc)
			}
		}
		a.Screenshots = keep
		os.Remove(filepath.Join(s.st.MediaDir(slug), name))
	case "icon":
		if a.Icon != "" {
			os.Remove(filepath.Join(s.st.MediaDir(slug), a.Icon))
		}
		a.Icon = ""
	default:
		jsonErr(w, 400, errors.New("bad kind").Error())
		return
	}
	if a.Files == nil {
		a.Files = []File{}
	}
	if a.Screenshots == nil {
		a.Screenshots = []string{}
	}
	s.saveOut(w)
}

func guessPlatform(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".apk") || strings.HasSuffix(n, ".aab") || strings.Contains(n, "android"):
		return "android"
	case strings.HasSuffix(n, ".exe") || strings.HasSuffix(n, ".msi") || strings.Contains(n, "windows") || strings.Contains(n, "win64"):
		return "windows"
	case strings.HasSuffix(n, ".dmg") || strings.Contains(n, "darwin") || strings.Contains(n, "macos"):
		return "macos"
	case strings.HasSuffix(n, ".ipa"):
		return "ios"
	case strings.Contains(n, "linux") || strings.HasSuffix(n, ".deb") || strings.HasSuffix(n, ".rpm") || strings.HasSuffix(n, ".appimage"):
		return "linux"
	}
	return "other"
}

func guessArch(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "arm64") || strings.Contains(n, "aarch64") || strings.Contains(n, "arm64-v8a"):
		return "arm64"
	case strings.Contains(n, "amd64") || strings.Contains(n, "x64") || strings.Contains(n, "x86_64") || strings.Contains(n, "linux-64"):
		return "x64"
	}
	return ""
}

func defaultLabel(platform, arch, name string) L {
	if platform == "other" {
		return L{name, name}
	}
	l := L{T("fa", "p."+platform), T("en", "p."+platform)}
	if arch != "" {
		l.Fa += " " + arch
		l.En += " " + arch
	}
	return l
}
