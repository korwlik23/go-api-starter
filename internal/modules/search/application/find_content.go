package application

import (
	"context"

	"github.com/korwlik23/go-api-starter/internal/modules/search/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/search/ports"
)

const (
	defaultLimit  = 10
	maximumLimit  = 50
	maximumOffset = 500
)

type FindInput struct {
	AccountID string
	LocaleID  string
	Text      string
	Limit     int
	Offset    int
}

type FindContent struct{ index ports.SearchIndex }

func NewFindContent(index ports.SearchIndex) (*FindContent, error) {
	if index == nil {
		return nil, ErrInvalidDependencies
	}
	return &FindContent{index: index}, nil
}

// Published searches what every visitor may read.
func (find *FindContent) Published(ctx context.Context, input FindInput) (ports.Page, error) {
	return find.search(ctx, input, true)
}

// All also finds drafts. The caller must have checked that the user may read them.
func (find *FindContent) All(ctx context.Context, input FindInput) (ports.Page, error) {
	return find.search(ctx, input, false)
}

func (find *FindContent) search(ctx context.Context, input FindInput, publishedOnly bool) (ports.Page, error) {
	if input.Limit == 0 {
		input.Limit = defaultLimit
	}
	if input.AccountID == "" || input.LocaleID == "" || input.Limit < 1 || input.Limit > maximumLimit ||
		input.Offset < 0 || input.Offset > maximumOffset {
		return ports.Page{}, domain.ErrInvalidQuery
	}
	query, err := domain.ParseQuery(input.Text)
	if err != nil {
		return ports.Page{}, err
	}
	return find.index.Query(ctx, ports.Search{
		AccountID: input.AccountID, LocaleID: input.LocaleID, Query: query,
		PublishedOnly: publishedOnly, Limit: input.Limit, Offset: input.Offset,
	})
}
