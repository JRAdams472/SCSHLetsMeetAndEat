package markdown

import (
	"strings"
	"testing"
)

// F13: external images in member-authored Markdown are removed so reading
// an event can never disclose a visitor's IP to a third party.
func TestRenderDropsExternalImages(t *testing.T) {
	for _, src := range []string{
		"https://evil.example/track.png",
		"http://evil.example/track.png",
		"//evil.example/track.png",
		"data:image/png;base64,AAAA",
	} {
		out, err := Render("![x](" + src + ")")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "evil.example") || strings.Contains(out, "<img") {
			t.Errorf("src %q: external image survived: %s", src, out)
		}
	}
}

func TestRenderKeepsSiteUploadImages(t *testing.T) {
	out, err := Render("![pie](/api/v1/uploads/pie.png)")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<img") || !strings.Contains(out, "/api/v1/uploads/pie.png") {
		t.Errorf("same-origin upload image was dropped: %s", out)
	}
}

func TestRenderKeepsTextAroundDroppedImage(t *testing.T) {
	out, err := Render("before ![x](https://evil.example/t.png) after")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "before") || !strings.Contains(out, "after") {
		t.Errorf("surrounding text lost: %s", out)
	}
}
