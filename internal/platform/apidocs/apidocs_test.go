package apidocs

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newRouter(documents []Document) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	Register(router, documents)
	return router
}

func get(router http.Handler, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

var publicOnly = []Document{{Slug: "public", Title: "Public API", Body: []byte("openapi: 3.1.0\n")}}

func TestRootRedirectsToDocs(t *testing.T) {
	response := get(newRouter(publicOnly), "/")
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/docs" {
		t.Fatalf("GET / = %d %q, want 302 /docs", response.Code, response.Header().Get("Location"))
	}
}

func TestDocsPageLoadsOnlySameOriginScripts(t *testing.T) {
	response := get(newRouter(publicOnly), "/docs")
	if response.Code != http.StatusOK {
		t.Fatalf("GET /docs = %d", response.Code)
	}
	csp := response.Header().Get("Content-Security-Policy")
	for _, directive := range []string{"default-src 'none'", "script-src 'self';", "connect-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, directive) {
			t.Errorf("CSP %q lacks %q", csp, directive)
		}
	}
	body := response.Body.String()
	if regexp.MustCompile(`<script>|<script\s+[^>]*>[^<]+</script>`).MatchString(body) {
		t.Errorf("page has an inline script, which script-src 'self' would block:\n%s", body)
	}
	if !strings.Contains(body, `src="/docs/assets/scalar-`+ScalarVersion+`.js"`) || !strings.Contains(body, `src="/docs/assets/init.js"`) {
		t.Errorf("page does not load the vendored Scalar build and init.js:\n%s", body)
	}
	// Scalar's bundle auto-mounts an unconfigured second instance on #api-reference.
	if strings.Contains(body, `id="api-reference"`) {
		t.Errorf("page uses the id Scalar auto-mounts on; the configured instance would be shadowed")
	}
	if !strings.Contains(body, "/docs/openapi/public.yaml") {
		t.Errorf("page does not list the public document:\n%s", body)
	}
}

func TestOnlyListedDocumentsAreServed(t *testing.T) {
	router := newRouter(publicOnly)
	if response := get(router, "/docs/openapi/public.yaml"); response.Code != http.StatusOK ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "application/yaml") ||
		response.Body.String() != "openapi: 3.1.0\n" {
		t.Fatalf("public document = %d %q %q", response.Code, response.Header().Get("Content-Type"), response.Body.String())
	}
	if response := get(router, "/docs/openapi/admin.yaml"); response.Code != http.StatusNotFound {
		t.Fatalf("unlisted admin document = %d, want 404", response.Code)
	}
	if body := get(router, "/docs").Body.String(); strings.Contains(body, "admin") {
		t.Fatalf("page mentions the unlisted admin document:\n%s", body)
	}
}

func TestListedInternalDocumentsAreServed(t *testing.T) {
	router := newRouter(append(publicOnly, Document{Slug: "admin", Title: "Admin API", Body: []byte("openapi: admin\n")}))
	if response := get(router, "/docs/openapi/admin.yaml"); response.Code != http.StatusOK || response.Body.String() != "openapi: admin\n" {
		t.Fatalf("admin document = %d %q", response.Code, response.Body.String())
	}
	if body := get(router, "/docs").Body.String(); !strings.Contains(body, "/docs/openapi/admin.yaml") {
		t.Fatalf("page does not list the admin document:\n%s", body)
	}
}

func TestAssetsAreServedWithCacheRules(t *testing.T) {
	router := newRouter(publicOnly)
	scalar := get(router, "/docs/assets/scalar-"+ScalarVersion+".js")
	if scalar.Code != http.StatusOK || scalar.Body.Len() < 1_000_000 || !strings.Contains(scalar.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("scalar = %d, %d bytes, %q", scalar.Code, scalar.Body.Len(), scalar.Header().Get("Cache-Control"))
	}
	init := get(router, "/docs/assets/init.js")
	if init.Code != http.StatusOK || !strings.Contains(init.Body.String(), "createApiReference") {
		t.Fatalf("init.js = %d", init.Code)
	}
	for _, setting := range []string{"telemetry: false", "proxyUrl: \"\"", "agent: { disabled: true }"} {
		if !strings.Contains(init.Body.String(), setting) {
			t.Errorf("init.js lacks %q", setting)
		}
	}
}

func TestNoDocumentsRegistersNothing(t *testing.T) {
	if response := get(newRouter(nil), "/docs"); response.Code != http.StatusNotFound {
		t.Fatalf("GET /docs without documents = %d, want 404", response.Code)
	}
}
