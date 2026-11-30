// Package apidocs serves the interactive API reference at /docs.
//
// Everything the page needs is compiled into the binary: the OpenAPI documents
// (from the openapi package) and a vendored Scalar build. The page loads nothing
// from another origin, and its Content-Security-Policy enforces that.
package apidocs

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ScalarVersion is the vendored @scalar/api-reference release
// (assets/scalar-<version>.js, npm dist/browser/standalone.js, MIT).
const ScalarVersion = "1.85.0"

const (
	basePath   = "/docs"
	scalarPath = basePath + "/assets/scalar-" + ScalarVersion + ".js"
	initPath   = basePath + "/assets/init.js"
	specPath   = basePath + "/openapi/"
	yamlType   = "application/yaml; charset=utf-8"
	jsType     = "text/javascript; charset=utf-8"

	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; " +
		"frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
)

var (
	//go:embed assets/scalar-1.85.0.js
	scalarScript []byte
	//go:embed assets/init.js
	initScript []byte
	//go:embed assets/docs.html
	pageSource string

	pageTemplate = template.Must(template.New("docs").Parse(pageSource))
)

// Document is one OpenAPI document listed on the docs page.
type Document struct {
	Slug  string // URL name: /docs/openapi/<slug>.yaml
	Title string
	Body  []byte
}

type source struct {
	Title   string `json:"title"`
	Slug    string `json:"slug"`
	URL     string `json:"url"`
	Default bool   `json:"default,omitempty"`
}

// Register mounts /docs on the root router and sends / there, so the bare API
// host shows its reference instead of a 404. The first document is the default.
// Documents left out of the list are not served at all.
func Register(router gin.IRoutes, documents []Document) {
	if len(documents) == 0 {
		return
	}
	page, err := renderPage(documents)
	if err != nil {
		panic("apidocs: render page: " + err.Error())
	}

	router.GET("/", func(ctx *gin.Context) {
		ctx.Redirect(http.StatusFound, basePath)
	})
	router.GET(basePath, func(ctx *gin.Context) {
		ctx.Header("Content-Security-Policy", contentSecurityPolicy)
		ctx.Header("Cache-Control", "no-cache")
		ctx.Data(http.StatusOK, "text/html; charset=utf-8", page)
	})
	router.GET(scalarPath, func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "public, max-age=31536000, immutable")
		ctx.Data(http.StatusOK, jsType, scalarScript)
	})
	router.GET(initPath, func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "public, max-age=300")
		ctx.Data(http.StatusOK, jsType, initScript)
	})
	for _, document := range documents {
		body := document.Body
		router.GET(specPath+document.Slug+".yaml", func(ctx *gin.Context) {
			ctx.Header("Cache-Control", "public, max-age=300")
			ctx.Data(http.StatusOK, yamlType, body)
		})
	}
}

func renderPage(documents []Document) ([]byte, error) {
	sources := make([]source, 0, len(documents))
	for index, document := range documents {
		sources = append(sources, source{
			Title:   document.Title,
			Slug:    document.Slug,
			URL:     specPath + document.Slug + ".yaml",
			Default: index == 0,
		})
	}
	encoded, err := json.Marshal(sources)
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	err = pageTemplate.Execute(&page, map[string]string{
		"Sources":    string(encoded),
		"ScalarPath": scalarPath,
		"InitPath":   initPath,
	})
	return page.Bytes(), err
}
