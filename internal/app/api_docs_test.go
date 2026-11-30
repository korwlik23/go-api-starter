package app

import (
	"bytes"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
)

func TestAPIDocumentsPublishOnlyThePublicSurfaceByDefault(t *testing.T) {
	documents := apiDocuments(config.DocsConfig{})
	if len(documents) != 1 || documents[0].Slug != "public" {
		t.Fatalf("default documents = %+v, want only public", documents)
	}
}

func TestAPIDocumentsAddInternalSurfacesWhenEnabled(t *testing.T) {
	documents := apiDocuments(config.DocsConfig{Admin: true})
	slugs := make([]string, 0, len(documents))
	for _, document := range documents {
		slugs = append(slugs, document.Slug)
		if !bytes.HasPrefix(document.Body, []byte("openapi:")) {
			t.Errorf("%s document is not an embedded OpenAPI file", document.Slug)
		}
	}
	if got := slugs; len(got) != 3 || got[0] != "public" || got[1] != "admin" || got[2] != "site-server" {
		t.Fatalf("documents with API_DOCS_ADMIN = %v", got)
	}
}
