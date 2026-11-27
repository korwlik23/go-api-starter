package http

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	settingsapp "github.com/korwlik23/go-api-starter/internal/modules/settings/application"
	settingsdomain "github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

var ErrInvalidPublicSiteSettingsHandler = errors.New("settings: invalid public site settings handler")

type publicSiteSettingsQuery interface {
	Execute(context.Context) (settingsapp.SiteSettings, error)
}

type PublicSiteSettingsHandler struct{ query publicSiteSettingsQuery }

func NewPublicSiteSettingsHandler(query publicSiteSettingsQuery) (*PublicSiteSettingsHandler, error) {
	if query == nil {
		return nil, ErrInvalidPublicSiteSettingsHandler
	}
	return &PublicSiteSettingsHandler{query: query}, nil
}

func (handler *PublicSiteSettingsHandler) Get(ctx *gin.Context) {
	if handler == nil || handler.query == nil {
		writePublicSiteSettingsError(ctx)
		return
	}
	settings, err := handler.query.Execute(ctx.Request.Context())
	if err != nil || !settings.Theme.Valid() {
		writePublicSiteSettingsError(ctx)
		return
	}
	payload, err := json.Marshal(struct {
		Theme settingsdomain.SiteTheme `json:"theme"`
	}{Theme: settings.Theme})
	if err != nil {
		writePublicSiteSettingsError(ctx)
		return
	}
	digest := sha256.Sum256(payload)
	etag := fmt.Sprintf("\"%x\"", digest[:])
	ctx.Header("Cache-Control", "public, max-age=300, stale-while-revalidate=60")
	ctx.Header("ETag", etag)
	if publicSettingsETagMatches(ctx.GetHeader("If-None-Match"), etag) {
		ctx.Status(http.StatusNotModified)
		return
	}
	ctx.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

func publicSettingsETagMatches(header, current string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || candidate == current || strings.TrimPrefix(candidate, "W/") == current {
			return true
		}
	}
	return false
}

func writePublicSiteSettingsError(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("X-Robots-Tag", "noindex, nofollow")
	response.WriteProblem(
		ctx, http.StatusInternalServerError,
		platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
		response.NewProblem("internal_error", "The public site settings could not be loaded.", nil, nil),
	)
}

var _ publicSiteSettingsQuery = (*settingsapp.PublicSiteSettingsQuery)(nil)
