package http

import (
	"context"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	accountsports "github.com/korwlik23/go-api-starter/internal/modules/accounts/ports"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
)

type contentFinder interface {
	All(context.Context, searchapp.FindInput) (ports.Page, error)
}

type accountResolver interface {
	Execute(context.Context, string) (accountsports.ResolvedAccount, error)
}

// ContentHandler finds drafts too, but only in the account of the signed-in user.
type ContentHandler struct {
	find     contentFinder
	locales  localeReader
	accounts accountResolver
}

func NewContentHandler(find contentFinder, locales localeReader, accounts accountResolver) (*ContentHandler, error) {
	if find == nil || locales == nil || accounts == nil {
		return nil, searchapp.ErrInvalidDependencies
	}
	return &ContentHandler{find: find, locales: locales, accounts: accounts}, nil
}

func (handler *ContentHandler) Search(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	resolved, err := handler.accounts.Execute(ctx.Request.Context(), actor.UserID)
	if err != nil || resolved.Account.ID == "" {
		writeProblem(ctx, nethttp.StatusForbidden, "permission_denied", "Permission is required.", err)
		return
	}
	locale, found := findLocale(ctx, handler.locales, ctx.Query("locale"))
	if !found {
		writeLocaleNotFound(ctx)
		return
	}
	input, err := findInput(ctx, resolved.Account.ID, locale.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	page, err := handler.find.All(ctx.Request.Context(), input)
	if err != nil {
		writeError(ctx, err)
		return
	}
	body := adminapi.ContentSearchResponse{Items: make([]adminapi.ContentSearchHit, 0, len(page.Items)), HasMore: page.HasMore}
	for _, hit := range page.Items {
		body.Items = append(body.Items, adminapi.ContentSearchHit{
			ContentId: hit.ContentID, TranslationId: hit.TranslationID, Kind: adminapi.ContentSearchHitKind(hit.Kind),
			Status: adminapi.ContentSearchHitStatus(hit.Status), Path: hit.Path, Title: hit.Title, Summary: hit.Summary, UpdatedAt: hit.UpdatedAt,
		})
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

var _ contentFinder = (*searchapp.FindContent)(nil)
