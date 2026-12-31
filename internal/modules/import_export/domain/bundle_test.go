package domain

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestABundleSurvivesReformattingButNotChanges(t *testing.T) {
	t.Parallel()

	content, checksum, err := Seal(Sections{"content": {json.RawMessage(`{"title":"<สวัสดี> & co"}`)}}, time.Now())
	require.NoError(t, err)
	var pretty bytes.Buffer
	require.NoError(t, json.Indent(&pretty, content, "", "  "))
	for _, file := range [][]byte{content, pretty.Bytes()} {
		sections, found, err := Open(file)
		require.NoError(t, err)
		require.Equal(t, checksum, found)
		require.Len(t, sections["content"], 1)
	}

	_, _, err = Open([]byte(strings.Replace(string(content), "co", "Co", 1)))
	require.ErrorIs(t, err, ErrBundleDamaged)
	_, _, err = Open([]byte(strings.Replace(string(content), `"version":1`, `"version":2`, 1)))
	require.ErrorIs(t, err, ErrBundleVersion)
	for _, file := range []string{"", "[]", `{"format":"other"}`} {
		_, _, err = Open([]byte(file))
		require.ErrorIs(t, err, ErrInvalidBundle, file)
	}
	_, _, err = Open(make([]byte, MaxBundleBytes+1))
	require.ErrorIs(t, err, ErrBundleTooLarge)
}
