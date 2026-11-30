package app

import (
	"github.com/korwlik23/go-api-starter/internal/platform/apidocs"
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	"github.com/korwlik23/go-api-starter/openapi"
)

// apiDocuments lists the OpenAPI documents published at /docs. The public
// surface is always listed; the admin and site-server documents map the whole
// back office, so they appear only when API_DOCS_ADMIN=true.
func apiDocuments(cfg config.DocsConfig) []apidocs.Document {
	documents := []apidocs.Document{
		{Slug: "public", Title: "Public API", Body: openapi.Public},
	}
	if cfg.Admin {
		documents = append(documents,
			apidocs.Document{Slug: "admin", Title: "Admin API", Body: openapi.Admin},
			apidocs.Document{Slug: "site-server", Title: "Site server API", Body: openapi.SiteServer},
		)
	}
	return documents
}
