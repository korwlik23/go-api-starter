// Package http exposes search to visitors and to the admin app.
package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	localizationdomain "github.com/korwlik23/go-api-starter/internal/modules/localization/domain"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

type localeReader interface {
	FindByTag(context.Context, string) (localizationdomain.Locale, error)
}

func findLocale(ctx *gin.Context, locales localeReader, raw string) (localizationdomain.Locale, bool) {
	tag, err := localizationdomain.NormalizeLocaleTag(raw)
	if err != nil {
		return localizationdomain.Locale{}, false
	}
	locale, err := locales.FindByTag(ctx.Request.Context(), tag)
	return locale, err == nil && locale.ID != "" && locale.Tag == tag
}

// findInput reads what the public and the admin search have in common.
func findInput(ctx *gin.Context, accountID, localeID string) (searchapp.FindInput, error) {
	input := searchapp.FindInput{AccountID: accountID, LocaleID: localeID, Text: ctx.Query("q")}
	for name, target := range map[string]*int{"limit": &input.Limit, "offset": &input.Offset} {
		raw, given := ctx.GetQuery(name)
		if !given {
			continue
		}
		value, err := strconv.Atoi(raw)
		if err != nil || (name == "limit" && value < 1) {
			return searchapp.FindInput{}, domain.ErrInvalidQuery
		}
		*target = value
	}
	return input, nil
}

func currentActor(ctx *gin.Context) (searchapp.Actor, bool) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", nil)
		return searchapp.Actor{}, false
	}
	return searchapp.Actor{UserID: *session.UserID, RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context())}, true
}

func writeError(ctx *gin.Context, err error) {
	if errors.Is(err, domain.ErrInvalidQuery) {
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_search", "Search for 2 to 100 characters and at most 8 words.", err)
		return
	}
	writeProblem(ctx, nethttp.StatusInternalServerError, "search_failed", "The search could not be completed.", err)
}

func writeLocaleNotFound(ctx *gin.Context) {
	writeProblem(ctx, nethttp.StatusNotFound, "not_found", "The language was not found.", nil)
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	ctx.Header("Cache-Control", "no-store")
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
