package sub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestServeSubPageEscapesScriptClosingAndSpecialChars verifies that basePath
// embedded into the inline <script> block escapes <, >, &, U+2028, and U+2029
// instead of passing them through unchanged.
func TestServeSubPageEscapesScriptClosingAndSpecialChars(t *testing.T) {
	initSubDB(t)
	oldDistFS := distFS
	distFS = testDistFS
	t.Cleanup(func() { distFS = oldDistFS })

	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/sub/test", nil)

	ctrl := &SUBController{}
	maliciousBase := `</script><script>alert(1)&` + "\u2028\u2029"
	ctrl.serveSubPage(c, maliciousBase, PageData{SubID: "test"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	const prefix = `window.X_UI_BASE_PATH="`
	idx := strings.Index(body, prefix)
	if idx < 0 {
		t.Fatalf("response missing %s: %s", prefix, body)
	}
	rest := body[idx+len(prefix):]
	end := strings.Index(rest, `";window.__SUB_PAGE_DATA__=`)
	if end < 0 {
		t.Fatalf("response missing end of X_UI_BASE_PATH assignment: %s", rest)
	}
	got := rest[:end]
	if strings.ContainsAny(got, "<>&") || strings.Contains(got, "\u2028") || strings.Contains(got, "\u2029") {
		t.Fatalf("unescaped characters leaked into inline script literal: %q", got)
	}
	for _, want := range []string{`\u003c/script\u003e`, `\u0026`, `\u2028`, `\u2029`} {
		if !strings.Contains(got, want) {
			t.Errorf("escaped basePath %q missing %q", got, want)
		}
	}
}
