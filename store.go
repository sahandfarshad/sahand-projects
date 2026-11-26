package main

// Data layout (default /var/lib/sahand-projects, override with SP_DIR):
//
//	config.json   server settings: port, admin path, login hash, SSL (private)
//	content.json  site settings + apps (public, travels in bundles/clones)
//	files/<slug>/ downloadable files of an app (served at /f/<slug>/<name>)
//	files/<slug>/media/ icon + screenshots (served at /m/<slug>/<name>)
//	bin/          sahand-projects binaries for both arches (served for clones)
//	certs/        Let's Encrypt certificates

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type L struct {
	Fa string `json:"fa"`
	En string `json:"en"`
}

func (l L) Get(lang string) string {
	// content is written in Persian and English; every other language shows English
	if lang == "fa" {
		if l.Fa != "" {
			return l.Fa
		}
		return l.En
	}
	if l.En != "" {
		return l.En
	}
	return l.Fa
}

type File struct {
	Name     string `json:"name"`     // file name on disk
	Label    L      `json:"label"`    // e.g. "Windows (x64)"
	Platform string `json:"platform"` // windows | android | linux | macos | ios | web | other
	Arch     string `json:"arch,omitempty"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	OnCard   bool   `json:"onCard"` // show as a direct button on the home card
}

type App struct {
	Slug        string   `json:"slug"`
	Name        L        `json:"name"`
	Short       L        `json:"short"`       // one line
	Description L        `json:"description"` // markdown
	Changelog   L        `json:"changelog"`   // markdown
	Version     string   `json:"version"`
	Kind        string   `json:"kind"` // app | server | tool
	Icon        string   `json:"icon,omitempty"`
	Screenshots []string `json:"screenshots"`
	Files       []File   `json:"files"`
	Installer   string   `json:"installer,omitempty"` // shell template; {{BASE}} = portal URL, {{FILES}} = BASE/f/<slug>
	InstallNote L        `json:"installNote"`
	Requires    []string `json:"requires,omitempty"` // slugs whose install commands come first
	Source      string   `json:"source,omitempty"`   // e.g. GitHub URL (shown as text, never as a download)
	Hidden      bool     `json:"hidden"`
	Updated     string   `json:"updated,omitempty"` // YYYY-MM-DD
}

type Link struct {
	Label L      `json:"label"`
	URL   string `json:"url"`
}

type Site struct {
	Name    L      `json:"name"`
	Tagline L      `json:"tagline"`
	Owner   L      `json:"owner"`
	Intro   L      `json:"intro"`
	Links   []Link `json:"links"`
}

type Content struct {
	Site Site   `json:"site"`
	Apps []*App `json:"apps"`
}

type Config struct {
	Port       int    `json:"port"`
	AdminPath  string `json:"adminPath"` // "/xxxx/"
	User       string `json:"user"`
	PassHash   string `json:"passHash"`
	Secret     string `json:"secret"` // HMAC key for sessions
	PublicHost string `json:"publicHost"`
	Domain     string `json:"domain,omitempty"`
	AcmeEmail  string `json:"acmeEmail,omitempty"`
	CertFile   string `json:"certFile,omitempty"`
	KeyFile    string `json:"keyFile,omitempty"`
}

func (c *Config) TLS() bool { return c.CertFile != "" && c.KeyFile != "" }

type Store struct {
	Dir string
	mu  sync.RWMutex
	Cfg Config
	C   Content
}

func defaultContent() Content {
	return Content{Site: Site{
		Name:    L{"پروژه‌های سهند", "Sahand's Projects"},
		Tagline: L{"نرم‌افزارهایی ساده، سبک و همیشه در دسترس", "Quiet, lightweight software — always within reach"},
		Owner:   L{"سهند فرشاد", "Sahand Farshad"},
		Intro: L{"همه‌ی برنامه‌ها مستقیم از همین سرور دانلود می‌شوند؛ حتی وقتی اینترنت بین‌الملل قطع است.",
			"Every download is served straight from this server — it keeps working even when the international internet does not."},
		Links: []Link{{L{"گیت‌هاب", "GitHub"}, "https://github.com/sahandfarshad"}},
	}, Apps: []*App{}}
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{Dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		if err := json.Unmarshal(b, &s.Cfg); err != nil {
			return nil, errors.New("config.json: " + err.Error())
		}
	}
	s.C = defaultContent()
	if b, err := os.ReadFile(filepath.Join(dir, "content.json")); err == nil {
		var c Content
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, errors.New("content.json: " + err.Error())
		}
		s.C = c
	}
	if s.C.Apps == nil {
		s.C.Apps = []*App{}
	}
	return s, nil
}

func writeAtomic(p string, data []byte, perm os.FileMode) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (s *Store) SaveCfg() error {
	b, _ := json.MarshalIndent(s.Cfg, "", "  ")
	return writeAtomic(filepath.Join(s.Dir, "config.json"), b, 0o600)
}

// SaveContent must be called with s.mu held (write) or from single-threaded code.
func (s *Store) SaveContent() error {
	b, _ := json.MarshalIndent(s.C, "", "  ")
	return writeAtomic(filepath.Join(s.Dir, "content.json"), b, 0o644)
}

func (s *Store) App(slug string) *App {
	for _, a := range s.C.Apps {
		if a.Slug == slug {
			return a
		}
	}
	return nil
}

func (s *Store) AppDir(slug string) string   { return filepath.Join(s.Dir, "files", slug) }
func (s *Store) MediaDir(slug string) string { return filepath.Join(s.Dir, "files", slug, "media") }

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func validSlug(s string) bool { return slugRe.MatchString(s) && s != "sahand-projects" }

// safeName keeps a file name to one path element with no surprises.
func safeName(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '"' || r == '<' || r == '>' {
			return -1
		}
		return r
	}, n)
	n = strings.TrimSpace(n)
	if n == "." || n == ".." || n == "media" || strings.HasPrefix(n, ".") {
		return ""
	}
	return n
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func today() string { return time.Now().Format("2006-01-02") }

// sortedApps returns apps in stored order (order is the slice order).
func (s *Store) visibleApps() []*App {
	out := []*App{}
	for _, a := range s.C.Apps {
		if !a.Hidden {
			out = append(out, a)
		}
	}
	return out
}

func platformsOf(a *App) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, f := range a.Files {
		p := f.Platform
		if p == "" || p == "other" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	order := map[string]int{"windows": 0, "android": 1, "linux": 2, "macos": 3, "ios": 4, "web": 5}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i]] < order[out[j]] })
	return out
}
