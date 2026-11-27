package application

import (
	"context"
	"errors"

	"github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/settings/ports"
)

var ErrInvalidPublicSiteSettingsQuery = errors.New("settings: invalid public site settings query")

type siteSettingFinder interface {
	Find(context.Context, string) (domain.Setting, error)
}

type SiteSettings struct {
	Theme domain.SiteTheme
}

type PublicSiteSettingsQuery struct{ repository siteSettingFinder }

func NewPublicSiteSettingsQuery(repository siteSettingFinder) (*PublicSiteSettingsQuery, error) {
	if repository == nil {
		return nil, ErrInvalidPublicSiteSettingsQuery
	}
	return &PublicSiteSettingsQuery{repository: repository}, nil
}

func (query *PublicSiteSettingsQuery) Execute(ctx context.Context) (SiteSettings, error) {
	if query == nil || query.repository == nil || ctx == nil {
		return SiteSettings{}, ErrInvalidPublicSiteSettingsQuery
	}
	setting, err := query.repository.Find(ctx, domain.SiteThemeSettingKey)
	if errors.Is(err, ports.ErrNotFound) {
		return SiteSettings{Theme: domain.DefaultSiteTheme}, nil
	}
	if err != nil {
		return SiteSettings{}, err
	}
	if setting.Key != domain.SiteThemeSettingKey || setting.Version < 1 ||
		domain.ValidateValue(setting.Key, setting.Value) != nil {
		return SiteSettings{}, domain.ErrInvalidSetting
	}
	return SiteSettings{Theme: domain.SiteTheme(setting.Value)}, nil
}
