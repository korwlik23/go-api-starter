package seed

import (
	"testing"

	revisionsapp "github.com/korwlik23/go-api-starter/internal/modules/publishing/application/revisions"
	"github.com/stretchr/testify/require"
)

func TestSeededRevisionsCanBeRestored(t *testing.T) {
	t.Parallel()

	for _, item := range demoContent {
		for _, tag := range []string{"th", "en", "ja", "ar"} {
			if !translationIncluded(item.Key, tag) {
				continue
			}
			_, hash, err := revisionsapp.Seal(seededSnapshot(item, tag, item.Status, "018f1f64-7b2a-7c10-8bf2-3c40d5f67580"))
			require.NoError(t, err, "%s:%s", item.Key, tag)
			require.Len(t, hash, 64)
		}
	}
}
