// Package http serves exports and imports to Admin.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	accountports "github.com/korwlik23/go-api-starter/internal/modules/accounts/ports"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/application"
	"github.com/korwlik23/go-api-starter/internal/modules/import_export/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

type service interface {
	List(ctx context.Context, accountID string, kind domain.Kind) ([]domain.Transfer, error)
	StartExport(ctx context.Context, actor domain.Actor) (domain.Transfer, error)
	ExportFile(ctx context.Context, accountID, id string) (domain.Transfer, error)
	ReviewImport(ctx context.Context, actor domain.Actor, content []byte) (domain.Transfer, error)
	Import(ctx context.Context, accountID, id string) (domain.Transfer, error)
	ConfirmImport(ctx context.Context, actor domain.Actor, id string, overwrite bool) (domain.Transfer, error)
}

type accountResolver interface {
	Execute(ctx context.Context, userID string) (accountports.ResolvedAccount, error)
}

type Handler struct {
	service  service
	accounts accountResolver
}

func NewHandler(service service, accounts accountResolver) (*Handler, error) {
	if service == nil || accounts == nil {
		return nil, application.ErrInvalidDependencies
	}
	return &Handler{service: service, accounts: accounts}, nil
}

type transferResponse struct {
	ID        string         `json:"id"`
	Status    domain.Status  `json:"status"`
	Overwrite bool           `json:"overwrite"`
	Checksum  string         `json:"checksum"`
	Failure   string         `json:"failure"`
	Totals    map[string]int `json:"totals"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	ExpiresAt time.Time      `json:"expires_at"`
}

type importResponse struct {
	transferResponse
	Report domain.Report `json:"report"`
}

func (handler *Handler) ListExports(ctx *gin.Context) { handler.list(ctx, domain.KindExport) }
func (handler *Handler) ListImports(ctx *gin.Context) { handler.list(ctx, domain.KindImport) }

func (handler *Handler) list(ctx *gin.Context, kind domain.Kind) {
	actor, ok := handler.actor(ctx)
	if !ok {
		return
	}
	transfers, err := handler.service.List(ctx.Request.Context(), actor.AccountID, kind)
	if err != nil {
		writeError(ctx, err)
		return
	}
	items := make([]transferResponse, 0, len(transfers))
	for _, transfer := range transfers {
		items = append(items, responseOf(transfer))
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, gin.H{"items": items})
}

func (handler *Handler) StartExport(ctx *gin.Context) {
	actor, ok := handler.actor(ctx)
	if !ok {
		return
	}
	transfer, err := handler.service.StartExport(ctx.Request.Context(), actor)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusAccepted, responseOf(transfer))
}

func (handler *Handler) Download(ctx *gin.Context) {
	actor, ok := handler.actor(ctx)
	if !ok {
		return
	}
	transfer, err := handler.service.ExportFile(ctx.Request.Context(), actor.AccountID, ctx.Param("transfer_id"))
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Content-Disposition", `attachment; filename="export-`+transfer.CreatedAt.Format("20060102-150405")+`.json"`)
	ctx.Data(nethttp.StatusOK, "application/json", transfer.Bundle)
}

func (handler *Handler) Review(ctx *gin.Context) {
	actor, ok := handler.actor(ctx)
	if !ok {
		return
	}
	content, err := io.ReadAll(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, domain.MaxBundleBytes))
	if err != nil {
		var tooLarge *nethttp.MaxBytesError
		if errors.As(err, &tooLarge) {
			err = domain.ErrBundleTooLarge
		} else {
			err = domain.ErrInvalidBundle
		}
		writeError(ctx, err)
		return
	}
	transfer, err := handler.service.ReviewImport(ctx.Request.Context(), actor, content)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusCreated, importResponse{responseOf(transfer), transfer.Report})
}

func (handler *Handler) Import(ctx *gin.Context) {
	actor, ok := handler.actor(ctx)
	if !ok {
		return
	}
	transfer, err := handler.service.Import(ctx.Request.Context(), actor.AccountID, ctx.Param("transfer_id"))
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, importResponse{responseOf(transfer), transfer.Report})
}

func (handler *Handler) Confirm(ctx *gin.Context) {
	actor, ok := handler.actor(ctx)
	if !ok {
		return
	}
	// A pointer, so that a missing choice is refused instead of guessed.
	var request struct {
		Overwrite *bool `json:"overwrite"`
	}
	decoder := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || request.Overwrite == nil {
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "Choose whether existing entries are overwritten.", err)
		return
	}
	transfer, err := handler.service.ConfirmImport(ctx.Request.Context(), actor, ctx.Param("transfer_id"), *request.Overwrite)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusAccepted, importResponse{responseOf(transfer), transfer.Report})
}

func (handler *Handler) actor(ctx *gin.Context) (domain.Actor, bool) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", nil)
		return domain.Actor{}, false
	}
	account, err := handler.accounts.Execute(ctx.Request.Context(), *session.UserID)
	if err != nil {
		writeProblem(ctx, nethttp.StatusForbidden, "account_required", "An account is required.", err)
		return domain.Actor{}, false
	}
	return domain.Actor{
		UserID: *session.UserID, AccountID: account.Account.ID,
		RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
	}, true
}

func responseOf(transfer domain.Transfer) transferResponse {
	totals := map[string]int{}
	for _, item := range transfer.Report {
		totals[string(item.Outcome)]++
	}
	return transferResponse{
		ID: transfer.ID, Status: transfer.Status, Overwrite: transfer.Overwrite, Checksum: transfer.Checksum,
		Failure: transfer.Failure, Totals: totals,
		CreatedAt: transfer.CreatedAt, UpdatedAt: transfer.UpdatedAt, ExpiresAt: transfer.ExpiresAt,
	}
}

func writeError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidBundle):
		writeProblem(ctx, nethttp.StatusBadRequest, "bundle_invalid", "The file is not an export of this product.", err)
	case errors.Is(err, domain.ErrBundleVersion):
		writeProblem(ctx, nethttp.StatusBadRequest, "bundle_version", "The file comes from an unsupported version.", err)
	case errors.Is(err, domain.ErrBundleDamaged):
		writeProblem(ctx, nethttp.StatusBadRequest, "bundle_damaged", "The file was changed or damaged after the export.", err)
	case errors.Is(err, domain.ErrBundleTooLarge):
		writeProblem(ctx, nethttp.StatusRequestEntityTooLarge, "bundle_too_large", "The file is too large.", err)
	case errors.Is(err, application.ErrDenied):
		writeProblem(ctx, nethttp.StatusForbidden, "section_forbidden", "You need permission for everything in the file.", err)
	case errors.Is(err, domain.ErrTransferNotFound):
		writeProblem(ctx, nethttp.StatusNotFound, "not_found", "The transfer was not found.", err)
	case errors.Is(err, domain.ErrTransferState):
		writeProblem(ctx, nethttp.StatusConflict, "transfer_state", "The transfer is not ready for this step.", err)
	case errors.Is(err, domain.ErrTooManyTransfers):
		writeProblem(ctx, nethttp.StatusConflict, "too_many_transfers", "Too many recent transfers. They are removed after a day.", err)
	default:
		writeProblem(ctx, nethttp.StatusInternalServerError, "import_export_request_failed", "The request could not be completed.", err)
	}
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}

var _ service = (*application.Service)(nil)
