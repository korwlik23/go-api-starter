package application

import (
	"context"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/stretchr/testify/require"
)

func TestPublicSearchAsksForPublishedContentOnly(t *testing.T) {
	t.Parallel()
	store := newMemory()
	find, err := NewFindContent(store)
	require.NoError(t, err)

	page, err := find.Published(context.Background(), FindInput{AccountID: "a", LocaleID: "th", Text: " บ้าน "})
	require.NoError(t, err)
	require.True(t, page.HasMore)
	require.True(t, store.searched.PublishedOnly)
	require.Equal(t, defaultLimit, store.searched.Limit)
	require.Equal(t, []string{"บ้าน"}, store.searched.Query.Terms)

	_, err = find.All(context.Background(), FindInput{AccountID: "a", LocaleID: "th", Text: "บ้าน", Limit: 50, Offset: 500})
	require.NoError(t, err)
	require.False(t, store.searched.PublishedOnly)
	require.Equal(t, 500, store.searched.Offset)
}

func TestSearchRefusesUnboundedRequests(t *testing.T) {
	t.Parallel()
	find, err := NewFindContent(newMemory())
	require.NoError(t, err)
	for _, input := range []FindInput{
		{LocaleID: "th", Text: "บ้าน"}, {AccountID: "a", Text: "บ้าน"}, {AccountID: "a", LocaleID: "th", Text: "a"},
		{AccountID: "a", LocaleID: "th", Text: "บ้าน", Limit: 51}, {AccountID: "a", LocaleID: "th", Text: "บ้าน", Limit: -1},
		{AccountID: "a", LocaleID: "th", Text: "บ้าน", Offset: 501}, {AccountID: "a", LocaleID: "th", Text: "บ้าน", Offset: -1},
	} {
		_, err := find.Published(context.Background(), input)
		require.ErrorIs(t, err, domain.ErrInvalidQuery, "%+v", input)
	}
}

func TestRebuildExpiresTheIndexAndIsAudited(t *testing.T) {
	t.Parallel()
	store := newMemory()
	store.index["t"] = domain.Document{TranslationID: "t", Stamp: domain.Stamp{Version: 1, Format: 1}}
	manage, err := NewManageIndex(store, store, store)
	require.NoError(t, err)

	require.NoError(t, manage.Rebuild(context.Background(), Actor{UserID: "u", RequestID: "r"}))
	require.Equal(t, domain.Stamp{}, store.index["t"].Stamp)
	require.Equal(t, []AuditEvent{{Action: AuditIndexRebuild, Actor: Actor{UserID: "u", RequestID: "r"}}}, store.audited)
	require.ErrorIs(t, manage.Rebuild(context.Background(), Actor{}), ErrInvalidDependencies)

	summary, err := manage.Status(context.Background())
	require.NoError(t, err)
	require.Equal(t, ports.Summary{Translations: 3, Indexed: 1}, summary)
}
