package middleware

import (
	"context"
	nethttp "net/http"
	"strings"

	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
)

type pendingPrincipalKey struct{}

// WithPendingPrincipal records a user authenticated by a machine credential
// (an API key). It is deliberately not a session: routes that only check for
// a session keep refusing it. A permission guard promotes it with
// PromotePendingPrincipal, so machine credentials work only on routes that
// check a specific permission.
func WithPendingPrincipal(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, pendingPrincipalKey{}, userID)
}

// PromotePendingPrincipal turns a pending principal into the request session.
// It does nothing when a real session exists or no principal is pending.
func PromotePendingPrincipal(ctx context.Context) (context.Context, bool) {
	if _, hasSession := SessionFromContext(ctx); hasSession {
		return ctx, false
	}
	userID, ok := ctx.Value(pendingPrincipalKey{}).(string)
	if !ok || strings.TrimSpace(userID) == "" {
		return ctx, false
	}
	session := identitydomain.Session{State: identitydomain.SessionStateAuthenticated, UserID: &userID}
	return context.WithValue(ctx, sessionContextKey{}, session), true
}

// BearerToken returns the token of a single "Authorization: Bearer <token>" header.
func BearerToken(request *nethttp.Request) (string, bool) {
	values := request.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(values[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}
	return token, true
}
