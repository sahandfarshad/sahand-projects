package main

import "testing"

func TestJalali(t *testing.T) {
	cases := []struct{ gy, gm, gd, jy, jm, jd int }{
		{2026, 11, 24, 1405, 9, 3}, {2024, 3, 20, 1403, 1, 1}, {2025, 3, 21, 1404, 1, 1}, {2023, 12, 31, 1402, 10, 10},
	}
	for _, c := range cases {
		y, m, d := toJalali(c.gy, c.gm, c.gd)
		if y != c.jy || m != c.jm || d != c.jd {
			t.Errorf("%d-%d-%d -> %d-%d-%d, want %d-%d-%d", c.gy, c.gm, c.gd, y, m, d, c.jy, c.jm, c.jd)
		}
	}
}

func TestMarkdownDir(t *testing.T) {
	out := string(Markdown("- New starting methods.\n- سلام XrayOne\n\n`a<b>`"))
	if want := `<li dir="ltr">New starting methods.</li>`; !contains(out, want) {
		t.Errorf("missing %s in %s", want, out)
	}
	if contains(out, "<b>") {
		t.Errorf("html not escaped: %s", out)
	}
}

func TestRewriteInstaller(t *testing.T) {
	in := "#!/usr/bin/env bash\nREPO=\"x/y\"\nVER=\"${1:-latest}\"\nif [ \"$VER\" = \"latest\" ]; then BASE=\"https://github.com/$REPO/releases/latest/download\"\nelse BASE=\"https://github.com/$REPO/releases/download/$VER\"; fi\ncurl \"$BASE/a\"\n(cd x && sha256sum -c --quiet -)\n"
	out, err := rewriteXrayOneInstaller(in)
	if err != nil || !contains(out, "BASE=\"{{FILES}}\"\ncurl") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool { return indexOf(s, sub) >= 0 })()
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
