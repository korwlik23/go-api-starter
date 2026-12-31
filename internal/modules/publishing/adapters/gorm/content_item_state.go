package gorm

import (
	"fmt"
	"time"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Every language of a content has its own status. The status of the item sums
// them up, so that one published language makes the item public.

// touchItem raises the version of the item. Writers call it first: the row lock
// makes them wait for each other, so none of them sums up old states.
func touchItem(db *gormdb.DB, accountID, contentID any, updatedAt time.Time) (bool, error) {
	result := db.Table("content_items").
		Where("account_id = ? AND id = ? AND deleted_at IS NULL", accountID, contentID).
		Updates(map[string]any{"version": gormdb.Expr("version + ?", 1), "updated_at": updatedAt})
	if result.Error != nil {
		return false, fmt.Errorf("update content item: %w", result.Error)
	}
	return result.RowsAffected == 1, nil
}

// sumUpItem stores the status of the item after a translation changed. An item
// without languages is deleted.
func sumUpItem(db *gormdb.DB, accountID, contentID any, updatedAt time.Time) (publishingdomain.Status, error) {
	var statuses []publishingdomain.Status
	if err := db.Table("content_translations").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("account_id = ? AND content_id = ? AND deleted_at IS NULL", accountID, contentID).
		Pluck("status", &statuses).Error; err != nil {
		return "", fmt.Errorf("read content translation states: %w", err)
	}
	status := itemStatus(statuses)
	change := map[string]any{"status": status}
	if len(statuses) == 0 {
		change = map[string]any{"deleted_at": updatedAt}
	}
	if err := db.Table("content_items").
		Where("account_id = ? AND id = ? AND deleted_at IS NULL", accountID, contentID).
		Updates(change).Error; err != nil {
		return "", fmt.Errorf("sum up content item: %w", err)
	}
	return status, nil
}

func itemStatus(statuses []publishingdomain.Status) publishingdomain.Status {
	for _, candidate := range []publishingdomain.Status{
		publishingdomain.StatusPublished, publishingdomain.StatusScheduled,
		publishingdomain.StatusReview, publishingdomain.StatusDraft,
	} {
		for _, status := range statuses {
			if status == candidate {
				return candidate
			}
		}
	}
	return publishingdomain.StatusArchived
}
