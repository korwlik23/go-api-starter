package http

import (
	"context"
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	publicapi "github.com/korwlik23/go-api-starter/internal/generated/public"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
)

const publicSearchTimeout = 3 * time.Second

type publishedFinder interface {
	Published(context.Context, searchapp.FindInput) (ports.Page, error)
}

type PublicHandler struct {
	find      publishedFinder
	locales   localeReader
	accountID string
}

func NewPublicHandler(find publishedFinder, locales localeReader, accountID string) (*PublicHandler, error) {
	if find == nil || locales == nil || accountID == "" {
		return nil, searchapp.ErrInvalidDependencies
	}
	return &PublicHandler{find: find, locales: locales, accountID: accountID}, nil
}

func (handler *PublicHandler) Search(ctx *gin.Context) {
	ctx.Header("X-Robots-Tag", "noindex, nofollow")
	locale, found := findLocale(ctx, handler.locales, ctx.Param("locale"))
	if !found || !locale.Enabled {
		writeLocaleNotFound(ctx)
		return
	}
	input, err := findInput(ctx, handler.accountID, locale.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	bounded, cancel := context.WithTimeout(ctx.Request.Context(), publicSearchTimeout)
	defer cancel()
	page, err := handler.find.Published(bounded, input)
	if err != nil {
		writeError(ctx, err)
		return
	}
	body := publicapi.PublicSearchResponse{Items: make([]publicapi.PublicSearchHit, 0, len(page.Items)), HasMore: page.HasMore}
	for _, hit := range page.Items {
		body.Items = append(body.Items, publicapi.PublicSearchHit{
			ContentId: hit.ContentID, Kind: publicapi.PublicSearchHitKind(hit.Kind), Slug: hit.Slug, Path: hit.Path,
			Title: hit.Title, Summary: hit.Summary, UpdatedAt: hit.UpdatedAt,
		})
	}
	ctx.Header("Cache-Control", "public, max-age=60, stale-while-revalidate=30")
	ctx.JSON(nethttp.StatusOK, body)
}

var _ publishedFinder = (*searchapp.FindContent)(nil)
