package domain

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var testNow = time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)

func TestNewFlagValidatesItsValues(t *testing.T) {
	t.Parallel()

	flag, err := NewFlag("checkout.new-form", Values{Description: "  New form ", Enabled: true, RolloutPercentage: 25, Public: true}, testNow)
	require.NoError(t, err)
	require.Equal(t, Flag{Key: "checkout.new-form", Description: "New form", Enabled: true, RolloutPercentage: 25, Public: true, Version: 1, UpdatedAt: testNow}, flag)

	for _, key := range []string{"", "Upper", "1digit", "a..b", "trailing-", "has space", "a:b", strings.Repeat("a", 65)} {
		_, err := NewFlag(key, Values{}, testNow)
		require.ErrorIs(t, err, ErrInvalidFlag, key)
	}
	for _, values := range []Values{
		{RolloutPercentage: -1}, {RolloutPercentage: 101},
		{Description: strings.Repeat("ก", 201)}, {Description: string([]byte{0xff})},
	} {
		_, err := NewFlag("valid", values, testNow)
		require.ErrorIs(t, err, ErrInvalidFlag)
	}
	_, err = NewFlag("valid", Values{Description: strings.Repeat("ก", 200)}, testNow)
	require.NoError(t, err)
}

func TestUpdateRequiresTheCurrentVersion(t *testing.T) {
	t.Parallel()

	flag, err := NewFlag("beta", Values{}, testNow)
	require.NoError(t, err)
	updated, err := flag.Update(Values{Enabled: true, RolloutPercentage: 100}, 1, testNow.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, int64(2), updated.Version)
	require.Equal(t, testNow.Add(time.Hour), updated.UpdatedAt)
	_, err = updated.Update(Values{}, 1, testNow)
	require.ErrorIs(t, err, ErrVersionConflict)
}

func TestEnabledForHonoursStateAndRollout(t *testing.T) {
	t.Parallel()

	require.False(t, Flag{Key: "f", Enabled: false, RolloutPercentage: 100}.EnabledFor("user"))
	require.False(t, Flag{Key: "f", Enabled: true, RolloutPercentage: 0}.EnabledFor("user"))
	require.True(t, Flag{Key: "f", Enabled: true, RolloutPercentage: 100}.EnabledFor(""))
	require.False(t, Flag{Key: "f", Enabled: true, RolloutPercentage: 99}.EnabledFor(""), "an unknown subject is never in a partial rollout")
}

func TestRolloutIsStableMonotonicAndRoughlyProportional(t *testing.T) {
	t.Parallel()

	quarter := Flag{Key: "checkout", Enabled: true, RolloutPercentage: 25}
	half := Flag{Key: "checkout", Enabled: true, RolloutPercentage: 50}
	on := 0
	for index := range 10_000 {
		subject := fmt.Sprintf("user-%d", index)
		if quarter.EnabledFor(subject) {
			on++
			require.True(t, half.EnabledFor(subject), "raising the percentage must not remove a subject")
		}
	}
	require.InDelta(t, 2_500, on, 250)
}

// These vectors are the contract for clients that evaluate public flags
// themselves. Changing them moves live users between variants.
func TestBucketVectors(t *testing.T) {
	t.Parallel()

	for _, vector := range []struct {
		key, subject string
		bucket       int
	}{{"checkout", "user-1", 71}, {"checkout", "user-2", 15}, {"checkout.new-form", "018f1f64-7b2a-7c10-8bf2-3c40d5f67585", 47}, {"beta", "ผู้ใช้", 57}} {
		require.Equal(t, vector.bucket, Bucket(vector.key, vector.subject), vector.subject)
	}
}
