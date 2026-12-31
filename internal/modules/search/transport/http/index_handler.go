package http

import (
	"context"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
)

type indexManager interface {
	Status(context.Context) (ports.Summary, error)
	Rebuild(context.Context, searchapp.Actor) error
}

type IndexHandler struct{ manage indexManager }

func NewIndexHandler(manage indexManager) (*IndexHandler, error) {
	if manage == nil {
		return nil, searchapp.ErrInvalidDependencies
	}
	return &IndexHandler{manage: manage}, nil
}

func (handler *IndexHandler) Status(ctx *gin.Context) { handler.writeStatus(ctx, nethttp.StatusOK) }

func (handler *IndexHandler) Rebuild(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	if err := handler.manage.Rebuild(ctx.Request.Context(), actor); err != nil {
		writeError(ctx, err)
		return
	}
	handler.writeStatus(ctx, nethttp.StatusAccepted)
}

func (handler *IndexHandler) writeStatus(ctx *gin.Context, status int) {
	summary, err := handler.manage.Status(ctx.Request.Context())
	if err != nil {
		writeError(ctx, err)
		return
	}
	body := adminapi.SearchIndexStatus{Translations: summary.Translations, Indexed: summary.Indexed}
	if summary.LastIndexed != nil {
		at := summary.LastIndexed.UTC()
		body.LastIndexedAt = &at
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(status, body)
}

var _ indexManager = (*searchapp.ManageIndex)(nil)
