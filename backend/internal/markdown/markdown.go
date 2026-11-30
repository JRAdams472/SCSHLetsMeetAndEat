// Package markdown renders Markdown to sanitized HTML safe for display.
package markdown

import (
	"bytes"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"golang.org/x/net/html"
)

var (
	md = goldmark.New()
	// UGC policy strips raw HTML and scripts; require nofollow on links and
	// open fully-qualified (external) links in a new tab.
	policy = func() *bluemonday.Policy {
		p := bluemonday.UGCPolicy()
		p.RequireNoFollowOnLinks(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		// Root-relative image sources (/api/v1/uploads/...) must survive the
		// sanitizer — they are the only images allowed at all (finding F13);
		// the post-processing pass then drops every external one.
		p.AllowRelativeURLs(true)
		return p
	}()
)

// Render converts Markdown text into sanitized HTML. Raw HTML embedded in
// the input is stripped by the bluemonday UGC sanitizer.
func Render(markdown string) (string, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(markdown), &buf); err != nil {
		return "", err
	}
	return restrictImages(policy.Sanitize(buf.String())), nil
}

// restrictImages removes every <img> whose source is not a same-origin
// root-relative path (finding F13). An external image URL — including a
// protocol-relative //host one — would make every visitor's browser fetch
// from that third party when they merely read an event, disclosing their IP
// address and viewing habits. Site-uploaded images are always referenced by
// root-relative paths (/api/v1/uploads/...), so nothing legitimate is lost.
func restrictImages(sanitized string) string {
	doc, err := html.Parse(strings.NewReader(sanitized))
	if err != nil {
		// Parse failure on already-sanitized HTML is not realistically
		// reachable; fail closed by dropping all images rather than risking
		// a passthrough.
		return stripAllImages(sanitized)
	}
	stripForeignImages(doc)
	var out bytes.Buffer
	// Render only the body's children — html.Parse wraps the fragment in
	// html/head/body scaffolding that was never in the input.
	if body := findBody(doc); body != nil {
		for c := body.FirstChild; c != nil; c = c.NextSibling {
			if err := html.Render(&out, c); err != nil {
				return stripAllImages(sanitized)
			}
		}
		return out.String()
	}
	return stripAllImages(sanitized)
}

func findBody(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "body" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if b := findBody(c); b != nil {
			return b
		}
	}
	return nil
}

// stripForeignImages unlinks <img> nodes whose src is not root-relative.
func stripForeignImages(n *html.Node) {
	var next *html.Node
	for c := n.FirstChild; c != nil; c = next {
		next = c.NextSibling
		if c.Type == html.ElementNode && c.Data == "img" && !isSameOriginImage(c) {
			n.RemoveChild(c)
			continue
		}
		stripForeignImages(c)
	}
}

func isSameOriginImage(img *html.Node) bool {
	for _, attr := range img.Attr {
		if attr.Key == "src" {
			// Root-relative same-origin only: /uploads/x.png passes, while
			// https://evil/t.png, //evil/t.png, and data: URLs do not. (The
			// CSP separately permits data: images in hand-written HTML, but
			// member-authored Markdown has no legitimate use for them.)
			return strings.HasPrefix(attr.Val, "/") && !strings.HasPrefix(attr.Val, "//")
		}
	}
	return false
}

// stripAllImages is the fail-closed path: remove <img ...> tags with a
// simple scan. Only used if the HTML parser itself fails on input the
// sanitizer already produced, which should never happen.
func stripAllImages(s string) string {
	for {
		i := strings.Index(strings.ToLower(s), "<img")
		if i < 0 {
			return s
		}
		end := strings.Index(s[i:], ">")
		if end < 0 {
			return s[:i]
		}
		s = s[:i] + s[i+end+1:]
	}
}
