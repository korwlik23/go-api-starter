package app

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/stretchr/testify/require"
)

var adminContract = sync.OnceValues(func() (routers.Router, error) {
	document, err := openapi3.NewLoader().LoadFromFile(filepath.Join("..", "..", "openapi", "dist", "admin.openapi.yaml"))
	if err != nil {
		return nil, err
	}
	document.Servers = openapi3.Servers{{URL: "/api/v1"}}
	return legacy.NewRouter(document)
})

// requireContract fails when an answer of the real API is not what the OpenAPI
// document promises. Admin is generated from that document, so a difference
// here is a broken screen there.
func requireContract(t *testing.T, request *http.Request, response *http.Response, body []byte) {
	t.Helper()

	router, err := adminContract()
	require.NoError(t, err)
	target := request.Clone(t.Context())
	target.URL.Scheme, target.URL.Host, target.Host = "", "", ""
	route, parameters, err := router.FindRoute(target)
	if err != nil && strings.HasPrefix(target.URL.Path, "/api/v1/public/") {
		return // The public document describes these.
	}
	require.NoError(t, err, "%s %s is not in the contract", request.Method, request.URL.Path)
	err = openapi3filter.ValidateResponse(t.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: target, PathParams: parameters, Route: route},
		Status:                 response.StatusCode, Header: response.Header,
		Body:    io.NopCloser(strings.NewReader(string(body))),
		Options: &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true},
	})
	require.NoError(t, err, "%s %s: %s", request.Method, request.URL.Path, body)
}
