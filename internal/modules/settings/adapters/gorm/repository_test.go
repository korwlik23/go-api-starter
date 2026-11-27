package gorm

import (
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
	"github.com/stretchr/testify/require"
)

func TestFromRecordRejectsUnsupportedPersistedTheme(t *testing.T) {
	_, err := fromRecord(settingRecord{Key: domain.SiteThemeSettingKey, Value: "forged", Version: 1})
	require.ErrorIs(t, err, domain.ErrInvalidSetting)

	setting, err := fromRecord(settingRecord{Key: domain.SiteThemeSettingKey, Value: string(domain.SiteThemeEditorial), Version: 2})
	require.NoError(t, err)
	require.Equal(t, string(domain.SiteThemeEditorial), setting.Value)
}
