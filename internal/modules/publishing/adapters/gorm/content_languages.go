package gorm

import (
	"errors"
	"fmt"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	gormdb "gorm.io/gorm"
)

func createItem(db *gormdb.DB, accountID, contentID any, item publishingdomain.ContentItem) error {
	if err := db.Table("content_items").Create(map[string]any{
		"id":          contentID,
		"account_id":  accountID,
		"kind":        item.Kind,
		"content_key": item.ContentKey,
		"status":      item.Status,
		"version":     item.Version,
		"created_at":  item.CreatedAt,
		"updated_at":  item.UpdatedAt,
	}).Error; err != nil {
		return contentWriteError("create content item", err)
	}
	return nil
}

// joinItem checks that a new language belongs to the item it names.
func joinItem(db *gormdb.DB, accountID, contentID any, command ports.CreateContentCommand) error {
	exists, err := touchItem(db, accountID, contentID, command.Item.UpdatedAt)
	if err != nil {
		return err
	}
	if !exists {
		return ports.ErrContentNotFound
	}
	var found struct {
		Kind       string `gorm:"column:kind"`
		ContentKey string `gorm:"column:content_key"`
	}
	err = db.Table("content_items").Select("kind", "content_key").Where("account_id = ? AND id = ?", accountID, contentID).Take(&found).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return ports.ErrContentNotFound
	}
	if err != nil {
		return fmt.Errorf("read content item: %w", err)
	}
	if found.Kind != string(command.Item.Kind) || found.ContentKey != command.Item.ContentKey {
		return ports.ErrContentNotFound
	}
	return nil
}

// reviveTranslation writes a language again after it was deleted. It keeps its
// ID, so its history stays connected.
func reviveTranslation(db *gormdb.DB, contentID, localeID any, values map[string]any) (int64, error) {
	change := make(map[string]any, len(values)+2)
	for column, value := range values {
		change[column] = value
	}
	for _, column := range []string{"id", "account_id", "content_id", "locale_id", "created_at"} {
		delete(change, column)
	}
	change["version"], change["deleted_at"], change["published_at"] = gormdb.Expr("version + ?", 1), nil, nil
	result := db.Table("content_translations").
		Where("account_id = ? AND content_id = ? AND locale_id = ? AND deleted_at IS NOT NULL", values["account_id"], contentID, localeID).
		Updates(change)
	if result.Error != nil {
		return 0, contentWriteError("write content translation again", result.Error)
	}
	return result.RowsAffected, nil
}
