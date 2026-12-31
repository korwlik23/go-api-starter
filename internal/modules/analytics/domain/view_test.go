package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizePathGivesAPageOneNameWithoutPersonalData(t *testing.T) {
	for raw, want := range map[string]string{
		"/": "/", "/about/": "/about", "/about?email=a@b.c": "/about", "/about#x": "/about",
		"/บริการ/สร้างบ้าน": "/บริการ/สร้างบ้าน", "//evil.example/x": "/evil.example/x",
	} {
		path, err := NormalizePath(raw)
		require.NoError(t, err, raw)
		require.Equal(t, want, path)
	}
	for _, raw := range []string{"", "about", "https://a.example/", "/a\nb", "/a\\b", "/\xff", "/" + strings.Repeat("ก", 512)} {
		_, err := NormalizePath(raw)
		require.ErrorIs(t, err, ErrInvalidView, raw)
	}
}

func TestIsAutomatedKnowsCrawlersAndToolsButNotBrowsers(t *testing.T) {
	for _, agent := range []string{
		"", " ", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "curl/8.1", "Mozilla/5.0 HeadlessChrome/120",
	} {
		require.True(t, IsAutomated(agent), agent)
	}
	for _, agent := range []string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 Version/19.0 Mobile/15E148 Safari/604.1",
	} {
		require.False(t, IsAutomated(agent), agent)
	}
}
