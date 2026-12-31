package application

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTargetURLs(t *testing.T) {
	t.Parallel()

	for _, target := range []string{"https://hooks.example.com", "https://hooks.example.com:8443/a?b=c", "https://1.1.1.1/x"} {
		require.NoError(t, checkTargetURL(target, false), target)
	}
	for _, target := range []string{
		"", "hooks.example.com", "ftp://hooks.example.com", "https://", "http://hooks.example.com",
		"https://user:pass@hooks.example.com", "https://hooks.example.com/#part",
		"https://127.0.0.1/", "https://10.0.0.8/", "https://169.254.169.254/latest", "https://[::1]/", "https://[fd00::1]/",
		"https://hooks.example.com/" + strings.Repeat("a", 2048), "https://" + strings.Repeat("a.", 130) + "com",
	} {
		require.ErrorIs(t, checkTargetURL(target, false), ErrInvalidTarget, target)
	}
	require.NoError(t, checkTargetURL("http://hooks.example.com", true), "plain http is for development")
	require.ErrorIs(t, checkTargetURL("http://127.0.0.1", true), ErrInvalidTarget)
}
