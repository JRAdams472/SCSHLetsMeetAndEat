package markdown

import (
	"strings"
	"testing"
)

func mustRender(t *testing.T, input string) string {
	t.Helper()
	out, err := Render(input)
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	return out
}

func TestRenderHeading(t *testing.T) {
	out := mustRender(t, "# Hello")
	if !strings.Contains(out, "<h1>") || !strings.Contains(out, "Hello") {
		t.Fatalf("heading did not survive: %q", out)
	}
}

func TestRenderEmphasis(t *testing.T) {
	out := mustRender(t, "*italic* **bold**")
	if !strings.Contains(out, "<em>") || !strings.Contains(out, "<strong>") {
		t.Fatalf("emphasis did not survive: %q", out)
	}
}

func TestRenderList(t *testing.T) {
	out := mustRender(t, "- one\n- two")
	if !strings.Contains(out, "<ul>") || !strings.Contains(out, "<li>") {
		t.Fatalf("list did not survive: %q", out)
	}
}

func TestRenderLink(t *testing.T) {
	out := mustRender(t, "[example](https://example.com)")
	if !strings.Contains(out, `<a href="https://example.com"`) {
		t.Fatalf("link did not survive: %q", out)
	}
	if !strings.Contains(out, "nofollow") {
		t.Fatalf("external link missing rel nofollow: %q", out)
	}
	if !strings.Contains(out, `target="_blank"`) {
		t.Fatalf("external link missing target _blank: %q", out)
	}
}

func TestRenderImage(t *testing.T) {
	// F13: only same-origin site uploads may render as images; external
	// sources are dropped. (External-image removal is covered in
	// markdown_f13_test.go.)
	out := mustRender(t, "![alt](/api/v1/uploads/pic.png)")
	if !strings.Contains(out, "<img") || !strings.Contains(out, "pic.png") {
		t.Fatalf("site-upload image did not survive: %q", out)
	}
}

func TestRenderStripsRawHTML(t *testing.T) {
	out := mustRender(t, "normal text\n\n<div>raw</div>")
	if strings.Contains(out, "<div>") {
		t.Fatalf("raw HTML survived sanitization: %q", out)
	}
	if !strings.Contains(out, "normal text") {
		t.Fatalf("plain markdown text should survive: %q", out)
	}
}

func TestRenderStripsScript(t *testing.T) {
	out := mustRender(t, "<script>alert('xss')</script>safe")
	if strings.Contains(strings.ToLower(out), "<script") {
		t.Fatalf("script tag survived: %q", out)
	}
	if strings.Contains(out, "alert(") {
		t.Fatalf("script content survived: %q", out)
	}
}

func TestRenderStripsEventHandlers(t *testing.T) {
	out := mustRender(t, `<img src="x" onerror="alert(1)">`)
	if strings.Contains(out, "onerror") {
		t.Fatalf("event handler survived: %q", out)
	}
}

func TestRenderEmpty(t *testing.T) {
	out := mustRender(t, "")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("empty input should render empty: %q", out)
	}
}

func TestRenderPlainParagraph(t *testing.T) {
	out := mustRender(t, "Just a simple sentence.")
	if !strings.Contains(out, "Just a simple sentence.") {
		t.Fatalf("plain text missing: %q", out)
	}
}
