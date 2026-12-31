// Package jwt is the optional module for short-lived access tokens, for clients
// that cannot keep a cookie. It is off unless MODULES_ENABLED lists jwt.
package jwt

import "github.com/korwlik23/go-api-starter/internal/modular"

func Manifest() modular.Manifest {
	return modular.Manifest{
		ID: "jwt", Tier: modular.TierOptional, Disableable: true,
		Dependencies:         []string{"identity", "accounts", "authorization"},
		RequiredCapabilities: []string{"identity.sessions", "authorization.evaluate"},
		ProvidedCapabilities: []string{"jwt.bearer"},
		Permissions:          Permissions(),
		Routes: []modular.Route{
			{Method: "POST", Path: "/api/v1/auth/tokens", Permission: PermissionIssueOwn},
			{Method: "GET", Path: "/api/v1/auth/jwks"},
		},
		Health: []modular.HealthContributor{{ID: "jwt.bearer", Critical: false}},
	}
}
