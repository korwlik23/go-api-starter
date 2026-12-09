package principal

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAllowsEverythingWithoutARestriction(t *testing.T) {
	t.Parallel()

	require.True(t, Allows(context.Background(), "cms.pages.read.account"))
	_, restricted := Restriction(context.Background())
	require.False(t, restricted)
}

func TestAllowsOnlyRestrictedPermissions(t *testing.T) {
	t.Parallel()

	ctx := WithRestriction(context.Background(), []string{"cms.pages.read.account"})

	require.True(t, Allows(ctx, "cms.pages.read.account"))
	require.False(t, Allows(ctx, "cms.pages.manage.account"))
	scopes, restricted := Restriction(ctx)
	require.True(t, restricted)
	require.Equal(t, []string{"cms.pages.read.account"}, scopes)
}

func TestAnEmptyRestrictionAllowsNothing(t *testing.T) {
	t.Parallel()

	ctx := WithRestriction(context.Background(), nil)

	require.False(t, Allows(ctx, "cms.pages.read.account"))
}

func TestRestrictionCannotBeWidenedLater(t *testing.T) {
	t.Parallel()

	ctx := WithRestriction(context.Background(), []string{"a.b.read.own"})
	ctx = WithRestriction(ctx, []string{"a.b.read.own", "a.b.manage.own"})

	require.False(t, Allows(ctx, "a.b.manage.own"))
	require.True(t, Allows(ctx, "a.b.read.own"))
}
