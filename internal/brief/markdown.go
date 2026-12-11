package brief

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Markdown is the brief as Markdown: the masthead and the line under it
// with its number and date, each section with its stories, a bold
// headline that links to the story's first source, the blurb and any
// other source, and the footer. Every word that came from a
// model, a source or a field is escaped, so it reads as text and never
// as Markdown. The footer is Tim's own Markdown, links and all.
func Markdown(b Brief) string {
	var m strings.Builder
	fmt.Fprintf(&m, "# %s\n\n", Name)
	fmt.Fprintf(&m, "No. %d · %s\n\n", b.Number, escape(b.Date))
	for _, s := range b.Sections {
		fmt.Fprintf(&m, "## %s\n\n", escape(s.Name))
		for _, e := range s.Entries {
			// The headline is the link to the story's first source, and
			// any other source follows the blurb, as Tim asked on 11
			// December 2026.
			if len(e.Links) > 0 {
				fmt.Fprintf(&m, "**[%s](%s)**\n\n", escape(e.Headline), escapeURL(e.Links[0].URL))
			} else {
				fmt.Fprintf(&m, "**%s**\n\n", escape(e.Headline))
			}
			if e.Blurb != "" {
				m.WriteString(escape(e.Blurb) + "\n\n")
			}
			if len(e.Links) > 1 {
				parts := make([]string, len(e.Links)-1)
				for i, l := range e.Links[1:] {
					parts[i] = fmt.Sprintf("[%s](%s)", escape(l.Name), escapeURL(l.URL))
				}
				m.WriteString("Also: " + strings.Join(parts, " · ") + "\n\n")
			}
		}
	}
	if b.Footer != "" {
		m.WriteString("---\n\n" + oneBlock(b.Footer) + "\n")
	}
	return strings.TrimRight(m.String(), "\n") + "\n"
}

// escape is text written so Markdown reads it as text: every character
// Markdown gives a meaning to behind a backslash, on one line.
func escape(s string) string {
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(s), " ") {
		if strings.ContainsRune("\\`*_[]()#<>!|~", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// escapeURL is a link's address written so it ends where Markdown ends
// it: with its brackets and spaces encoded.
func escapeURL(u string) string {
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E").Replace(u)
}

// oneBlock is text of several lines as one paragraph, so a footer of
// Tim's never starts a heading or a list of its own.
func oneBlock(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// HTML is the email of the brief, from its Markdown, the very HTML the
// preview shows and the newsletter service sends. It reads the Markdown
// Markdown writes: headings, paragraphs, a rule, bold and links, with
// backslash escapes. Anything else is text. A link leads only to a web
// page or an address, and every character that is not ours is escaped.
func HTML(md string) string {
	var out strings.Builder
	for _, block := range strings.Split(strings.ReplaceAll(md, "\r", ""), "\n\n") {
		block = strings.TrimSpace(block)
		switch {
		case block == "":
		case block == "---":
			out.WriteString(`<hr style="border:0;border-top:1px solid #e3e3df;margin:24px 0">` + "\n")
		case strings.HasPrefix(block, "# "):
			out.WriteString(`<h1 style="` + headStyle + `font-size:32px;line-height:1.1;margin:0 0 8px">` + inline(oneBlock(block[2:])) + "</h1>\n")
		case strings.HasPrefix(block, "## "):
			out.WriteString(`<h2 style="` + sansStyle + `font-size:11px;font-weight:600;letter-spacing:.06em;text-transform:uppercase;color:#66676d;margin:28px 0 4px">` + inline(oneBlock(block[3:])) + "</h2>\n")
		case strings.HasPrefix(block, "**") && strings.HasSuffix(block, "**") && !strings.HasSuffix(block, `\**`) && len(block) > 4 && !strings.Contains(block[2:len(block)-2], "**"):
			out.WriteString(`<h3 style="` + headStyle + `font-size:17px;line-height:1.3;margin:16px 0 4px">` + inlineLinked(oneBlock(block[2:len(block)-2]), headLink) + "</h3>\n")
		default:
			out.WriteString(`<p style="` + textStyle + `">` + inline(oneBlock(block)) + "</p>\n")
		}
	}
	return out.String()
}

// The faces of the email, as the app's: Libre Caslon Text for the
// headlines and Inter for the rest, with what every mail app has after
// them.
const (
	headStyle = `font-family:'Libre Caslon Text',Georgia,'Times New Roman',serif;font-weight:700;color:#111214;`
	sansStyle = `font-family:Inter,-apple-system,'Helvetica Neue',Arial,sans-serif;`
	textStyle = sansStyle + `font-size:15px;line-height:1.55;color:#111214;margin:0 0 6px`
)

// The style of a link: underlined in a line of text, and in a headline
// only its ink, as a headline in a newspaper's email is.
const (
	textLink = `color:#111214`
	headLink = `color:#111214;text-decoration:none`
)

// inline is a line of Markdown as HTML: bold, links and escapes, and
// every other character as text.
func inline(s string) string { return inlineLinked(s, textLink) }

// inlineLinked is inline with its links in the style given.
func inlineLinked(s, linkStyle string) string {
	var out strings.Builder
	bold := false
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			_, n := utf8.DecodeRuneInString(s[i+1:])
			out.WriteString(html.EscapeString(s[i+1 : i+1+n]))
			i += 1 + n
		case c == '*' && strings.HasPrefix(s[i:], "**"):
			if bold {
				out.WriteString("</strong>")
			} else {
				out.WriteString("<strong>")
			}
			bold = !bold
			i += 2
		case c == '[':
			label, link, n := linkAt(s[i:])
			if n == 0 {
				out.WriteString("[")
				i++
				continue
			}
			fmt.Fprintf(&out, `<a href="%s" style="%s">%s</a>`, html.EscapeString(link), linkStyle, inlineLinked(label, linkStyle))
			i += n
		default:
			out.WriteString(html.EscapeString(s[i : i+1]))
			i++
		}
	}
	if bold {
		out.WriteString("</strong>")
	}
	return out.String()
}

// linkAt reads [label](address) at the start of s, and gives its label,
// its address and its length, or 0 for none. A label ends at the first
// ] not escaped, an address at the first ), and an address that is not a
// web page or a mail address is no link.
func linkAt(s string) (label, link string, n int) {
	end := -1
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == ']' {
			end = i
			break
		}
		if s[i] == '[' {
			return "", "", 0
		}
	}
	if end < 0 || end+1 >= len(s) || s[end+1] != '(' {
		return "", "", 0
	}
	close := strings.IndexByte(s[end+2:], ')')
	if close < 0 {
		return "", "", 0
	}
	link = s[end+2 : end+2+close]
	u, err := url.Parse(link)
	if err != nil || strings.ContainsAny(link, " \"'<>") || !(((u.Scheme == "https" || u.Scheme == "http") && u.Host != "") || (u.Scheme == "mailto" && u.Opaque != "")) {
		return "", "", 0
	}
	return s[1:end], link, end + 3 + close
}

// Version names what an email says, its subject and its HTML: the same
// words give the same version. Publish holds a send to the version the
// user saw.
func Version(subject, html string) string {
	h := sha256.New()
	for _, part := range []string{subject, html} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
