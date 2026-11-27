package application

import (
	"context"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/settings/ports"
	"github.com/stretchr/testify/require"
)

func TestPublicSiteSettingsReturnsPersistedThemeAndSafeDefault(t *testing.T) {
	query, err := NewPublicSiteSettingsQuery(siteThemeFinderFake{setting: domain.Setting{
		Key: domain.SiteThemeSettingKey, Value: string(domain.SiteThemeMidnight), Version: 2,
	}})
	require.NoError(t, err)
	settings, err := query.Execute(context.Background())
	require.NoError(t, err)
	require.Equal(t, domain.SiteThemeMidnight, settings.Theme)

	query, err = NewPublicSiteSettingsQuery(siteThemeFinderFake{err: ports.ErrNotFound})
	require.NoError(t, err)
	settings, err = query.Execute(context.Background())
	require.NoError(t, err)
	require.Equal(t, domain.DefaultSiteTheme, settings.Theme)
}

func TestPublicSiteSettingsRejectsCorruptPersistedTheme(t *testing.T) {
	query, err := NewPublicSiteSettingsQuery(siteThemeFinderFake{setting: domain.Setting{
		Key: domain.SiteThemeSettingKey, Value: "unexpected", Version: 1,
	}})
	require.NoError(t, err)
	_, err = query.Execute(context.Background())
	require.ErrorIs(t, err, domain.ErrInvalidSetting)
}

type siteThemeFinderFake struct {
	setting domain.Setting
	err     error
}

func (fake siteThemeFinderFake) Find(context.Context, string) (domain.Setting, error) {
	return fake.setting, fake.err
}
