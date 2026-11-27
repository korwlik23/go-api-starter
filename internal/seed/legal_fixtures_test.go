package seed

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLegalDemoFixturesArePublishedAndLocalizedInThaiEnglishAndArabic(t *testing.T) {
	wantTitles := map[string]map[string]string{
		"privacy": {"th": "ประกาศความเป็นส่วนตัว (ตัวอย่าง)", "en": "Privacy notice (demo)", "ar": "إشعار الخصوصية (تجريبي)"},
		"terms":   {"th": "ข้อกำหนดการใช้งาน (ตัวอย่าง)", "en": "Terms of use (demo)", "ar": "شروط الاستخدام (تجريبية)"},
	}
	for _, key := range []string{"privacy", "terms"} {
		var page *contentFixture
		for index := range demoContent {
			if demoContent[index].Key == key {
				page = &demoContent[index]
				break
			}
		}
		require.NotNil(t, page, key)
		require.Equal(t, "page", page.Kind)
		require.Equal(t, "published", page.Status)
		for _, locale := range []string{"th", "en", "ar"} {
			require.True(t, translationIncluded(key, locale), key+":"+locale)
			require.Equal(t, wantTitles[key][locale], contentTitle(key, locale), key+":"+locale+" title")
			require.Contains(t, contentBody(key, locale), map[string]string{"th": "ตัวอย่าง", "en": "demo", "ar": "تجريبي"}[locale], key+":"+locale+" body")
			require.Equal(t, "/"+locale+"/"+key, contentPath(key, locale))
		}
	}
}

func TestLegalDemoFixtureIDsAreStableForRepeatableSeeds(t *testing.T) {
	first := NewIDs()
	second := NewIDs()
	for _, key := range []string{"privacy", "terms"} {
		require.Equal(t, first.Content(key), second.Content(key))
		for _, locale := range []string{"th", "en", "ar"} {
			require.Equal(t, first.Translation(key, locale), second.Translation(key, locale))
		}
	}
}

func TestProductionRejectsDemoCMSSeedProfile(t *testing.T) {
	_, err := ParseConfig(func(key string) (string, bool) {
		values := map[string]string{"APP_ENV": "production", "SEED_PROFILE": string(ProfileDemoCMS)}
		value, ok := values[key]
		return value, ok
	})
	require.ErrorIs(t, err, ErrProductionForbidden)
}
