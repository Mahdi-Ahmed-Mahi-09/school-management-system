package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// GuardianHandler serves the guardian portal and the administrators'
// guardian–student linking. The guardian is always the signed-in user;
// student ids in paths are checked against the guardian's active links.
type GuardianHandler struct {
	g *service.GuardianService
}

// NewGuardianHandler creates a GuardianHandler.
func NewGuardianHandler(g *service.GuardianService) *GuardianHandler {
	return &GuardianHandler{g: g}
}

func pagedQuery(c *gin.Context) (int, int, bool) {
	errs := validation.Errors{}
	page, size := paging(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return 0, 0, false
	}
	return page, size, true
}

// ---- guardian portal ----

// Dashboard handles GET /guardian/dashboard.
func (h *GuardianHandler) Dashboard(c *gin.Context) {
	v, err := h.g.Dashboard(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Children handles GET /guardian/children.
func (h *GuardianHandler) Children(c *gin.Context) {
	v, err := h.g.Children(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Child handles GET /guardian/children/:studentId and /profile.
func (h *GuardianHandler) Child(c *gin.Context) {
	v, err := h.g.ChildProfile(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"))
	reply(c, v, err, false)
}

// Overview handles GET /guardian/children/:studentId/overview.
func (h *GuardianHandler) Overview(c *gin.Context) {
	v, err := h.g.Overview(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"))
	reply(c, v, err, false)
}

// Photo handles GET /guardian/children/:studentId/photo.
func (h *GuardianHandler) Photo(c *gin.Context) {
	p, err := h.g.ChildPhoto(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"))
	if err != nil {
		response.Error(c, err)
		return
	}
	servePhoto(c, p)
}

// AttendanceSummary handles GET /guardian/children/:studentId/attendance/summary.
func (h *GuardianHandler) AttendanceSummary(c *gin.Context) {
	v, err := h.g.AttendanceSummary(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// Attendance handles GET /guardian/children/:studentId/attendance.
func (h *GuardianHandler) Attendance(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.g.Attendance(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), service.ListAttendanceInput{
		AcademicYearID: c.Query("academic_year_id"), From: c.Query("from"), To: c.Query("to"), Status: c.Query("status"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Records, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Examinations handles GET /guardian/children/:studentId/examinations.
func (h *GuardianHandler) Examinations(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.g.Examinations(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), service.ListExamsInput{
		AcademicYearID: c.Query("academic_year_id"), Status: c.Query("status"), From: c.Query("from"), To: c.Query("to"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Exams, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Timetable handles GET /guardian/children/:studentId/examinations/:examinationId/timetable.
func (h *GuardianHandler) Timetable(c *gin.Context) {
	v, err := h.g.ExamTimetable(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Param("examinationId"))
	reply(c, v, err, false)
}

// Results handles GET /guardian/children/:studentId/results.
func (h *GuardianHandler) Results(c *gin.Context) {
	v, err := h.g.Results(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// Result handles GET /guardian/children/:studentId/results/:resultId.
func (h *GuardianHandler) Result(c *gin.Context) {
	v, err := h.g.Result(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Param("resultId"))
	reply(c, v, err, false)
}

// ReportCard handles GET /guardian/children/:studentId/report-card?examination_id=.
func (h *GuardianHandler) ReportCard(c *gin.Context) {
	v, err := h.g.ReportCard(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Query("examination_id"))
	reply(c, v, err, false)
}

// Routine handles GET /guardian/children/:studentId/routine (optional ?day=).
func (h *GuardianHandler) Routine(c *gin.Context) {
	v, err := h.g.Routine(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Query("day"))
	reply(c, v, err, false)
}

// DailyRoutine handles GET /guardian/children/:studentId/routine/daily (default: today).
func (h *GuardianHandler) DailyRoutine(c *gin.Context) {
	day := c.Query("day")
	if day == "" {
		day = "today"
	}
	v, err := h.g.Routine(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), day)
	reply(c, v, err, false)
}

// FeeSummary handles GET /guardian/children/:studentId/fee-summary.
func (h *GuardianHandler) FeeSummary(c *gin.Context) {
	v, err := h.g.FeeSummary(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"))
	reply(c, v, err, false)
}

// Invoices handles GET /guardian/children/:studentId/invoices.
func (h *GuardianHandler) Invoices(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.g.Invoices(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), service.ListInvoicesInput{
		AcademicYearID: c.Query("academic_year_id"), Status: c.Query("status"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res.Invoices, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "stats": res.Stats})
}

// Invoice handles GET /guardian/children/:studentId/invoices/:invoiceId.
func (h *GuardianHandler) Invoice(c *gin.Context) {
	v, err := h.g.Invoice(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Param("invoiceId"))
	reply(c, v, err, false)
}

// Payments handles GET /guardian/children/:studentId/payments.
func (h *GuardianHandler) Payments(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.g.Payments(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), service.ListPaymentsInput{
		Status: c.Query("status"), Method: c.Query("method"), From: c.Query("from"), To: c.Query("to"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Payments, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Receipt handles GET /guardian/children/:studentId/receipts/:receiptId
// (a payment id or a receipt number).
func (h *GuardianHandler) Receipt(c *gin.Context) {
	v, err := h.g.Receipt(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Param("receiptId"))
	reply(c, v, err, false)
}

// FeeLedger handles GET /guardian/children/:studentId/fee-ledger.
func (h *GuardianHandler) FeeLedger(c *gin.Context) {
	v, err := h.g.FeeLedger(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"), c.Query("academic_year_id"), c.Query("from"), c.Query("to"))
	reply(c, v, err, false)
}

// Profile handles GET /guardian/profile.
func (h *GuardianHandler) Profile(c *gin.Context) {
	v, err := h.g.Profile(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// UpdateProfile handles PUT /guardian/profile (name and phone only).
func (h *GuardianHandler) UpdateProfile(c *gin.Context) {
	withBody(c, func(in service.UpdateProfileInput) {
		v, err := h.g.UpdateProfile(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}

// ---- administrators ----

// Links handles GET /admin/guardian-relationships.
func (h *GuardianHandler) Links(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.g.Links(c.Request.Context(), service.ListGuardianLinksInput{GuardianUserID: c.Query("guardian_user_id"), StudentID: c.Query("student_id"),
		Status: c.Query("status"), Search: c.Query("search"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Links, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Link handles GET /admin/guardian-relationships/:id.
func (h *GuardianHandler) Link(c *gin.Context) {
	id, err := idParam(c, "Guardian link not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.g.Link(c.Request.Context(), id)
	reply(c, v, err, false)
}

// CreateLink handles POST /admin/guardian-relationships.
func (h *GuardianHandler) CreateLink(c *gin.Context) {
	withBody(c, func(in service.CreateGuardianLinkInput) {
		v, err := h.g.CreateLink(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateLink handles PATCH /admin/guardian-relationships/:id.
func (h *GuardianHandler) UpdateLink(c *gin.Context) {
	id, err := idParam(c, "Guardian link not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.UpdateGuardianLinkInput) {
		v, err := h.g.UpdateLink(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// SetLinkStatus handles PATCH /admin/guardian-relationships/:id/status.
func (h *GuardianHandler) SetLinkStatus(c *gin.Context) {
	id, err := idParam(c, "Guardian link not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.GuardianLinkStatusInput) {
		v, err := h.g.SetLinkStatus(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// Notices handles GET /guardian/notices: notices delivered to the guardian,
// including those for their linked children's classes (Feature 19).
func (h *GuardianHandler) Notices(c *gin.Context) {
	in, ok := userNoticesInput(c)
	if !ok {
		return
	}
	res, err := h.g.Notices(c.Request.Context(), middleware.CurrentUser(c), in)
	replyNoticeList(c, res, err)
}
