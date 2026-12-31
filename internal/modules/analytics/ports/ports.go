// Package ports defines what analytics needs from storage.
package ports

import (
	"context"
	"time"
)

type View struct {
	AccountID string
	Day       time.Time
	Locale    string
	Path      string
}

type Range struct {
	AccountID string
	From, To  time.Time
}

type DayTotal struct {
	Day   time.Time
	Views int64
}

type PageTotal struct {
	Locale, Path string
	Views        int64
}

type Views interface {
	// Add counts one view. Beyond maximumPages different pages a day it counts
	// under domain.OtherPages.
	Add(ctx context.Context, view View, maximumPages int64) error
	Days(context.Context, Range) ([]DayTotal, error)
	Pages(ctx context.Context, period Range, limit int) ([]PageTotal, error)
	// DeleteBefore removes at most limit rows and tells how many it removed.
	DeleteBefore(ctx context.Context, day time.Time, limit int) (int64, error)
}
