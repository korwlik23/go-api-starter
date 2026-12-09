package http

import (
	"context"
	"encoding/json"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
	"github.com/stretchr/testify/require"
)

type creatorStub struct {
	command apikeysapp.CreateKeyCommand
	err     error
}

func (stub *creatorStub) Execute(_ context.Context, command apikeysapp.CreateKeyCommand) (apikeysapp.CreatedKey, error) {
	stub.command = command
	if stub.err != nil {
		return apikeysapp.CreatedKey{}, stub.err
	}
	return apikeysapp.CreatedKey{Key: domain.APIKey{ID: "k1", Name: command.Name, Prefix: "abcdefgh", Scopes: command.Scopes, CreatedAt: time.Unix(0, 0)}, Token: "ak_abcdefgh_secret"}, nil
}

type listerStub struct{}

func (listerStub) Execute(context.Context, string, string) ([]domain.APIKey, error) {
	return []domain.APIKey{{ID: "k1", Prefix: "abcdefgh", SecretHash: [32]byte{1}}}, nil
}

type revokerStub struct{ err error }

func (stub revokerStub) Execute(context.Context, apikeysapp.RevokeKeyCommand) (domain.APIKey, error) {
	return domain.APIKey{ID: "k1"}, stub.err
}

type accountsStub struct{}

func (accountsStub) CurrentAccount(context.Context, string) (string, bool, error) {
	return "account", true, nil
}

func handlerRouter(t *testing.T, creator *creatorStub, revoker revokerStub, restricted bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler, err := NewHandler(HandlerDependencies{Create: creator, List: listerStub{}, Revoke: revoker, Accounts: accountsStub{}})
	require.NoError(t, err)
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		requestContext := platformmiddleware.WithPendingPrincipal(ctx.Request.Context(), "user")
		requestContext, _ = platformmiddleware.PromotePendingPrincipal(requestContext)
		if restricted {
			requestContext = principal.WithRestriction(requestContext, []string{"api_keys.keys.manage.own"})
		}
		ctx.Request = ctx.Request.WithContext(requestContext)
	})
	router.GET("/api-keys", handler.List)
	router.POST("/api-keys", handler.Create)
	router.DELETE("/api-keys/:key_id", handler.Revoke)
	return router
}

func call(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestCreateReturnsTheTokenOnceWithNoStore(t *testing.T) {
	creator := &creatorStub{}
	response := call(handlerRouter(t, creator, revokerStub{}, false), nethttp.MethodPost, "/api-keys", `{"name":"CI","scopes":["cms.pages.read.any"]}`)

	require.Equal(t, nethttp.StatusCreated, response.Code)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Equal(t, "account", creator.command.AccountID)
	require.Equal(t, "user", creator.command.ActorUserID)
	var body map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, "ak_abcdefgh_secret", body["token"])
}

func TestCreateRejectsUnknownFieldsAndMapsScopeErrors(t *testing.T) {
	response := call(handlerRouter(t, &creatorStub{}, revokerStub{}, false), nethttp.MethodPost, "/api-keys", `{"name":"x","scopes":["a"],"owner_user_id":"someone"}`)
	require.Equal(t, nethttp.StatusBadRequest, response.Code)

	response = call(handlerRouter(t, &creatorStub{err: apikeysapp.ErrScopeNotGranted}, revokerStub{}, false), nethttp.MethodPost, "/api-keys", `{"name":"x","scopes":["a"]}`)
	require.Equal(t, nethttp.StatusForbidden, response.Code)
}

func TestListNeverExposesSecretHashes(t *testing.T) {
	response := call(handlerRouter(t, &creatorStub{}, revokerStub{}, false), nethttp.MethodGet, "/api-keys", "")
	require.Equal(t, nethttp.StatusOK, response.Code)
	require.NotContains(t, strings.ToLower(response.Body.String()), "hash")
	require.NotContains(t, response.Body.String(), "token")
}

func TestRevokeOfAnotherUsersKeyIsNotFound(t *testing.T) {
	response := call(handlerRouter(t, &creatorStub{}, revokerStub{err: ports.ErrNotFound}, false), nethttp.MethodDelete, "/api-keys/k9", "")
	require.Equal(t, nethttp.StatusNotFound, response.Code)
}

func TestAPIKeysCannotManageAPIKeys(t *testing.T) {
	creator := &creatorStub{}
	router := handlerRouter(t, creator, revokerStub{}, true)
	for _, request := range [][3]string{{nethttp.MethodGet, "/api-keys", ""}, {nethttp.MethodPost, "/api-keys", `{"name":"x","scopes":["a"]}`}, {nethttp.MethodDelete, "/api-keys/k1", ""}} {
		response := call(router, request[0], request[1], request[2])
		require.Equal(t, nethttp.StatusForbidden, response.Code, request[0])
	}
	require.Empty(t, creator.command.ActorUserID)
}
