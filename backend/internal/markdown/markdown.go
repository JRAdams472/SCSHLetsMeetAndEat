// Package markdown renders Markdown to sanitized HTML safe for display.
package markdown

import (
	"bytes"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
)

var (
	md = goldmark.New()
	// UGC policy strips raw HTML and scripts; require nofollow on links and
	// open fully-qualified (external) links in a new tab.
	policy = func() *bluemonday.Policy {
		p := bluemonday.UGCPolicy()
		p.RequireNoFollowOnLinks(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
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
	return policy.Sanitize(buf.String()), nil
}
