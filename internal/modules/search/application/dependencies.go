// Package application keeps the search index in step with the content and
// answers searches.
package application

import (
	"context"
	"errors"
)

var ErrInvalidDependencies = errors.New("search: invalid dependencies")

const AuditIndexRebuild = "search.index.rebuild"

type Actor struct{ UserID, RequestID string }

type AuditEvent struct {
	Action string
	Actor  Actor
}

type Auditor interface {
	RecordSearchEvent(context.Context, AuditEvent) error
}
