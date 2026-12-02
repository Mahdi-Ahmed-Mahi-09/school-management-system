package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// SystemHandler serves reports, settings, the system overview and the audit log.
type SystemHandler struct {
	reports  *service.ReportService
	settings *service.SettingsService
	system   *service.SystemService
}

// NewSystemHandler creates the handler.
func NewSystemHandler(reports *service.ReportService, settings *service.SettingsService, system *service.SystemService) *SystemHandler {
	return &SystemHandler{reports: reports, settings: settings, system: system}
}

// ---- reports ----

// Catalog handles GET /admin/reports.
func (h *SystemHandler) Catalog(c *gin.Context) {
	response.OK(c, h.reports.Catalog())
}

// ReportsOverview handles GET /admin/reports/overview (academic_year_id).
func (h *SystemHandler) ReportsOverview(c *gin.Context) {
	v, err := h.reports.Overview(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

func reportParams(c *gin.Context) map[string]string {
	raw := map[string]string{}
	for k, v := range c.Request.URL.Query() {
		if k == "page" || k == "page_size" || k == "report" || len(v) == 0 {
			continue
		}
		raw[k] = v[0]
	}
	return raw
}

// Report handles GET /admin/reports/:key with the report's filters.
func (h *SystemHandler) Report(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	v, err := h.reports.Run(c.Request.Context(), middleware.CurrentUser(c), c.Param("key"), reportParams(c), page, size, false)
	reply(c, v, err, false)
}

// Export handles GET /admin/reports/:key/export and /admin/reports/export?report=key.
func (h *SystemHandler) Export(c *gin.Context) {
	key := c.Param("key")
	if key == "" {
		key = c.Query("report")
	}
	if key == "" {
		response.Error(c, apperror.Validation(map[string]string{"report": "Choose a report."}))
		return
	}
	t, err := h.reports.Run(c.Request.Context(), middleware.CurrentUser(c), key, reportParams(c), 1, 0, true)
	if err != nil {
		response.Error(c, err)
		return
	}
	exp := t.CSV(service.SchoolLocation())
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, exp.Filename))
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	_, _ = c.Writer.WriteString(utf8BOM)
	w := csv.NewWriter(c.Writer)
	_ = w.Write(exp.Header)
	for _, row := range exp.Rows {
		cells := make([]string, len(row))
		for i, v := range row {
			cells[i] = csvCell(v)
		}
		_ = w.Write(cells)
	}
	w.Flush()
}

// ---- settings ----

// Settings handles GET /admin/settings.
func (h *SystemHandler) Settings(c *gin.Context) {
	v, err := h.settings.View(c.Request.Context())
	reply(c, v, err, false)
}

// UpdateSettings handles PUT /admin/settings.
func (h *SystemHandler) UpdateSettings(c *gin.Context) {
	withBody(c, func(in service.UpdateSettingsInput) {
		v, err := h.settings.Update(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}

// SettingsHistory handles GET /admin/settings/history (key, paging).
func (h *SystemHandler) SettingsHistory(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	v, err := h.settings.Changes(c.Request.Context(), c.Query("key"), page, size)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, v.Changes, response.NewPagination(v.Page, v.PageSize, v.Total))
}

// Display handles GET /settings/display (every signed-in role).
func (h *SystemHandler) Display(c *gin.Context) {
	v, err := h.settings.Display(c.Request.Context())
	reply(c, v, err, false)
}

// Profile handles GET /admin/settings/school-profile.
func (h *SystemHandler) Profile(c *gin.Context) {
	v, err := h.settings.Profile(c.Request.Context())
	reply(c, v, err, false)
}

// SaveProfile handles PUT /admin/settings/school-profile.
func (h *SystemHandler) SaveProfile(c *gin.Context) {
	withBody(c, func(in service.SchoolProfileInput) {
		v, err := h.settings.SaveProfile(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}

// Logo handles GET /settings/school-logo.
func (h *SystemHandler) Logo(c *gin.Context) {
	data, ct, at, err := h.settings.Logo(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	servePhoto(c, &models.Photo{ContentType: ct, Data: data, UpdatedAt: at})
}

// UploadLogo handles PUT /admin/settings/school-logo (multipart "photo").
func (h *SystemHandler) UploadLogo(c *gin.Context) {
	data, err := readPhotoUpload(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	if err := h.settings.SetLogo(c.Request.Context(), middleware.CurrentUser(c), data); err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.settings.Profile(c.Request.Context())
	reply(c, v, err, false)
}

// RemoveLogo handles DELETE /admin/settings/school-logo.
func (h *SystemHandler) RemoveLogo(c *gin.Context) {
	if err := h.settings.SetLogo(c.Request.Context(), middleware.CurrentUser(c), nil); err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.settings.Profile(c.Request.Context())
	reply(c, v, err, false)
}

// ---- system overview ----

// Overview handles GET /admin/system-overview (and /statistics).
func (h *SystemHandler) Overview(c *gin.Context) {
	v, err := h.system.Overview(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Health handles GET /admin/system-overview/health.
func (h *SystemHandler) Health(c *gin.Context) {
	response.OK(c, h.system.Health(c.Request.Context()))
}

// ---- audit trail ----

// AuditLogs handles GET /admin/audit-logs (and /admin/system-overview/recent-activity).
func (h *SystemHandler) AuditLogs(c *gin.Context) {
	errs := validation.Errors{}
	page, size := paging(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	v, err := h.system.AuditLogs(c.Request.Context(), service.AuditInput{ActorID: c.Query("actor_id"), Module: c.Query("module"), Action: c.Query("action"),
		From: c.Query("from"), To: c.Query("to"), Search: c.Query("search"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, v.Entries, response.NewPagination(v.Page, v.PageSize, v.Total))
}

// AuditLog handles GET /admin/audit-logs/:id.
func (h *SystemHandler) AuditLog(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		response.Error(c, apperror.NotFound("That activity record doesn't exist."))
		return
	}
	v, err := h.system.AuditLog(c.Request.Context(), id)
	reply(c, v, err, false)
}

// AuditOptions handles GET /admin/audit-logs/options.
func (h *SystemHandler) AuditOptions(c *gin.Context) {
	v, err := h.system.AuditOptions(c.Request.Context())
	reply(c, v, err, false)
}
