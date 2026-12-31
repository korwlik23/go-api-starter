package app

import (
	"fmt"
	"sync"
	"testing"
	"time"

	searchgorm "github.com/korwlik23/go-api-starter/internal/modules/search/adapters/gorm"
	searchapp "github.com/korwlik23/go-api-starter/internal/modules/search/application"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	"github.com/stretchr/testify/require"
)

// Several API instances index the same content while it changes. Whatever order
// they finish in, the index must end with the newest text.
func TestIndexingAtTheSameTimeKeepsTheNewestText(t *testing.T) {
	client, db := startCMS(t)
	page := client.createPage(t, "busy")
	transactions, err := database.NewTransactionManager(db)
	require.NoError(t, err)
	source, err := searchgorm.NewContentSource(transactions)
	require.NoError(t, err)
	index, err := searchgorm.NewIndex(transactions)
	require.NoError(t, err)
	work, err := searchapp.NewSyncContent(source, index, index, transactions, time.Now)
	require.NoError(t, err)
	var owner struct {
		AccountID databaseid.ID `gorm:"column:account_id"`
	}
	require.NoError(t, db.Table("content_items").Select("account_id").Take(&owner).Error)
	ref := ports.ContentRef{AccountID: owner.AccountID.String(), ContentID: page.ContentID}

	var workers sync.WaitGroup
	failures := make(chan error, 64)
	for round := range 8 {
		require.NoError(t, db.Exec("UPDATE content_translations SET title = ?, version = version + 1 WHERE path = '/busy'", fmt.Sprintf("รุ่น%d", round)).Error)
		for range 4 {
			workers.Go(func() {
				if err := work.Execute(t.Context(), ref); err != nil {
					failures <- err
				}
			})
		}
	}
	workers.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	var titles []string
	require.NoError(t, db.Table("search_documents").Pluck("title_text", &titles).Error)
	require.Equal(t, []string{"รุ่น7"}, titles)
	var orphans int64
	require.NoError(t, db.Table("search_grams").Where("gram = ?", "น6").Count(&orphans).Error)
	require.Zero(t, orphans, "pieces of older text are gone")
}
