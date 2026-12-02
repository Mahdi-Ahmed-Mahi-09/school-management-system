package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
)

// StudentPortalHandler serves the student portal and the administrators'
// student account links. The student is always the signed-in account:
// no route takes a student id, and ids of other records (results,
// invoices, payments, receipts, examinations) are checked to be the
// student's own.
type StudentPortalHandler struct {
	s *service.StudentPortalService
}

// NewStudentPortalHandler creates a StudentPortalHandler.
func NewStudentPortalHandler(s *service.StudentPortalService) *StudentPortalHandler {
	return &StudentPortalHandler{s: s}
}

// Dashboard handles GET /student/dashboard.
func (h *StudentPortalHandler) Dashboard(c *gin.Context) {
	v, err := h.s.Dashboard(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Profile handles GET /student/profile.
func (h *StudentPortalHandler) Profile(c *gin.Context) {
	v, err := h.s.Profile(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// UpdateProfile handles PUT /student/profile (phone, email, address only).
func (h *StudentPortalHandler) UpdateProfile(c *gin.Context) {
	withBody(c, func(in service.StudentContactInput) {
		v, err := h.s.UpdateProfile(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}

// Photo handles GET /student/photo.
func (h *StudentPortalHandler) Photo(c *gin.Context) {
	p, err := h.s.Photo(c.Request.Context(), middleware.CurrentUser(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	servePhoto(c, p)
}

// UploadPhoto handles PUT /student/photo (multipart field "photo").
func (h *StudentPortalHandler) UploadPhoto(c *gin.Context) {
	data, err := readPhotoUpload(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.SetPhoto(c.Request.Context(), middleware.CurrentUser(c), data)
	reply(c, v, err, false)
}

// RemovePhoto handles DELETE /student/photo.
func (h *StudentPortalHandler) RemovePhoto(c *gin.Context) {
	v, err := h.s.RemovePhoto(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Academics handles GET /student/academics.
func (h *StudentPortalHandler) Academics(c *gin.Context) {
	v, err := h.s.Academics(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// EnrollmentHistory handles GET /student/enrollment-history.
func (h *StudentPortalHandler) EnrollmentHistory(c *gin.Context) {
	v, err := h.s.EnrollmentHistory(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// AttendanceSummary handles GET /student/attendance/summary.
func (h *StudentPortalHandler) AttendanceSummary(c *gin.Context) {
	v, err := h.s.AttendanceSummary(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// Attendance handles GET /student/attendance.
func (h *StudentPortalHandler) Attendance(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Attendance(c.Request.Context(), middleware.CurrentUser(c), service.ListAttendanceInput{
		AcademicYearID: c.Query("academic_year_id"), From: c.Query("from"), To: c.Query("to"), Status: c.Query("status"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Records, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Examinations handles GET /student/examinations.
func (h *StudentPortalHandler) Examinations(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Examinations(c.Request.Context(), middleware.CurrentUser(c), service.ListExamsInput{
		AcademicYearID: c.Query("academic_year_id"), Status: c.Query("status"), From: c.Query("from"), To: c.Query("to"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Exams, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// UpcomingExams handles GET /student/examinations/upcoming.
func (h *StudentPortalHandler) UpcomingExams(c *gin.Context) {
	v, err := h.s.UpcomingExams(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Timetable handles GET /student/examinations/:examinationId/timetable.
func (h *StudentPortalHandler) Timetable(c *gin.Context) {
	v, err := h.s.ExamTimetable(c.Request.Context(), middleware.CurrentUser(c), c.Param("examinationId"))
	reply(c, v, err, false)
}

// Results handles GET /student/results (academic_year_id, examination_id, class_id).
func (h *StudentPortalHandler) Results(c *gin.Context) {
	v, err := h.s.Results(c.Request.Context(), middleware.CurrentUser(c), service.ResultFilter{
		AcademicYearID: c.Query("academic_year_id"), ExaminationID: c.Query("examination_id"), ClassID: c.Query("class_id")})
	reply(c, v, err, false)
}

// Result handles GET /student/results/:resultId.
func (h *StudentPortalHandler) Result(c *gin.Context) {
	v, err := h.s.Result(c.Request.Context(), middleware.CurrentUser(c), c.Param("resultId"))
	reply(c, v, err, false)
}

// ReportCard handles GET /student/report-card/:resultId.
func (h *StudentPortalHandler) ReportCard(c *gin.Context) {
	v, err := h.s.ReportCard(c.Request.Context(), middleware.CurrentUser(c), c.Param("resultId"))
	reply(c, v, err, false)
}

// Routine handles GET /student/routine (optional ?day=0–6 or today).
func (h *StudentPortalHandler) Routine(c *gin.Context) {
	v, err := h.s.Routine(c.Request.Context(), middleware.CurrentUser(c), c.Query("day"))
	reply(c, v, err, false)
}

// DailyRoutine handles GET /student/routine/daily (default: today).
func (h *StudentPortalHandler) DailyRoutine(c *gin.Context) {
	day := c.Query("day")
	if day == "" {
		day = "today"
	}
	v, err := h.s.Routine(c.Request.Context(), middleware.CurrentUser(c), day)
	reply(c, v, err, false)
}

// FeeSummary handles GET /student/fee-summary.
func (h *StudentPortalHandler) FeeSummary(c *gin.Context) {
	v, err := h.s.FeeSummary(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Invoices handles GET /student/invoices.
func (h *StudentPortalHandler) Invoices(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Invoices(c.Request.Context(), middleware.CurrentUser(c), service.ListInvoicesInput{
		AcademicYearID: c.Query("academic_year_id"), Status: c.Query("status"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res.Invoices, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "stats": res.Stats})
}

// Invoice handles GET /student/invoices/:invoiceId.
func (h *StudentPortalHandler) Invoice(c *gin.Context) {
	v, err := h.s.Invoice(c.Request.Context(), middleware.CurrentUser(c), c.Param("invoiceId"))
	reply(c, v, err, false)
}

// Payments handles GET /student/payments.
func (h *StudentPortalHandler) Payments(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Payments(c.Request.Context(), middleware.CurrentUser(c), service.ListPaymentsInput{
		Status: c.Query("status"), Method: c.Query("method"), From: c.Query("from"), To: c.Query("to"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Payments, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Receipt handles GET /student/receipts/:receiptId (payment id or receipt number).
func (h *StudentPortalHandler) Receipt(c *gin.Context) {
	v, err := h.s.Receipt(c.Request.Context(), middleware.CurrentUser(c), c.Param("receiptId"))
	reply(c, v, err, false)
}

// FeeLedger handles GET /student/fee-ledger.
func (h *StudentPortalHandler) FeeLedger(c *gin.Context) {
	v, err := h.s.FeeLedger(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"), c.Query("from"), c.Query("to"))
	reply(c, v, err, false)
}

// Notices handles GET /student/notices: notices delivered to the student (Feature 19).
func (h *StudentPortalHandler) Notices(c *gin.Context) {
	in, ok := userNoticesInput(c)
	if !ok {
		return
	}
	res, err := h.s.Notices(c.Request.Context(), middleware.CurrentUser(c), in)
	replyNoticeList(c, res, err)
}

// Account handles GET /student/account.
func (h *StudentPortalHandler) Account(c *gin.Context) {
	v, err := h.s.Account(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// UpdateAccount handles PUT /student/account (phone only).
func (h *StudentPortalHandler) UpdateAccount(c *gin.Context) {
	withBody(c, func(in service.StudentAccountInput) {
		v, err := h.s.UpdateAccount(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}

// ---- administrators ----

// AccountLink handles GET /students/:id/account.
func (h *StudentPortalHandler) AccountLink(c *gin.Context) {
	id, err := studentID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.AccountLink(c.Request.Context(), id)
	reply(c, v, err, false)
}

// LinkAccount handles PUT /students/:id/account.
func (h *StudentPortalHandler) LinkAccount(c *gin.Context) {
	id, err := studentID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.LinkStudentAccountInput) {
		v, err := h.s.LinkAccount(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// UnlinkAccount handles DELETE /students/:id/account (JSON body with a reason).
func (h *StudentPortalHandler) UnlinkAccount(c *gin.Context) {
	id, err := studentID(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.UnlinkStudentAccountInput) {
		v, err := h.s.UnlinkAccount(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// AccountStudent handles GET /users/:id/student — the student record
// linked to an account (data is null when none).
func (h *StudentPortalHandler) AccountStudent(c *gin.Context) {
	id, err := idParam(c, "User not found.")
	if err != nil {
		response.Error(c, apperror.NotFound("User not found."))
		return
	}
	v, err := h.s.StudentForAccount(c.Request.Context(), id)
	reply(c, v, err, false)
}
