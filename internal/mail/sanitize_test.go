package mail

import (
	"strings"
	"testing"
)

func TestSanitizeEmbeddedImages(t *testing.T) {
	got := SanitizeHTML(`<img src="cid:logo@x"><script>alert(1)</script>`, false, "localhost", map[string]string{"logo@x": "/a?b=1&c=2"})
	if !strings.Contains(got, `<img src="/a?b=1&amp;c=2">`) || strings.Contains(got, "script") {
		t.Errorf("unexpected html: %s", got)
	}
}
