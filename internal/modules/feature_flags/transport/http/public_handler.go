package http

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	publicapi "github.com/korwlik23/go-api-starter/internal/generated/public"
)

// Public returns the flags marked public. The body is the same for every
// visitor, so it is cacheable; a short max-age keeps a switch-off quick.
func (handler *Handler) Public(ctx *gin.Context) {
	flags, err := handler.service.ListPublic(ctx.Request.Context())
	if err != nil {
		ctx.Header("Cache-Control", "no-store")
		writeServiceError(ctx, err)
		return
	}
	body := publicapi.PublicFeatureFlagListResponse{Items: make([]publicapi.PublicFeatureFlag, 0, len(flags))}
	for _, flag := range flags {
		body.Items = append(body.Items, publicapi.PublicFeatureFlag{
			Key: flag.Key, Enabled: flag.Enabled, RolloutPercentage: flag.RolloutPercentage,
		})
	}
	payload, err := json.Marshal(body)
	if err != nil {
		ctx.Header("Cache-Control", "no-store")
		writeServiceError(ctx, err)
		return
	}
	etag := fmt.Sprintf("\"%x\"", sha256.Sum256(payload))
	ctx.Header("Cache-Control", "public, max-age=60, stale-while-revalidate=30")
	ctx.Header("ETag", etag)
	if etagMatches(ctx.GetHeader("If-None-Match"), etag) {
		ctx.Status(nethttp.StatusNotModified)
		return
	}
	ctx.Data(nethttp.StatusOK, "application/json; charset=utf-8", payload)
}

func etagMatches(header, current string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == current {
			return true
		}
	}
	return false
}
