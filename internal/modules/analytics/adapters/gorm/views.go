// Package gorm keeps daily page view totals in the application's SQL database.
package gorm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	viewTable = "analytics_page_views"
	dayFormat = "2006-01-02"
)

var ErrInvalidRepository = errors.New("analytics: invalid repository")

type Views struct{ connections database.ConnectionProvider }

func NewViews(connections database.ConnectionProvider) (*Views, error) {
	if connections == nil {
		return nil, ErrInvalidRepository
	}
	return &Views{connections: connections}, nil
}

func (views *Views) Add(ctx context.Context, view ports.View, maximumPages int64) error {
	db, account, err := views.account(ctx, view.AccountID)
	if err != nil {
		return err
	}
	day := view.Day.Format(dayFormat)
	more := gormdb.Expr(viewTable + ".views + 1")
	// Nearly every view is of a page already seen today, which one update settles.
	updated := db.Table(viewTable).Where("account_id = ? AND day = ? AND locale = ? AND path = ?", account, day, view.Locale, view.Path).
		Update("views", more)
	if updated.Error != nil {
		return fmt.Errorf("count page view: %w", updated.Error)
	}
	if updated.RowsAffected > 0 {
		return nil
	}
	var pages int64
	if err := db.Table(viewTable).Where("account_id = ? AND day = ?", account, day).Count(&pages).Error; err != nil {
		return fmt.Errorf("count pages of a day: %w", err)
	}
	path := view.Path
	if pages >= maximumPages {
		path = domain.OtherPages
	}
	// Someone else may have added the same page meanwhile; then this adds to it.
	err = db.Table(viewTable).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "account_id"}, {Name: "day"}, {Name: "locale"}, {Name: "path"}},
		DoUpdates: clause.Assignments(map[string]any{"views": more}),
	}).Create(map[string]any{"account_id": account, "day": day, "locale": view.Locale, "path": path, "views": 1}).Error
	if err != nil {
		return fmt.Errorf("add page view: %w", err)
	}
	return nil
}

func (views *Views) Days(ctx context.Context, period ports.Range) ([]ports.DayTotal, error) {
	query, err := views.within(ctx, period)
	if err != nil {
		return nil, err
	}
	var days []ports.DayTotal
	if err := query.Select("day, SUM(views) AS views").Group("day").Order("day").Scan(&days).Error; err != nil {
		return nil, fmt.Errorf("read views per day: %w", err)
	}
	return days, nil
}

func (views *Views) Pages(ctx context.Context, period ports.Range, limit int) ([]ports.PageTotal, error) {
	query, err := views.within(ctx, period)
	if err != nil {
		return nil, err
	}
	var pages []ports.PageTotal
	if err := query.Select("locale, path, SUM(views) AS views").Group("locale, path").
		Order("SUM(views) DESC, path, locale").Limit(limit).Scan(&pages).Error; err != nil {
		return nil, fmt.Errorf("read views per page: %w", err)
	}
	return pages, nil
}

func (views *Views) DeleteBefore(ctx context.Context, day time.Time, limit int) (int64, error) {
	db, err := views.connections.Connection(ctx)
	if err != nil {
		return 0, err
	}
	statement := "DELETE FROM " + viewTable + " WHERE day < ? LIMIT ?"
	if db.Name() == "postgres" {
		statement = "DELETE FROM " + viewTable + " WHERE ctid IN (SELECT ctid FROM " + viewTable + " WHERE day < ? LIMIT ?)"
	}
	deleted := db.Exec(statement, day.Format(dayFormat), limit)
	if deleted.Error != nil {
		return 0, fmt.Errorf("delete old page views: %w", deleted.Error)
	}
	return deleted.RowsAffected, nil
}

func (views *Views) within(ctx context.Context, period ports.Range) (*gormdb.DB, error) {
	db, account, err := views.account(ctx, period.AccountID)
	if err != nil {
		return nil, err
	}
	return db.Table(viewTable).Where("account_id = ? AND day BETWEEN ? AND ?", account, period.From.Format(dayFormat), period.To.Format(dayFormat)), nil
}

func (views *Views) account(ctx context.Context, id string) (*gormdb.DB, any, error) {
	db, err := views.connections.Connection(ctx)
	if err != nil {
		return nil, nil, err
	}
	account, err := databaseid.Encode(db.Name(), id)
	if err != nil {
		return nil, nil, ErrInvalidRepository
	}
	return db, account, nil
}

var _ ports.Views = (*Views)(nil)
