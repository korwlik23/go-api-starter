package http

import (
	"context"
	"encoding/json"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	publicapi "github.com/korwlik23/go-api-starter/internal/generated/public"
	analyticsapp "github.com/korwlik23/go-api-starter/internal/modules/analytics/application"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	localizationdomain "github.com/korwlik23/go-api-starter/internal/modules/localization/domain"
)

// maximumViewBody fits the longest address when every character is escaped.
const maximumViewBody = 8 << 10

type viewRecorder interface {
	Execute(context.Context, analyticsapp.RecordInput) error
}

type localeReader interface {
	FindByTag(context.Context, string) (localizationdomain.Locale, error)
}

type PublicHandler struct {
	record    viewRecorder
	locales   localeReader
	accountID string
}

func NewPublicHandler(record viewRecorder, locales localeReader, accountID string) (*PublicHandler, error) {
	if record == nil || locales == nil || accountID == "" {
		return nil, analyticsapp.ErrInvalidDependencies
	}
	return &PublicHandler{record: record, locales: locales, accountID: accountID}, nil
}

// Status tells the site that views are counted, so that it asks for consent.
func (*PublicHandler) Status(ctx *gin.Context) {
	ctx.Header("Cache-Control", "public, max-age=60")
	ctx.JSON(nethttp.StatusOK, publicapi.PublicAnalyticsStatus{Enabled: true})
}

func (handler *PublicHandler) Record(ctx *gin.Context) {
	var body publicapi.PageViewRequest
	if err := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, maximumViewBody)).Decode(&body); err != nil {
		writeError(ctx, domain.ErrInvalidView)
		return
	}
	tag, err := localizationdomain.NormalizeLocaleTag(body.Locale)
	if err != nil {
		writeError(ctx, domain.ErrInvalidView)
		return
	}
	locale, err := handler.locales.FindByTag(ctx.Request.Context(), tag)
	if err != nil || !locale.Enabled || locale.Tag != tag {
		writeError(ctx, domain.ErrInvalidView)
		return
	}
	if err := handler.record.Execute(ctx.Request.Context(), analyticsapp.RecordInput{
		AccountID: handler.accountID, Locale: tag, Path: body.Path, Consent: string(body.Consent), UserAgent: ctx.Request.UserAgent(),
	}); err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Status(nethttp.StatusNoContent)
}

var _ viewRecorder = (*analyticsapp.RecordView)(nil)
