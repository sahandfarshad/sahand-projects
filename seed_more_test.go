package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestMoreWorksSpecs(t *testing.T) {
	seen := map[string]bool{"xray-one": true, "minimonitor": true, "xray-core": true}
	for _, w := range moreWorks {
		if !slugRe.MatchString(w.Slug) || seen[w.Slug] {
			t.Errorf("bad or duplicate slug %q", w.Slug)
		}
		seen[w.Slug] = true
		if w.Name.Fa == "" || w.Name.En == "" || w.Short.Fa == "" || w.Short.En == "" || w.Desc.Fa == "" || w.Desc.En == "" {
			t.Errorf("%s: missing text", w.Slug)
		}
		if w.WP == nil && len(w.Files) == 0 {
			t.Errorf("%s: no files", w.Slug)
		}
		for _, r := range w.Files {
			if _, err := regexp.Compile(r.Re); err != nil {
				t.Errorf("%s: %v", w.Slug, err)
			}
		}
		if strings.HasPrefix(w.Installer, "raw:") && w.RawRef == "" {
			t.Errorf("%s: raw installer without RawRef", w.Slug)
		}
	}
}

func TestShimRedirectsGitHub(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	sh := withShim("#!/bin/bash\nfor u in \"$@\"; do sp_url \"$u\"; done\n", "demo", "scripts/install.sh")
	sh = strings.NewReplacer("{{FILES}}", "http://h/f/demo", "{{BASE}}", "http://h").Replace(sh)
	f, _ := os.CreateTemp(t.TempDir(), "*.sh")
	f.WriteString(sh)
	f.Close()
	out, err := exec.Command("bash", f.Name(),
		"https://github.com/a/b/releases/latest/download/x-amd64",
		"https://github.com/a/b/releases/download/v1/SHA256SUMS",
		"https://api.github.com/repos/a/b/releases/latest",
		"https://raw.githubusercontent.com/a/b/main/scripts/install.sh",
		"https://raw.githubusercontent.com/a/b/main/web/app.js",
		"-o").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	want := "http://h/f/demo/x-amd64\nhttp://h/f/demo/SHA256SUMS\nhttp://h/f/demo/release.json\nhttp://h/i/demo\nhttp://h/f/demo/raw__web__app.js\n-o\n"
	if string(out) != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
}
