// Package sections connects transfers to the modules that own the data. Reads
// and writes go through the use cases of those modules, so an import follows
// the same rules, audit and events as a person at a screen.
package sections

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/ports"
	localizationdomain "github.com/korwlik23/go-api-starter/internal/modules/localization/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/databaseid"
	gormdb "gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	pageSize      = 100
	changeSummary = "Imported"
)

type LocaleReader interface {
	ListEnabled(ctx context.Context) ([]localizationdomain.Locale, error)
}

// Source is what every section reads from.
type Source struct {
	Connections database.ConnectionProvider
	Locales     LocaleReader
}

func (source Source) localeID(ctx context.Context, tag string) (string, error) {
	locales, err := source.Locales.ListEnabled(ctx)
	if err != nil {
		return "", err
	}
	for _, locale := range locales {
		if locale.Tag == tag {
			return locale.ID, nil
		}
	}
	return "", ports.Problem(domain.NoteLocaleMissing)
}

// match names one live row by its columns. Columns that hold IDs end in "id".
type match map[string]string

// findID answers "" when there is no such row.
func (source Source) findID(ctx context.Context, table string, where match) (string, error) {
	db, err := source.Connections.Connection(ctx)
	if err != nil {
		return "", err
	}
	query := db.Table(table).Select("id").Where("deleted_at IS NULL")
	for column, value := range where {
		var encoded any = value
		if column == "id" || column == "account_id" || column == "locale_id" || column == "content_id" {
			if encoded, err = databaseid.Encode(db.Dialector.Name(), value); err != nil {
				return "", ports.Problem(domain.NoteInvalid)
			}
		}
		query = query.Where(clause.Eq{Column: clause.Column{Name: column}, Value: encoded})
	}
	var found struct {
		ID databaseid.ID `gorm:"column:id"`
	}
	err = query.Take(&found).Error
	if errors.Is(err, gormdb.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find %s: %w", table, err)
	}
	return found.ID.String(), nil
}

func decode[T any](entry json.RawMessage) (T, error) {
	var value T
	// No database column can hold a NUL character.
	if bytes.Contains(entry, []byte(`\u0000`)) {
		return value, ports.Problem(domain.NoteInvalid)
	}
	decoder := json.NewDecoder(bytes.NewReader(entry))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return value, ports.Problem(domain.NoteInvalid)
	}
	return value, nil
}

func encodeAll[T any](values []T) ([]json.RawMessage, error) {
	entries := make([]json.RawMessage, 0, len(values))
	for _, value := range values {
		entry, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// compared answers unchanged or conflict for an entry that exists.
func compared(item domain.ReportItem, wanted, current any) (domain.ReportItem, error) {
	left, err := json.Marshal(wanted)
	if err != nil {
		return item, err
	}
	right, err := json.Marshal(current)
	if err != nil {
		return item, err
	}
	item.Outcome = domain.OutcomeConflict
	if bytes.Equal(left, right) {
		item.Outcome, item.Note = domain.OutcomeUnchanged, ""
	}
	return item, nil
}

// refusal turns an error that the entry itself caused into a problem.
func refusal(err error, invalid ...error) error {
	if err == nil {
		return nil
	}
	if database.IsDuplicateKey(err) {
		return ports.Problem(domain.NoteAddressTaken)
	}
	for _, candidate := range invalid {
		if errors.Is(err, candidate) {
			return ports.Problem(domain.NoteInvalid)
		}
	}
	return err
}
