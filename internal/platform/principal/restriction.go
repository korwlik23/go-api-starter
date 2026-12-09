// Package principal carries limits on what the current caller may do.
// A machine credential (such as an API key) sets a restriction; permission
// checks then refuse anything outside it, even if the owning user could do more.
// It depends on no module, so any layer can read it.
package principal

import (
	"context"
	"slices"
)

type restrictionKey struct{}

// WithRestriction limits the caller to scopes. Restrictions only narrow:
// a second call keeps the intersection with the first.
func WithRestriction(ctx context.Context, scopes []string) context.Context {
	allowed := slices.Clone(scopes)
	if previous, ok := Restriction(ctx); ok {
		allowed = slices.DeleteFunc(allowed, func(scope string) bool {
			return !slices.Contains(previous, scope)
		})
	}
	if allowed == nil {
		allowed = []string{}
	}
	return context.WithValue(ctx, restrictionKey{}, allowed)
}

// Restriction returns the allowed scopes and whether the caller is restricted.
func Restriction(ctx context.Context) ([]string, bool) {
	scopes, ok := ctx.Value(restrictionKey{}).([]string)
	return slices.Clone(scopes), ok
}

// Allows reports whether permission is within the caller's restriction.
// An unrestricted caller is limited only by its own permissions.
func Allows(ctx context.Context, permission string) bool {
	scopes, ok := ctx.Value(restrictionKey{}).([]string)
	return !ok || slices.Contains(scopes, permission)
}
