package http

import (
	"context"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/application"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
)

type links interface {
	List(ctx context.Context, userID string) ([]domain.Identity, error)
	Link(ctx context.Context, command application.LinkCommand) (domain.Identity, error)
	Unlink(ctx context.Context, command application.UnlinkCommand) error
}

type LinksHandler struct{ links links }

func NewLinksHandler(links links) (*LinksHandler, error) {
	if links == nil {
		return nil, application.ErrInvalidDependencies
	}
	return &LinksHandler{links: links}, nil
}

func (handler *LinksHandler) List(ctx *gin.Context) {
	identities, err := handler.links.List(ctx.Request.Context(), ctx.Param("user_id"))
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	body := adminapi.OIDCIdentityList{Items: make([]adminapi.OIDCIdentity, 0, len(identities))}
	for _, identity := range identities {
		body.Items = append(body.Items, identityResponse(identity))
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

func (handler *LinksHandler) Link(ctx *gin.Context) {
	actor, ok := person(ctx)
	if !ok {
		return
	}
	var request adminapi.OIDCLinkRequest
	if !readBody(ctx, &request) {
		return
	}
	identity, err := handler.links.Link(ctx.Request.Context(), application.LinkCommand{
		ActorUserID: actor, UserID: ctx.Param("user_id"), Provider: request.Provider, Subject: request.Subject,
		RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
	})
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusCreated, identityResponse(identity))
}

func (handler *LinksHandler) Unlink(ctx *gin.Context) {
	actor, ok := person(ctx)
	if !ok {
		return
	}
	err := handler.links.Unlink(ctx.Request.Context(), application.UnlinkCommand{
		ActorUserID: actor, UserID: ctx.Param("user_id"), IdentityID: ctx.Param("identity_id"),
		RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
	})
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Status(nethttp.StatusNoContent)
}

// person refuses machine credentials: who may sign in is decided by people.
func person(ctx *gin.Context) (string, bool) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if _, restricted := principal.Restriction(ctx.Request.Context()); restricted || !ok ||
		session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil {
		writeProblem(ctx, nethttp.StatusForbidden, "permission_denied", "Sign in to change who can sign in.", nil)
		return "", false
	}
	return *session.UserID, true
}

func identityResponse(identity domain.Identity) adminapi.OIDCIdentity {
	return adminapi.OIDCIdentity{
		Id: identity.ID, Provider: identity.Provider, Subject: identity.Subject,
		CreatedAt: identity.CreatedAt, LastLoginAt: identity.LastLoginAt,
	}
}
