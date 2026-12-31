package config

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// OIDCConfig is needed only while the oidc module is enabled. Each list is
// written as "<provider>=<value>,<provider>=<value>", so a deployment passes
// the same few variables whatever its providers are called.
type OIDCConfig struct {
	Providers     []string
	Issuers       string
	ClientIDs     string
	ClientSecrets string
	DisplayNames  string
	// LinkByEmail lets a first sign-in claim the active account with the same
	// address when the provider says it verified that address.
	LinkByEmail bool
}

type OIDCProvider struct {
	ID           string
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string
}

const maximumOIDCProviders = 8

var oidcProviderID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ParseOIDCProviders joins the lists into one entry per provider. Errors name
// the setting and never its value.
func ParseOIDCProviders(cfg OIDCConfig) ([]OIDCProvider, error) {
	if len(cfg.Providers) > maximumOIDCProviders {
		return nil, invalidKeyError("OIDC_PROVIDERS", "lists too many providers")
	}
	for index, id := range cfg.Providers {
		if !oidcProviderID.MatchString(id) || slices.Contains(cfg.Providers[:index], id) {
			return nil, invalidKeyError("OIDC_PROVIDERS", "must list different names of lowercase letters, digits and hyphens")
		}
	}
	lists := make(map[string]map[string]string, 4)
	for key, serialized := range map[string]string{
		"OIDC_ISSUERS": cfg.Issuers, "OIDC_CLIENT_IDS": cfg.ClientIDs,
		"OIDC_CLIENT_SECRETS": cfg.ClientSecrets, "OIDC_DISPLAY_NAMES": cfg.DisplayNames,
	} {
		values, err := parseOIDCList(key, serialized, cfg.Providers)
		if err != nil {
			return nil, err
		}
		lists[key] = values
	}
	providers := make([]OIDCProvider, 0, len(cfg.Providers))
	for _, id := range cfg.Providers {
		for _, key := range []string{"OIDC_ISSUERS", "OIDC_CLIENT_IDS", "OIDC_CLIENT_SECRETS"} {
			if lists[key][id] == "" {
				return nil, invalidKeyError(key, "has no value for provider "+id)
			}
		}
		provider := OIDCProvider{
			ID: id, Name: lists["OIDC_DISPLAY_NAMES"][id], Issuer: lists["OIDC_ISSUERS"][id],
			ClientID: lists["OIDC_CLIENT_IDS"][id], ClientSecret: lists["OIDC_CLIENT_SECRETS"][id],
		}
		if provider.Name == "" {
			provider.Name = id
		}
		if len(provider.Name) > 64 {
			return nil, invalidKeyError("OIDC_DISPLAY_NAMES", "has a name that is too long")
		}
		if !validOIDCIssuer(provider.Issuer) {
			return nil, invalidKeyError("OIDC_ISSUERS", "must contain https addresses without a query")
		}
		providers = append(providers, provider)
	}
	return providers, nil
}

func parseOIDCList(key, serialized string, providers []string) (map[string]string, error) {
	values := make(map[string]string)
	for entry := range strings.SplitSeq(serialized, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		id, value, found := strings.Cut(entry, "=")
		id, value = strings.TrimSpace(id), strings.TrimSpace(value)
		if _, duplicate := values[id]; !found || value == "" || duplicate || !slices.Contains(providers, id) {
			return nil, invalidKeyError(key, "must be written as <provider>=<value> for providers in OIDC_PROVIDERS")
		}
		values[id] = value
	}
	return values, nil
}

func validOIDCIssuer(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil &&
		parsed.RawQuery == "" && parsed.Fragment == "" && len(value) <= 255
}

func validateOIDCConfig(cfg Config) error {
	if !slices.Contains(cfg.Modules.Enabled, "oidc") {
		return nil
	}
	_, err := ParseOIDCProviders(cfg.OIDC)
	return err
}
