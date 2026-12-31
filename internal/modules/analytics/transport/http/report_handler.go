package http

import (
	"context"
	nethttp "net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	analyticsapp "github.com/korwlik23/go-api-starter/internal/modules/analytics/application"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	openapitypes "github.com/oapi-codegen/runtime/types"
)

const defaultReportDays = "30"

type reportReader interface {
	Execute(ctx context.Context, accountID string, days int) (analyticsapp.Report, error)
}

type ReportHandler struct {
	read      reportReader
	accountID string
}

// NewReportHandler reports on the public site. accountID is empty when no
// account is public yet.
func NewReportHandler(read reportReader, accountID string) (*ReportHandler, error) {
	if read == nil {
		return nil, analyticsapp.ErrInvalidDependencies
	}
	return &ReportHandler{read: read, accountID: accountID}, nil
}

func (handler *ReportHandler) Report(ctx *gin.Context) {
	days, err := strconv.Atoi(ctx.DefaultQuery("days", defaultReportDays))
	if err != nil {
		writeError(ctx, domain.ErrInvalidRange)
		return
	}
	report, err := handler.read.Execute(ctx.Request.Context(), handler.accountID, days)
	if err != nil {
		writeError(ctx, err)
		return
	}
	body := adminapi.AnalyticsReport{
		From: openapitypes.Date{Time: report.From}, To: openapitypes.Date{Time: report.To}, Total: report.Total,
		Days: make([]adminapi.AnalyticsDay, 0, len(report.Days)), Pages: make([]adminapi.AnalyticsPage, 0, len(report.Pages)),
	}
	for _, day := range report.Days {
		body.Days = append(body.Days, adminapi.AnalyticsDay{Date: openapitypes.Date{Time: day.Day}, Views: day.Views})
	}
	for _, page := range report.Pages {
		body.Pages = append(body.Pages, adminapi.AnalyticsPage{Locale: page.Locale, Path: page.Path, Views: page.Views})
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

var _ reportReader = (*analyticsapp.ReadReport)(nil)
