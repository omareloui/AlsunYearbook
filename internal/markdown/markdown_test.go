package markdown

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	out := Render("**hi** <script>alert(1)</script> [x](javascript:alert(1)) [y](https://example.com)")
	if !strings.Contains(out, "<strong>hi</strong>") {
		t.Errorf("no bold: %s", out)
	}
	for _, bad := range []string{"<script", "javascript:"} {
		if strings.Contains(out, bad) {
			t.Errorf("unsafe %q in %s", bad, out)
		}
	}
	if !strings.Contains(out, `target="_blank"`) {
		t.Errorf("external link not opened in a new tab: %s", out)
	}
}
