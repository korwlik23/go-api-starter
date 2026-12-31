package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func oidcSettings() OIDCConfig {
	return OIDCConfig{
		Providers: []string{"google", "company"},
		Issuers:   "google=https://accounts.google.com, company=https://sso.example.com/realms/main",
		ClientIDs: "google=g-id,company=c-id", ClientSecrets: "google=g-secret==,company=c-secret",
		DisplayNames: "google=Google",
	}
}

func TestOIDCProvidersJoinTheirLists(t *testing.T) {
	t.Parallel()

	providers, err := ParseOIDCProviders(oidcSettings())
	require.NoError(t, err)
	require.Equal(t, []OIDCProvider{
		{ID: "google", Name: "Google", Issuer: "https://accounts.google.com", ClientID: "g-id", ClientSecret: "g-secret=="},
		{ID: "company", Name: "company", Issuer: "https://sso.example.com/realms/main", ClientID: "c-id", ClientSecret: "c-secret"},
	}, providers)
	providers, err = ParseOIDCProviders(OIDCConfig{})
	require.NoError(t, err)
	require.Empty(t, providers)
}

func TestOIDCSettingsAreRefusedWithoutShowingSecrets(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*OIDCConfig){
		"no secret":         func(cfg *OIDCConfig) { cfg.ClientSecrets = "google=topsecret" },
		"unknown provider":  func(cfg *OIDCConfig) { cfg.ClientSecrets = "other=topsecret" },
		"no separator":      func(cfg *OIDCConfig) { cfg.ClientSecrets = "topsecret" },
		"given twice":       func(cfg *OIDCConfig) { cfg.ClientSecrets = "google=topsecret,google=topsecret" },
		"plain http":        func(cfg *OIDCConfig) { cfg.Issuers = "google=http://accounts.google.com,company=https://a.b" },
		"issuer with query": func(cfg *OIDCConfig) { cfg.Issuers = "google=https://accounts.google.com?a=b,company=https://a.b" },
		"bad name":          func(cfg *OIDCConfig) { cfg.Providers = []string{"Google"} },
		"same name twice":   func(cfg *OIDCConfig) { cfg.Providers = []string{"google", "google"} },
	} {
		cfg := oidcSettings()
		change(&cfg)
		_, err := ParseOIDCProviders(cfg)
		require.Error(t, err, name)
		require.NotContains(t, err.Error(), "topsecret", name)
		require.NoError(t, validateOIDCConfig(Config{OIDC: cfg}), "the module is off")
		require.Error(t, validateOIDCConfig(Config{OIDC: cfg, Modules: ModulesConfig{Enabled: []string{"oidc"}}}), name)
	}
}
