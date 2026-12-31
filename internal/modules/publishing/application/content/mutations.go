package content

import (
	"context"
	"errors"
	"time"

	publishingdomain "github.com/korwlik23/go-api-starter/internal/modules/publishing/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
	"github.com/korwlik23/go-api-starter/internal/platform/events"
)

var ErrInvalidContentMutation = errors.New("publishing: invalid content mutation")

type ContentAuditEvent struct {
	ActorUserID   string
	AccountID     string
	RequestID     string
	Action        string
	ContentID     string
	TranslationID string
	Version       int64
	Data          map[string]any
}

type ContentAuditor interface {
	RecordContentChange(context.Context, ContentAuditEvent) error
}

// ContentHistory records texts inside the transaction of a change.
type ContentHistory interface {
	RecordBefore(ctx context.Context, accountID, contentID, translationID, localeID, actorUserID string) error
	RecordSaved(ctx context.Context, saved ports.ContentDetail, actorUserID, changeSummary string) error
}

type ContentMutationDependencies struct {
	Repository   ports.ContentCommandRepository
	Transactions database.Transactor
	Auditor      ContentAuditor
	// Events and States belong together: an event depends on the state that the
	// write replaces.
	Events events.Publisher
	States ports.TranslationStateReader
	// History is optional. It keeps every saved text.
	History ContentHistory
	NewID   func() (string, error)
	Now     func() time.Time
}

// previousState reads the translation inside the transaction of a write. The
// version check of the write fails if the translation changes after this read.
func (service *ContentMutations) previousState(
	ctx context.Context,
	accountID, translationID string,
) (ports.TranslationState, error) {
	if service.dependencies.States == nil {
		return ports.TranslationState{}, nil
	}
	return service.dependencies.States.TranslationState(ctx, accountID, translationID)
}

type ContentMutations struct {
	dependencies ContentMutationDependencies
}

func NewContentMutations(
	dependencies ContentMutationDependencies,
) (*ContentMutations, error) {
	if dependencies.Repository == nil ||
		dependencies.Auditor == nil ||
		dependencies.NewID == nil ||
		dependencies.Now == nil ||
		(dependencies.Events == nil) != (dependencies.States == nil) {
		return nil, ErrInvalidContentMutation
	}
	return &ContentMutations{dependencies: dependencies}, nil
}

const maxChangeSummary = 1000

type CreateInput struct {
	// ContentID adds a language to existing content. Kind and key must match it.
	ContentID   string
	AccountID   string
	ActorUserID string
	RequestID   string
	Kind        publishingdomain.Kind
	ContentKey  string
	Locale      string
	Slug        string
	Path        string
	Title       string
	Excerpt     string
	Blocks      []publishingdomain.Block
	SEO         publishingdomain.SEOFields
	GEO         publishingdomain.GEOFields
	AEO         publishingdomain.AEOFields
	// ChangeSummary tells readers of the history why the text changed.
	ChangeSummary string
}

type UpdateInput struct {
	AccountID       string
	ActorUserID     string
	RequestID       string
	ContentID       string
	TranslationID   string
	ExpectedVersion int64
	Locale          string
	Slug            string
	Path            string
	Title           string
	Excerpt         string
	Blocks          []publishingdomain.Block
	SEO             publishingdomain.SEOFields
	GEO             publishingdomain.GEOFields
	AEO             publishingdomain.AEOFields
	ChangeSummary   string
}

type DeleteInput struct {
	AccountID       string
	ActorUserID     string
	RequestID       string
	ContentID       string
	TranslationID   string
	LocaleID        string
	ExpectedVersion int64
}

func (service *ContentMutations) runMutation(
	ctx context.Context,
	operation func(context.Context) error,
) error {
	if service.dependencies.Transactions == nil {
		return operation(ctx)
	}
	return service.dependencies.Transactions.WithinTransaction(ctx, operation)
}

func (service *ContentMutations) recordSaved(ctx context.Context, saved ports.ContentDetail, actorUserID, changeSummary string) error {
	if service.dependencies.History == nil {
		return nil
	}
	return service.dependencies.History.RecordSaved(ctx, saved, actorUserID, changeSummary)
}
