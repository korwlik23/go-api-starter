// Package openapi exposes the generated OpenAPI documents to the API binary,
// so /docs serves exactly the contract this build was compiled from.
package openapi

import _ "embed"

// Public describes the unauthenticated public content surface.
//
//go:embed dist/public.openapi.yaml
var Public []byte

// SiteServer describes the surface the SSR site calls server to server.
//
//go:embed dist/site-server.openapi.yaml
var SiteServer []byte

// Admin describes every back-office endpoint.
//
//go:embed dist/admin.openapi.yaml
var Admin []byte
