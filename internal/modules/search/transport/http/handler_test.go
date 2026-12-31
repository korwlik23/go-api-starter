package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	accountsports "github.com/korwlik23/go-api-starter/internal/modules/accounts/ports"
	localizationdomain "github.com/korwlik23/go-api-starter/internal/modules/localization/domain"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/stretchr/testify/require"
)

type stub struct {
	err       error
	input     searchapp.FindInput
	published bool
	bounded   bool
	actor     searchapp.Actor
	locale    localizationdomain.Locale
}

var hit = ports.Hit{
	ContentID: "c", TranslationID: "t", Kind: "post", Status: "draft", Slug: "house", Path: "/house",
	Title: "บ้าน", Summary: "สรุป", UpdatedAt: time.Unix(5, 0).UTC(),
}

func (s *stub) Published(ctx context.Context, input searchapp.FindInput) (ports.Page, error) {
	s.input, s.published = input, true
	_, s.bounded = ctx.Deadline()
	return ports.Page{Items: []ports.Hit{hit}, HasMore: true}, s.err
}

func (s *stub) All(_ context.Context, input searchapp.FindInput) (ports.Page, error) {
	s.input = input
	return ports.Page{Items: []ports.Hit{hit}}, s.err
}

func (s *stub) Status(context.Context) (ports.Summary, error) {
	return ports.Summary{Translations: 4, Indexed: 3}, s.err
}

func (s *stub) Rebuild(_ context.Context, actor searchapp.Actor) error {
	s.actor = actor
	return s.err
}

func (s *stub) FindByTag(_ context.Context, tag string) (localizationdomain.Locale, error) {
	if tag != s.locale.Tag {
		return localizationdomain.Locale{}, errors.New("no such locale")
	}
	return s.locale, nil
}

type accountStub struct{}

func (accountStub) Execute(context.Context, string) (accountsports.ResolvedAccount, error) {
	resolved := accountsports.ResolvedAccount{}
	resolved.Account.ID = "own-account"
	return resolved, nil
}

func newStub() *stub {
	return &stub{locale: localizationdomain.Locale{ID: "locale-id", Tag: "th", Enabled: true}}
}

func perform(t *testing.T, s *stub, signedIn bool, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	public, err := NewPublicHandler(s, s, "public-account")
	require.NoError(t, err)
	content, err := NewContentHandler(s, s, accountStub{})
	require.NoError(t, err)
	index, err := NewIndexHandler(s)
	require.NoError(t, err)
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		if signedIn {
			requestContext := platformmiddleware.WithPendingPrincipal(ctx.Request.Context(), "user")
			requestContext, _ = platformmiddleware.PromotePendingPrincipal(requestContext)
			ctx.Request = ctx.Request.WithContext(requestContext)
		}
	})
	router.GET("/public/search/:locale", public.Search)
	router.GET("/search/content", content.Search)
	router.GET("/search/index", index.Status)
	router.POST("/search/index/rebuild", index.Rebuild)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, target, nil))
	return recorder
}

func TestPublicSearchIsBoundToThePublicAccount(t *testing.T) {
	s := newStub()
	result := perform(t, s, false, nethttp.MethodGet, "/public/search/th?limit=5&offset=10&account_id=other&q="+url.QueryEscape("บ้าน"))
	require.Equal(t, nethttp.StatusOK, result.Code)
	require.JSONEq(t, `{"has_more":true,"items":[{"content_id":"c","kind":"post","slug":"house","path":"/house","title":"บ้าน","summary":"สรุป","updated_at":"1970-01-01T00:00:05Z"}]}`, result.Body.String())
	require.Equal(t, searchapp.FindInput{AccountID: "public-account", LocaleID: "locale-id", Text: "บ้าน", Limit: 5, Offset: 10}, s.input)
	require.True(t, s.published)
	require.True(t, s.bounded, "a visitor cannot keep the database busy")
	require.Contains(t, result.Header().Get("Cache-Control"), "max-age=60")
	require.Contains(t, result.Header().Get("X-Robots-Tag"), "noindex")
}

func TestPublicSearchHidesDisabledLocalesAndErrors(t *testing.T) {
	require.Equal(t, nethttp.StatusNotFound, perform(t, newStub(), false, nethttp.MethodGet, "/public/search/en?q=home").Code)
	off := newStub()
	off.locale.Enabled = false
	require.Equal(t, nethttp.StatusNotFound, perform(t, off, false, nethttp.MethodGet, "/public/search/th?q=home").Code)
	for _, query := range []string{"q=home&limit=x", "q=home&offset=x", "q=home&limit=0"} {
		require.Equal(t, nethttp.StatusBadRequest, perform(t, newStub(), false, nethttp.MethodGet, "/public/search/th?"+query).Code, query)
	}
	for err, want := range map[error]int{domain.ErrInvalidQuery: 400, errors.New("dial 10.0.0.8"): 500} {
		s := newStub()
		s.err = err
		result := perform(t, s, false, nethttp.MethodGet, "/public/search/th?q=home")
		require.Equal(t, want, result.Code)
		require.Equal(t, "no-store", result.Header().Get("Cache-Control"))
		require.NotContains(t, result.Body.String(), "10.0.0.8")
	}
}

func TestAdminSearchUsesTheAccountOfTheUser(t *testing.T) {
	s := newStub()
	s.locale.Enabled = false
	result := perform(t, s, true, nethttp.MethodGet, "/search/content?locale=th&account_id=other&q=home")
	require.Equal(t, nethttp.StatusOK, result.Code)
	require.Equal(t, "own-account", s.input.AccountID)
	require.False(t, s.published)
	require.Contains(t, result.Body.String(), `"status":"draft"`)
	require.Equal(t, "no-store", result.Header().Get("Cache-Control"))
	require.Equal(t, nethttp.StatusUnauthorized, perform(t, newStub(), false, nethttp.MethodGet, "/search/content?locale=th&q=home").Code)
	require.Equal(t, nethttp.StatusNotFound, perform(t, newStub(), true, nethttp.MethodGet, "/search/content?q=home").Code)
}

func TestIndexStatusAndRebuild(t *testing.T) {
	s := newStub()
	require.JSONEq(t, `{"translations":4,"indexed":3}`, perform(t, s, true, nethttp.MethodGet, "/search/index").Body.String())
	require.Equal(t, nethttp.StatusAccepted, perform(t, s, true, nethttp.MethodPost, "/search/index/rebuild").Code)
	require.Equal(t, "user", s.actor.UserID)
	require.Equal(t, nethttp.StatusUnauthorized, perform(t, newStub(), false, nethttp.MethodPost, "/search/index/rebuild").Code)
}
