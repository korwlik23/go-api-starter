package jwt

import "github.com/korwlik23/go-api-starter/internal/modular"

// PermissionIssueOwn is needed to trade a session or an API key for an access
// token. No token carries it, so a token cannot be traded for a newer one.
const PermissionIssueOwn = "jwt.tokens.issue.own"

func Permissions() []modular.Permission {
	return []modular.Permission{{Key: PermissionIssueOwn, Scope: modular.ScopeOwn, Tier: modular.TierOptional}}
}
