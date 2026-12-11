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

// Markdown is the brief as Markdown: its heading, Friday's brief, when
// Settings has one, and the line under it with its date, number and
// reading time as a small heading, its stories, each a bold headline that links to the
// story's main source, see Main, and its blurb, and the footer. No section
// names and no row of other sources: tried in the app, the names read
// as labels that grouped nothing useful, and the headline is the one
// link a story needs. Every word that came from a
// model, a source or a field is escaped, so it reads as text and never
// as Markdown. The footer is Tim's own Markdown, links and all.
func Markdown(b Brief) string {
	var m strings.Builder
	if b.Masthead != "" {
		fmt.Fprintf(&m, "# %s\n\n", escape(b.Masthead))
	}
	if b.Dateline != "" {
		fmt.Fprintf(&m, "## %s\n\n", escape(b.Dateline))
	}
	for _, s := range b.Sections {
		for _, e := range s.Entries {
			if len(e.Links) > 0 {
				fmt.Fprintf(&m, "**[%s](%s)**\n\n", escape(e.Headline), escapeURL(e.Links[0].URL))
			} else {
				fmt.Fprintf(&m, "**%s**\n\n", escape(e.Headline))
			}
			if e.Blurb != "" {
				m.WriteString(escape(e.Blurb) + "\n\n")
			}
		}
	}
	if b.Footer != "" {
		m.WriteString("---\n\n" + oneBlock(b.Footer) + "\n")
	}
	return strings.TrimRight(m.String(), "\n") + "\n"
}

// Email is the brief as the email that goes out: its preview text first,
// hidden, for the line an inbox and a notification show under the
// subject, then the brief's HTML in one centred column, Column wide,
// whatever template the newsletter service wraps it in. Tim found the
// name three times over in his notification, and the text running the
// whole width of Gmail on a desktop, 11 December 2026.
func Email(b Brief) string {
	var out strings.Builder
	if p := Preview(b); p != "" {
		out.WriteString(`<div style="display:none;max-height:0;overflow:hidden;mso-hide:all">` + html.EscapeString(p) + previewPad + "</div>\n")
	}
	// A table of one cell, as Outlook on Windows knows no max-width.
	out.WriteString(column)
	out.WriteString(HTML(Markdown(b)))
	out.WriteString("</td></tr></table>\n")
	return out.String()
}

// column opens the one column the email runs in, 600 CSS pixels at
// most, the width email is read at everywhere, and centred.
const column = `<table role="presentation" width="600" align="center" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:600px;margin:0 auto"><tr><td>` + "\n"

// previewPad follows the preview text: characters a reader cannot see,
// enough of them to fill what an inbox or a notification shows, so it
// shows the preview text alone and not the email's first lines after it.
// Tim's notification ran on into the heading, the date and the lead
// story again, 11 December 2026. Each kind is one some mail app keeps
// where it drops another.
var previewPad = strings.Repeat("&#847;&zwnj;&nbsp;&#8199;&shy;", 150)

// Preview is the email's preview text: the second headline and how many
// more stories there are, so what shows under the subject, the first
// headline, is news and not the name again, in one short line. Tim found
// two headlines and a count too busy in his notification, 11 December
// 2026. Empty for a brief of one story.
func Preview(b Brief) string {
	all := b.Stories()
	switch {
	case len(all) < 2:
		return ""
	case len(all) == 2:
		return "Also: " + oneLine(all[1].Headline)
	}
	return fmt.Sprintf("Also: %s and %d more", oneLine(all[1].Headline), len(all)-2)
}

// escape is text written so Markdown reads it as text: every character
// Markdown gives a meaning to behind a backslash, on one line, and a dash
// that starts it, so a blurb of dashes is never the rule over the footer.
func escape(s string) string {
	var b strings.Builder
	for i, r := range strings.Join(strings.Fields(s), " ") {
		if strings.ContainsRune("\\`*_[]()#<>!|~", r) || i == 0 && r == '-' {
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
// page, over https, or an address, and every character that is not ours
// is escaped.
// What comes after the rule is the footer, in the small grey of the line
// under the masthead.
func HTML(md string) string {
	var out strings.Builder
	foot := false
	for _, block := range strings.Split(strings.ReplaceAll(md, "\r", ""), "\n\n") {
		block = strings.TrimSpace(block)
		switch {
		case block == "":
		case block == "---":
			out.WriteString(`<hr style="border:0;border-top:1px solid #e3e3df;margin:32px 0 18px">` + "\n")
			foot = true
		case strings.HasPrefix(block, "# "):
			out.WriteString(`<h1 style="` + headStyle + `font-size:32px;line-height:1.15;margin:0 0 10px">` + inline(oneBlock(block[2:])) + "</h1>\n")
		case strings.HasPrefix(block, "## "):
			out.WriteString(`<h2 style="` + smallStyle + `font-weight:400;margin:0;padding-bottom:14px;border-bottom:1px solid #e3e3df">` + inline(oneBlock(block[3:])) + "</h2>\n")
		case strings.HasPrefix(block, "**") && strings.HasSuffix(block, "**") && !strings.HasSuffix(block, `\**`) && len(block) > 4 && !strings.Contains(block[2:len(block)-2], "**"):
			out.WriteString(`<h3 style="` + headStyle + `font-size:20px;line-height:1.3;margin:26px 0 6px">` + inlineLinked(oneBlock(block[2:len(block)-2]), headLink) + "</h3>\n")
		case foot:
			out.WriteString(`<p style="` + smallStyle + `margin:0">` + inlineLinked(oneBlock(block), footLink) + "</p>\n")
		default:
			out.WriteString(`<p style="` + textStyle + `">` + inline(oneBlock(block)) + "</p>\n")
		}
	}
	return out.String()
}

// The faces of the email, as the app's: Libre Caslon Text for the
// headlines and Inter for the rest, with what every mail app has after
// them, since Gmail loads no face of its own: Georgia and Arial there.
const (
	headStyle  = `font-family:'Libre Caslon Text',Georgia,'Times New Roman',serif;font-weight:700;color:#111214;`
	sansStyle  = `font-family:Inter,-apple-system,'Helvetica Neue',Arial,sans-serif;`
	textStyle  = sansStyle + `font-size:16px;line-height:1.6;color:#2e2f33;margin:0`
	smallStyle = sansStyle + `font-size:13px;line-height:1.5;color:#6b6c70;`
)

// The style of a link: underlined in a line of text, in a headline
// only its ink, as a headline in a newspaper's email is, and in the
// footer the footer's grey.
const (
	textLink = `color:#111214`
	headLink = `color:#111214;text-decoration:none`
	footLink = `color:#6b6c70`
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
	return s[1:end], Secure(link), end + 3 + close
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
