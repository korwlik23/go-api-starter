package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
)

var ErrInvalidVerificationHandler = errors.New("invalid verification handler dependencies")

type verificationResender interface {
	Execute(context.Context, string) error
}

type emailActivator interface {
	Execute(context.Context, authapp.ActivateEmailCommand) error
}

type VerificationHandler struct {
	resender  verificationResender
	activator emailActivator
}

func NewVerificationHandler(
	resender verificationResender,
	activator emailActivator,
) (*VerificationHandler, error) {
	if activator == nil {
		return nil, ErrInvalidVerificationHandler
	}
	return &VerificationHandler{resender: resender, activator: activator}, nil
}

func (handler *VerificationHandler) Resend(ctx *gin.Context) {
	if handler == nil || handler.resender == nil {
		ctx.Status(nethttp.StatusNotFound)
		return
	}
	if !requireAnonymousIdentitySession(ctx) {
		return
	}
	var request adminapi.VerificationResendRequest
	if err := decodeStrictJSON(ctx, &request); err != nil || strings.TrimSpace(string(request.Email)) == "" {
		writeLoginProblem(ctx, nethttp.StatusBadRequest, "request_invalid", "The request body is invalid.", err)
		return
	}
	if err := handler.resender.Execute(ctx.Request.Context(), string(request.Email)); errors.Is(err, authapp.ErrInvalidRegistrationCommand) {
		writeLoginProblem(ctx, nethttp.StatusUnprocessableEntity, "verification_request_invalid", "The verification request is invalid.", nil)
		return
	} else if err != nil {
		writeLoginProblem(ctx, nethttp.StatusInternalServerError, "internal_error", "The request could not be completed.", err)
		return
	}
	writeAcceptedIdentityRequest(ctx)
}

func (handler *VerificationHandler) Activate(ctx *gin.Context) {
	if !requireAnonymousIdentitySession(ctx) {
		return
	}
	var request adminapi.EmailActivationRequest
	if err := decodeStrictJSON(ctx, &request); err != nil || request.Token == nil ||
		request.NewPassword == nil || *request.Token == "" || *request.NewPassword == "" {
		writeLoginProblem(ctx, nethttp.StatusBadRequest, "request_invalid", "The request body is invalid.", err)
		return
	}
	err := handler.activator.Execute(ctx.Request.Context(), authapp.ActivateEmailCommand{
		RawToken: *request.Token, NewPassword: *request.NewPassword,
	})
	if errors.Is(err, authapp.ErrActivationInvalid) || errors.Is(err, authapp.ErrInvalidActivationCommand) {
		writeLoginProblem(ctx, nethttp.StatusUnprocessableEntity, "activation_invalid", "The activation request is invalid or expired.", nil)
		return
	}
	if err != nil {
		writeLoginProblem(ctx, nethttp.StatusInternalServerError, "internal_error", "The request could not be completed.", err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Referrer-Policy", "no-referrer")
	ctx.Status(nethttp.StatusNoContent)
}
