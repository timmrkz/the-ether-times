package sources

import (
	"crypto/sha256"
	"encoding/hex"
	"net/mail"
	"net/url"
	"strings"
)

// MaxLink is the longest link an item keeps, in bytes. A real one is a
// few hundred. One longer is no page anybody shares, and a brief's file
// is written whole on every change, so it is left out.
const MaxLink = 2048

// Page is a link an item points to, made whole against base, the address
// it was read from, when it leads to a page on the web, http or https,
// with a host and no user in it, of at most MaxLink bytes. Anything else,
// javascript:, data:, a file or a link too long, is no page. Every kind
// of source keeps an item's link through it.
func Page(base *url.URL, link string) (string, bool) {
	link = strings.TrimSpace(link)
	if link == "" || len(link) > MaxLink {
		return "", false
	}
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", false
	}
	out := u.String()
	if len(out) > MaxLink {
		return "", false
	}
	return out, true
}

// ItemID is the ID of an item: its kind and a hash of what the source
// calls it, so a later collection knows it again and the ID is the same
// length whatever the source said. Parts are joined so that two sources
// that call different things by the same short name, a feed's guid 42,
// give two IDs.
func ItemID(kind string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return kind + ":" + hex.EncodeToString(sum[:12])
}

// Author is the name of who wrote an item, as a source says it, without
// an email address: RSS writes its author as "alice@example.org
// (Alice)", and an address is nobody's news. One that is only an address
// is no name at all.
func Author(s string) string {
	s = Plain(s, MaxTitle)
	if open := strings.LastIndexByte(s, '('); open >= 0 && strings.HasSuffix(s, ")") {
		if name := strings.TrimSpace(s[open+1 : len(s)-1]); name != "" && !strings.Contains(name, "@") {
			return name
		}
	}
	if a, err := mail.ParseAddress(s); err == nil {
		return strings.TrimSpace(a.Name)
	}
	if strings.Contains(s, "@") && !strings.ContainsAny(s, " ") && !strings.HasPrefix(s, "@") {
		return ""
	}
	return s
}
