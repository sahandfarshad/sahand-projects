package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const bundleName = "sahand-projects-offline-bundle.tar.gz"

// exportBundle writes the offline bundle: both binaries (when available),
// install.sh, SHA256SUMS and all content, under one "sahand-projects/" dir.
func exportBundle(dir, out string) (string, error) {
	st, err := OpenStore(dir)
	if err != nil {
		return "", err
	}
	if out == "" {
		out = "/root/" + bundleName
		if f, err := os.OpenFile(out+".probe", os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
			wd, _ := os.Getwd()
			out = filepath.Join(wd, bundleName)
		} else {
			f.Close()
			os.Remove(out + ".probe")
		}
	}
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	gz, _ := gzip.NewWriterLevel(f, gzip.DefaultCompression)
	tw := tar.NewWriter(gz)
	const pre = "sahand-projects/"
	var sums strings.Builder
	var sc sumCache
	for _, arch := range []string{"amd64", "arm64"} {
		p := selfBinary(dir, arch)
		if p == "" {
			continue
		}
		name := "sahand-projects-linux-" + arch
		if err := addFileToTar(tw, p, pre+name, 0o755); err != nil {
			f.Close()
			return "", err
		}
		s, _ := sc.sum(p)
		fmt.Fprintf(&sums, "%s  %s\n", s, name)
	}
	add := func(name string, data []byte, mode int64) error {
		if err := tw.WriteHeader(&tar.Header{Name: pre + name, Mode: mode, Size: int64(len(data)), ModTime: time.Now()}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	readme := "Sahand's Projects — offline bundle\n\n  tar xzf " + bundleName + "\n  bash sahand-projects/install.sh\n\nNo internet is needed. The installer asks for a port and then opens the menu (sp).\n"
	for _, e := range []struct {
		n    string
		d    []byte
		mode int64
	}{{"install.sh", []byte(installScript), 0o755}, {"SHA256SUMS", []byte(sums.String()), 0o644}, {"README.txt", []byte(readme), 0o644}} {
		if err := add(e.n, e.d, e.mode); err != nil {
			f.Close()
			return "", err
		}
	}
	if err := addContentToTar(tw, st, pre+"content/"); err != nil {
		f.Close()
		return "", err
	}
	if err := tw.Close(); err != nil {
		return "", err
	}
	if err := gz.Close(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return out, os.Rename(tmp, out)
}

// importContent replaces this server's content (content.json + files/) with
// the content from a tar.gz, a directory, or another server's URL.
func importContent(dir, src string) error {
	stage, c, cj, err := stageContent(dir, src)
	if stage != "" {
		defer os.RemoveAll(stage)
	}
	if err != nil {
		return err
	}
	old := filepath.Join(dir, "files.old")
	os.RemoveAll(old)
	_ = os.Rename(filepath.Join(dir, "files"), old)
	if err := os.Rename(filepath.Join(stage, "files"), filepath.Join(dir, "files")); err != nil {
		_ = os.Rename(old, filepath.Join(dir, "files"))
		return err
	}
	if err := writeAtomic(filepath.Join(dir, "content.json"), cj, 0o644); err != nil {
		return err
	}
	os.RemoveAll(old)
	fmt.Printf("  %d apps imported.\n", len(c.Apps))
	return nil
}

// retiredApps were shipped by an earlier bundle and taken off the list later;
// add-apps removes them, but only the copies the bundle put there.
var retiredApps = map[string]string{
	"saayeh-theme":         "github.com/sahandfarshad/saayeh-theme",
	"saayeh-demo-importer": "github.com/sahandfarshad/saayeh-demo-importer",
}

// addNewApps copies in only the apps this server does not have yet; apps
// already here, and every edit made to them, stay as they are. It also gives
// an existing app the bundle's icon when the app has none yet, and removes
// retired apps. It returns how many changes it made.
func addNewApps(dir, src string) (int, error) {
	stage, c, _, err := stageContent(dir, src)
	if stage != "" {
		defer os.RemoveAll(stage)
	}
	if err != nil {
		return 0, err
	}
	st, err := OpenStore(dir)
	if err != nil {
		return 0, err
	}
	changed := 0
	kept := st.C.Apps[:0]
	for _, a := range st.C.Apps {
		if src, ok := retiredApps[a.Slug]; ok && a.Source == src {
			os.RemoveAll(st.AppDir(a.Slug))
			changed++
			fmt.Println("  - " + a.Name.Get("en") + " (no longer listed)")
			continue
		}
		kept = append(kept, a)
	}
	st.C.Apps = kept
	have := map[string]*App{}
	for _, a := range st.C.Apps {
		have[a.Slug] = a
	}
	for _, a := range c.Apps {
		if !slugRe.MatchString(a.Slug) {
			continue
		}
		if cur := have[a.Slug]; cur != nil {
			if cur.Icon == "" && a.Icon != "" && !strings.ContainsAny(a.Icon, "/\\") {
				from := filepath.Join(stage, "files", a.Slug, "media", a.Icon)
				if b, err := os.ReadFile(from); err == nil {
					os.MkdirAll(st.MediaDir(a.Slug), 0o755)
					if os.WriteFile(filepath.Join(st.MediaDir(a.Slug), a.Icon), b, 0o644) == nil {
						cur.Icon = a.Icon
						changed++
						fmt.Println("  * " + cur.Name.Get("en") + ": icon added")
					}
				}
			}
			continue
		}
		dst := st.AppDir(a.Slug)
		os.RemoveAll(dst)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return changed, err
		}
		if err := os.Rename(filepath.Join(stage, "files", a.Slug), dst); err != nil && !os.IsNotExist(err) {
			return changed, err
		}
		st.C.Apps = append(st.C.Apps, a)
		have[a.Slug] = a
		changed++
		fmt.Println("  + " + a.Name.Get("en"))
	}
	if changed == 0 {
		return 0, nil
	}
	return changed, st.SaveContent()
}

// latestBundle downloads the newest offline bundle from GitHub and checks
// it against the release's SHA256SUMS.
func latestBundle(dir string) (string, error) {
	base := "https://github.com/" + repo + "/releases/latest/download"
	sums, err := httpGet(base+"/SHA256SUMS", 1<<16)
	if err != nil {
		return "", err
	}
	want := sumFor(sums, bundleName)
	if want == "" {
		return "", errors.New("the latest release has no offline bundle")
	}
	fmt.Println("  Downloading the latest app bundle from GitHub …")
	resp, err := (&http.Client{Timeout: 2 * time.Hour}).Get(base + "/" + bundleName)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", errors.New(bundleName + ": " + resp.Status)
	}
	f, err := os.CreateTemp(dir, ".bundle-*.tar.gz")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	if got, err := fileSHA256(f.Name()); err != nil || got != want {
		os.Remove(f.Name())
		return "", errors.New("the bundle's checksum does not match SHA256SUMS")
	}
	return f.Name(), nil
}

// stageContent unpacks src into a temp dir under dir and reads its content.json.
func stageContent(dir, src string) (string, *Content, []byte, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, nil, err
	}
	stage, err := os.MkdirTemp(dir, ".import-")
	if err != nil {
		return "", nil, nil, err
	}
	c, cj, err := fillStage(stage, src)
	return stage, c, cj, err
}

func fillStage(stage, src string) (*Content, []byte, error) {

	switch {
	case strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://"):
		u := strings.TrimRight(src, "/")
		if !strings.HasSuffix(u, ".tar.gz") {
			u += "/dl/content.tar.gz"
		}
		fmt.Println("  Downloading content from " + u + " …")
		resp, err := (&http.Client{Timeout: 2 * time.Hour}).Get(u)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, nil, errors.New(u + ": " + resp.Status)
		}
		if err := untarContent(resp.Body, stage); err != nil {
			return nil, nil, err
		}
	default:
		fi, err := os.Stat(src)
		if err != nil {
			return nil, nil, err
		}
		if fi.IsDir() {
			if err := copyTree(src, stage); err != nil {
				return nil, nil, err
			}
		} else {
			f, err := os.Open(src)
			if err != nil {
				return nil, nil, err
			}
			defer f.Close()
			if err := untarContent(f, stage); err != nil {
				return nil, nil, err
			}
		}
	}
	cj, err := os.ReadFile(filepath.Join(stage, "content.json"))
	if err != nil {
		return nil, nil, errors.New("no content.json in the source")
	}
	var c Content
	if err := json.Unmarshal(cj, &c); err != nil {
		return nil, nil, errors.New("content.json: " + err.Error())
	}
	_ = os.MkdirAll(filepath.Join(stage, "files"), 0o755)
	return &c, cj, nil
}

// untarContent extracts content.json and files/… from a tar.gz whose
// entries may sit under any prefix ("content/", "sahand-projects/content/").
func untarContent(r io.Reader, dst string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		name := path.Clean("/" + h.Name)[1:]
		rel := ""
		if name == "content.json" || strings.HasSuffix(name, "/content.json") && !strings.Contains(name, "/files/") {
			rel = "content.json"
		} else if i := strings.Index("/"+name, "/files/"); i >= 0 {
			rel = name[i:]
		} else {
			continue
		}
		if strings.Contains(rel, "..") {
			continue
		}
		p := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, tr)
		f.Close()
		if err != nil {
			return err
		}
	}
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(t)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		out.Close()
		return err
	})
}
