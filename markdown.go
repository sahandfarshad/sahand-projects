package main

// A small, safe Markdown renderer: headings, paragraphs, lists, block quotes,
// fenced code, rules, **bold**, *italic*, `code` and [links](url). All input
// is HTML-escaped first, so admin text can never inject markup.

import (
	"html"
	"html/template"
	"regexp"
	"strings"
)

var (
	mdCode   = regexp.MustCompile("`([^`]+)`")
	mdBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalic = regexp.MustCompile(`(^|[^*])\*([^*\s][^*]*)\*`)
	mdLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	mdOL     = regexp.MustCompile(`^\d+[.)]\s+`)
)

var (
	reFaChar    = regexp.MustCompile(`[\x{0600}-\x{06FF}]`)
	reLatinWord = regexp.MustCompile(`[A-Za-z]{2,}`)
)

// dirAttr marks blocks with no Persian at all as LTR, so English text inside
// a Persian page keeps its punctuation in place. Mixed text inherits.
func dirAttr(raw string) string {
	if !reFaChar.MatchString(raw) && reLatinWord.MatchString(raw) {
		return ` dir="ltr"`
	}
	return ""
}

func mdInline(s string) string {
	s = html.EscapeString(s)
	var codes []string
	s = mdCode.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "<code>"+m[1:len(m)-1]+"</code>")
		return "\x00" + string(rune('0'+len(codes)-1)) + "\x00"
	})
	s = mdLink.ReplaceAllStringFunc(s, func(m string) string {
		p := mdLink.FindStringSubmatch(m)
		u := p[2]
		lu := strings.ToLower(u)
		if !(strings.HasPrefix(lu, "http://") || strings.HasPrefix(lu, "https://") || strings.HasPrefix(u, "/") || strings.HasPrefix(u, "#")) {
			return p[1]
		}
		ext := ""
		if strings.HasPrefix(lu, "http") {
			ext = ` rel="noopener" target="_blank"`
		}
		return `<a href="` + u + `"` + ext + `>` + p[1] + `</a>`
	})
	s = mdBold.ReplaceAllString(s, "<strong>$1</strong>")
	s = mdItalic.ReplaceAllString(s, "$1<em>$2</em>")
	for i, c := range codes {
		s = strings.Replace(s, "\x00"+string(rune('0'+i))+"\x00", c, 1)
	}
	return s
}

func Markdown(src string) template.HTML {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var b strings.Builder
	var para []string
	list := "" // "ul" | "ol"
	flush := func() {
		if len(para) > 0 {
			j := strings.Join(para, " ")
			b.WriteString("<p" + dirAttr(j) + ">" + mdInline(j) + "</p>\n")
			para = nil
		}
	}
	closeList := func() {
		if list != "" {
			b.WriteString("</" + list + ">\n")
			list = ""
		}
	}
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		t := strings.TrimSpace(ln)
		switch {
		case strings.HasPrefix(t, "```"):
			flush()
			closeList()
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			b.WriteString(`<pre dir="ltr"><code>` + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>\n")
		case t == "":
			flush()
			closeList()
		case strings.HasPrefix(t, "#"):
			flush()
			closeList()
			n := len(t) - len(strings.TrimLeft(t, "#"))
			if n > 4 {
				n = 4
			}
			lvl := n + 1 // page has h1; markdown h1 -> h2
			if lvl > 5 {
				lvl = 5
			}
			tag := "h" + string(rune('0'+lvl))
			b.WriteString("<" + tag + dirAttr(t[n:]) + ">" + mdInline(strings.TrimSpace(t[n:])) + "</" + tag + ">\n")
		case t == "---" || t == "***":
			flush()
			closeList()
			b.WriteString("<hr>\n")
		case strings.HasPrefix(t, "> "):
			flush()
			closeList()
			b.WriteString("<blockquote" + dirAttr(t[2:]) + ">" + mdInline(t[2:]) + "</blockquote>\n")
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || mdOL.MatchString(t):
			flush()
			want := "ul"
			item := t[2:]
			if mdOL.MatchString(t) {
				want = "ol"
				item = mdOL.ReplaceAllString(t, "")
			}
			if list != want {
				closeList()
				b.WriteString("<" + want + ">\n")
				list = want
			}
			b.WriteString("<li" + dirAttr(item) + ">" + mdInline(item) + "</li>\n")
		default:
			if list != "" && (strings.HasPrefix(ln, "  ") || strings.HasPrefix(ln, "\t")) {
				// continuation of a list item: append to previous line
				out := b.String()
				if k := strings.LastIndex(out, "</li>"); k >= 0 {
					b.Reset()
					b.WriteString(out[:k] + " " + mdInline(t) + out[k:])
					continue
				}
			}
			closeList()
			para = append(para, t)
		}
	}
	flush()
	closeList()
	return template.HTML(b.String())
}
