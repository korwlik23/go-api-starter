package http

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	mediadomain "github.com/korwlik23/go-api-starter/internal/modules/media/domain"
)

var ErrInvalidPublicImageHandler = errors.New("invalid public image handler dependencies")

type publicImageOpener interface {
	Open(ctx context.Context, translationID, assetID string) (mediadomain.Asset, io.ReadCloser, error)
}

// PublicImageHandler serves images of published content without a session.
type PublicImageHandler struct {
	images publicImageOpener
}

func NewPublicImageHandler(images publicImageOpener) (*PublicImageHandler, error) {
	if images == nil {
		return nil, ErrInvalidPublicImageHandler
	}
	return &PublicImageHandler{images: images}, nil
}

func (handler *PublicImageHandler) Get(ctx *gin.Context) {
	asset, body, err := handler.images.Open(ctx.Request.Context(), ctx.Param("translation_id"), ctx.Param("asset_id"))
	if err != nil {
		ctx.Header("Cache-Control", "no-store")
		writeMediaError(ctx, err)
		return
	}
	defer func() { _ = body.Close() }()
	etag := `"` + asset.SHA256 + `"`
	ctx.Header("ETag", etag)
	// Short, so an image leaves browsers soon after its content goes offline.
	ctx.Header("Cache-Control", "public, max-age=300")
	if ctx.GetHeader("If-None-Match") == etag {
		ctx.Status(http.StatusNotModified)
		return
	}
	// Uploaded bytes are never a document that can run something.
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	ctx.DataFromReader(http.StatusOK, asset.ByteSize, asset.MIMEType, body, nil)
}
