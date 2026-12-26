package brief

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/url"
	"strings"
	"unicode/utf8"

	"ethertimes/internal/store"
)

// Markdown is the brief as Markdown: its heading, when Settings has one, and the line under it with its date, number and
// reading time as a small heading, its stories, each a bold headline that links to the
// story's main source, see Main, and its blurb, in the paragraphs and
// lines Tim gave it, see Paragraphs, and the footer. No section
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
			linked := e.Tag == nil
			for _, p := range Paragraphs(e.Blurb) {
				for i, line := range p {
					p[i] = escape(line)
					if !linked {
						p[i], linked = tagLinked(p[i], *e.Tag)
					}
				}
				m.WriteString(strings.Join(p, hardBreak) + "\n\n")
			}
		}
	}
	if b.Footer != "" {
		m.WriteString("---\n\n" + oneBlock(b.Footer) + "\n")
	}
	return strings.TrimRight(m.String(), "\n") + "\n"
}

// tagLinked is a line of Markdown with the tag t's token, the first
// where it stands as a word of its own, linked to the tag's profile,
// and whether it was there.
func tagLinked(line string, t Tagged) (string, bool) {
	tok := escape("@" + t.Handle)
	for from := 0; ; {
		i := strings.Index(line[from:], tok)
		if i < 0 {
			return line, false
		}
		i += from
		end := i + len(tok)
		if end == len(line) || !strings.ContainsRune(handleRunes, rune(line[end])) {
			return line[:i] + "[" + tok + "](" + escapeURL(t.Profile) + ")" + line[end:], true
		}
		from = end
	}
}

// handleRunes are what a handle goes on with, after a backslash in
// Markdown for the _.
const handleRunes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_\\"

// Email is the brief as the email that goes out: the brief's HTML in one
// centred column, 600 CSS pixels at most, whatever template the
// newsletter service wraps it in. Tim found the text running the whole
// width of Gmail on a desktop, 11 December 2026. It carries no hidden
// preview text: Gmail's notification showed it under the subject and then
// ran on into the email anyway, so the email's own first line, the lead
// story by default, is what shows there.
func Email(b Brief) string {
	// A table of one cell, as Outlook on Windows knows no max-width.
	return column + HTML(Markdown(b)) + columnEnd
}

// Bare is the email that Email made without its column, for a service
// that lays an email and its page on the web out in columns of its own,
// as Ghost does. Ghost's website takes every table for one of numbers
// and never breaks a line in it, so a brief in the column was cut off at
// the right. Anything else stays as it is.
func Bare(email string) string {
	in, begun := strings.CutPrefix(email, column)
	in, ended := strings.CutSuffix(in, columnEnd)
	if !begun || !ended {
		return email
	}
	return in
}

// column opens the one column the email runs in, 600 CSS pixels at
// most, the width email is read at everywhere, and centred. It takes the
// colour of the page it is on, which a table on a page in quirks mode
// does not do by itself: there it falls back to black, and the brief was
// black on Tim's black site.
const column = `<table role="presentation" width="600" align="center" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:600px;margin:0 auto;color:inherit"><tr><td>` + "\n"

// columnEnd closes what column opens.
const columnEnd = "</td></tr></table>\n"

// hardBreak ends a line of a blurb that goes on in the same paragraph:
// two spaces before the new line, Markdown's own break, which escape
// never leaves at the end of a line, see HTML.
const hardBreak = "  \n"

// escape is text written so Markdown reads it as text: every character
// Markdown gives a meaning to behind a backslash, on one line, and what
// starts a list, a rule or a heading under a line when it starts it, a
// dash, a plus, an equals sign or the point and space after a number,
// "12. " but not "2.5 million". A line of a blurb may stand alone, since
// Tim breaks blurbs into lines, issue 322, and is never a rule, a list or
// a heading.
func escape(s string) string {
	var b strings.Builder
	s = strings.Join(strings.Fields(s), " ")
	lead := len(s) - len(strings.TrimLeft(s, "0123456789"))
	for i, r := range s {
		if strings.ContainsRune("\\`*_[]()#<>!|~", r) || i == 0 && strings.ContainsRune("-+=", r) || i == lead && lead > 0 && r == '.' && strings.HasPrefix(s[i+1:]+" ", " ") {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// escapeURL is a link's address written so it ends where Markdown ends
// it: with its brackets and spaces encoded.
func escapeURL(u string) string { return urlEscapes.Replace(u) }

// urlEscapes is built once: building it is most of what escaping a
// link costs.
var urlEscapes = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E")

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
// What comes after the rule is the footer, in the small, quieter type of
// the line under the masthead. The cashtags of a story are coloured, see
// cashtagged, counted from its headline on.
func HTML(md string) string {
	var out strings.Builder
	foot, para := false, false
	cashtags := 0
	for _, block := range strings.Split(strings.ReplaceAll(md, "\r", ""), "\n\n") {
		block = strings.TrimSpace(block)
		was := para
		para = false
		switch {
		case block == "":
		case block == "---":
			out.WriteString(`<hr style="` + ruleStyle + `margin:32px 0 18px">` + "\n")
			foot = true
		case strings.HasPrefix(block, "# "):
			out.WriteString(`<h1 style="` + headStyle + `font-size:32px;line-height:1.15;margin:0 0 10px">` + inline(oneBlock(block[2:])) + "</h1>\n")
		case strings.HasPrefix(block, "## "):
			// The line under it is a rule of its own, so the quieter
			// type of the words does not make it fainter.
			out.WriteString(`<h2 style="` + smallStyle + `font-weight:400;margin:0">` + inline(oneBlock(block[3:])) + "</h2>\n")
			out.WriteString(`<hr style="` + ruleStyle + `margin:14px 0 0">` + "\n")
		case strings.HasPrefix(block, "**") && strings.HasSuffix(block, "**") && !strings.HasSuffix(block, `\**`) && len(block) > 4 && !strings.Contains(block[2:len(block)-2], "**"):
			over := "26px" // apart from the story before, and from the heading
			if out.Len() == 0 {
				over = "0" // the email starts here, with no room over it
			}
			cashtags = 0
			out.WriteString(`<h3 style="` + headStyle + `font-size:20px;line-height:1.3;margin:` + over + ` 0 6px">` + inlineLinked(oneBlock(block[2:len(block)-2]), headLink, false, &cashtags) + "</h3>\n")
		case foot:
			out.WriteString(`<p style="` + smallStyle + `margin:0">` + inline(oneBlock(block)) + "</p>\n")
		default:
			// A paragraph after a paragraph is the next of one blurb, a
			// line of the text's size apart from it.
			style := textStyle + `margin:0`
			if was {
				style = textStyle + `margin:16px 0 0`
			}
			out.WriteString(`<p style="` + style + `">` + broken(block, &cashtags) + "</p>\n")
			para = true
		}
	}
	return out.String()
}

// The faces of the email, as the app's: Libre Caslon Text for the
// headlines and Inter for the rest, with what every mail app has after
// them, since Gmail loads no face of its own: Georgia and Arial there.
// Their names go without quotes, which CSS allows. Ghost writes a quote in
// a style as a character reference and then cuts the style at its
// semicolon, and Gmail drops a style broken like that whole: the headlines
// lost their face, their size and their margins, and the user saw a gap
// over the first one, 26 December 2026.
//
// The email names no colour. Its words take the colour of the page they
// are shown on: the template's in a mail app, Ghost's dark on
// white, and the site's on the brief's page on the web, light on Tim's
// black one. Inked in dark greys, the stories all but vanished there, Tim
// found on 13 December 2026. What is quieter, the line under the heading
// and the footer, is the same colour, fainter, and a rule is the colour
// of the words, fainter still: a border given no colour takes the
// element's own, and a rule says its colour is the words', since the
// browser's own style gives a rule grey, which all but vanished on black.
const (
	headStyle  = `font-family:Libre Caslon Text,Georgia,Times New Roman,serif;font-weight:700;`
	sansStyle  = `font-family:Inter,-apple-system,Helvetica Neue,Arial,sans-serif;`
	textStyle  = sansStyle + `font-size:16px;line-height:1.6;`
	smallStyle = sansStyle + `font-size:13px;line-height:1.5;opacity:.65;`
	ruleStyle  = `border:0;border-top:1px solid;color:inherit;opacity:.18;`
)

// The style of a link: the colour of the words around it, which a mail
// app would paint blue otherwise, underlined in a line of text, and in a
// headline not, as a headline in a newspaper's email is.
const (
	textLink = `color:inherit`
	headLink = `color:inherit;text-decoration:none`
)

// tagLink is the style of a tag, see tagOf: X's own blue, and not
// underlined, as a handle shows on X.
const tagLink = tagBlue + `;text-decoration:none`

const tagBlue = `color:#1d9bf0`

// tagOf says a link is a tag, its words an @ and the handle of the
// profile it leads to, and gives the handle.
func tagOf(label, link string) (string, bool) {
	words := strings.ReplaceAll(label, `\_`, "_")
	_, handle, err := store.ParseProfile(link)
	if err != nil || !strings.HasPrefix(words, "@") || !strings.EqualFold(words[1:], handle) {
		return "", false
	}
	return handle, true
}

// broken is a paragraph of Markdown as HTML, a line that ends in a
// hard break, see hardBreak, ending in a <br>, and the others run on
// into the next, as Markdown has it.
func broken(block string, cashtags *int) string {
	lines := strings.Split(block, "\n")
	var out strings.Builder
	for i, line := range lines {
		out.WriteString(inlineLinked(oneBlock(line), textLink, true, cashtags))
		switch {
		case i == len(lines)-1:
		case strings.HasSuffix(line, "  "):
			out.WriteString("<br>")
		default:
			out.WriteString(" ")
		}
	}
	return out.String()
}

// inline is a line of Markdown as HTML: bold, links and escapes, and
// every other character as text.
func inline(s string) string { return inlineLinked(s, textLink, false, nil) }

// cashtagged is a story's cashtag, $ETH, in the blue of a tag and no
// link, as Tim asked on 21 December 2026. n counts it within its story,
// from 1, so the preview can show those past what X takes in red with
// nothing in the email changed for it.
func cashtagged(words string, n int) string {
	return fmt.Sprintf(`<span style="%s" data-cashtag="%d">%s</span>`, tagBlue, n, html.EscapeString(words))
}

// inlineLinked is inline with its links in the style given, and with
// cashtags, the count of its story's cashtags so far, those coloured.
func inlineLinked(s, linkStyle string, tags bool, cashtags *int) string {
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
			// Only a blurb's paragraphs tag, where every link is one
			// tagLinked made, since a blurb's own words are escaped: a
			// link of the footer or a headline is never a tag, whatever
			// its words.
			if handle, ok := tagOf(label, link); ok && tags {
				// A tag, @ and the handle, in X's blue whatever the words
				// around it are, as Tim asked on 20 December 2026, and
				// named for the preview, which opens its menu on a click.
				fmt.Fprintf(&out, `<a href="%s" style="%s" data-tag="%s">%s</a>`, html.EscapeString(link), tagLink, html.EscapeString(handle), inlineLinked(label, tagLink, false, nil))
			} else {
				fmt.Fprintf(&out, `<a href="%s" style="%s">%s</a>`, html.EscapeString(link), linkStyle, inlineLinked(label, linkStyle, false, cashtags))
			}
			i += n
		case c == '$' && cashtags != nil && store.CashtagAt(s, i) > 0:
			n := store.CashtagAt(s, i)
			*cashtags++
			out.WriteString(cashtagged(s[i:i+n], *cashtags))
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
