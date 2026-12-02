package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
)

// TeacherPortalHandler serves the teacher portal. The teacher is always the
// signed-in account; section, student, examination and result ids in paths
// are checked against the teacher's active assignments. Attendance marking
// and marks entry use the existing Feature 10 and 12 endpoints, which are
// already limited to the teacher's sections and papers.
type TeacherPortalHandler struct {
	s *service.TeacherPortalService
}

// NewTeacherPortalHandler creates a TeacherPortalHandler.
func NewTeacherPortalHandler(s *service.TeacherPortalService) *TeacherPortalHandler {
	return &TeacherPortalHandler{s: s}
}

// Dashboard handles GET /teacher/dashboard.
func (h *TeacherPortalHandler) Dashboard(c *gin.Context) {
	v, err := h.s.Dashboard(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// Profile handles GET /teacher/profile.
func (h *TeacherPortalHandler) Profile(c *gin.Context) {
	v, err := h.s.Profile(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// UpdateProfile handles PUT /teacher/profile (phone, email, address only).
func (h *TeacherPortalHandler) UpdateProfile(c *gin.Context) {
	withBody(c, func(in service.TeacherContactInput) {
		v, err := h.s.UpdateProfile(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}

// Photo handles GET /teacher/photo.
func (h *TeacherPortalHandler) Photo(c *gin.Context) {
	p, err := h.s.Photo(c.Request.Context(), middleware.CurrentUser(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	servePhoto(c, p)
}

// UploadPhoto handles PUT /teacher/photo (multipart field "photo").
func (h *TeacherPortalHandler) UploadPhoto(c *gin.Context) {
	data, err := readPhotoUpload(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.SetPhoto(c.Request.Context(), middleware.CurrentUser(c), data)
	reply(c, v, err, false)
}

// RemovePhoto handles DELETE /teacher/photo.
func (h *TeacherPortalHandler) RemovePhoto(c *gin.Context) {
	v, err := h.s.RemovePhoto(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// MyAssignments handles GET /teacher/my-assignments.
func (h *TeacherPortalHandler) MyAssignments(c *gin.Context) {
	v, err := h.s.MyAssignments(c.Request.Context(), middleware.CurrentUser(c), service.ListMyAssignmentsInput{
		AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"), SectionID: c.Query("section_id"), SubjectID: c.Query("subject_id"),
		Type: c.Query("assignment_type"), Status: c.Query("status")})
	reply(c, v, err, false)
}

// MyClasses handles GET /teacher/my-classes.
func (h *TeacherPortalHandler) MyClasses(c *gin.Context) {
	v, err := h.s.MyClasses(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// MySubjects handles GET /teacher/my-subjects.
func (h *TeacherPortalHandler) MySubjects(c *gin.Context) {
	v, err := h.s.MySubjects(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

func (h *TeacherPortalHandler) students(c *gin.Context, sectionID string) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.MyStudents(c.Request.Context(), middleware.CurrentUser(c), service.ListMyStudentsInput{
		SectionID: sectionID, Search: c.Query("search"), Status: c.Query("status"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Students, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// MyStudents handles GET /teacher/my-students (section_id, search, status, paging).
func (h *TeacherPortalHandler) MyStudents(c *gin.Context) { h.students(c, c.Query("section_id")) }

// Section handles GET /teacher/classes/:classId/sections/:sectionId.
func (h *TeacherPortalHandler) Section(c *gin.Context) {
	v, err := h.s.Section(c.Request.Context(), middleware.CurrentUser(c), c.Param("classId"), c.Param("sectionId"))
	reply(c, v, err, false)
}

// SectionStudents handles GET /teacher/classes/:classId/sections/:sectionId/students.
func (h *TeacherPortalHandler) SectionStudents(c *gin.Context) {
	if _, err := h.s.Section(c.Request.Context(), middleware.CurrentUser(c), c.Param("classId"), c.Param("sectionId")); err != nil {
		response.Error(c, err)
		return
	}
	h.students(c, c.Param("sectionId"))
}

// Student handles GET /teacher/students/:studentId.
func (h *TeacherPortalHandler) Student(c *gin.Context) {
	v, err := h.s.Student(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"))
	reply(c, v, err, false)
}

// StudentPhoto handles GET /teacher/students/:studentId/photo.
func (h *TeacherPortalHandler) StudentPhoto(c *gin.Context) {
	p, err := h.s.StudentPhoto(c.Request.Context(), middleware.CurrentUser(c), c.Param("studentId"))
	if err != nil {
		response.Error(c, err)
		return
	}
	servePhoto(c, p)
}

// Routine handles GET /teacher/routine (academic_year_id, day).
func (h *TeacherPortalHandler) Routine(c *gin.Context) {
	v, err := h.s.Routine(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"), c.Query("day"))
	reply(c, v, err, false)
}

// DailyRoutine handles GET /teacher/routine/daily (default: today).
func (h *TeacherPortalHandler) DailyRoutine(c *gin.Context) {
	day := c.Query("day")
	if day == "" {
		day = "today"
	}
	v, err := h.s.Routine(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"), day)
	reply(c, v, err, false)
}

// Examinations handles GET /teacher/examinations.
func (h *TeacherPortalHandler) Examinations(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, note, err := h.s.Examinations(c.Request.Context(), middleware.CurrentUser(c), service.ListExamsInput{
		AcademicYearID: c.Query("academic_year_id"), Status: c.Query("status"), From: c.Query("from"), To: c.Query("to"), Search: c.Query("search"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": res.Exams, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "note": note})
}

// Timetable handles GET /teacher/examinations/:examinationId/timetable.
func (h *TeacherPortalHandler) Timetable(c *gin.Context) {
	v, err := h.s.ExamTimetable(c.Request.Context(), middleware.CurrentUser(c), c.Param("examinationId"))
	reply(c, v, err, false)
}

// Marks handles GET /teacher/marks (academic_year_id): the teacher's mark
// sheets and their status.
func (h *TeacherPortalHandler) Marks(c *gin.Context) {
	v, err := h.s.Marks(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// Results handles GET /teacher/results (academic_year_id).
func (h *TeacherPortalHandler) Results(c *gin.Context) {
	v, err := h.s.Results(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// SectionResults handles GET /teacher/results/examinations/:examinationId/sections/:sectionId.
func (h *TeacherPortalHandler) SectionResults(c *gin.Context) {
	v, err := h.s.SectionResults(c.Request.Context(), middleware.CurrentUser(c), c.Param("examinationId"), c.Param("sectionId"))
	reply(c, v, err, false)
}

// Result handles GET /teacher/results/:resultId.
func (h *TeacherPortalHandler) Result(c *gin.Context) {
	v, err := h.s.Result(c.Request.Context(), middleware.CurrentUser(c), c.Param("resultId"))
	reply(c, v, err, false)
}

// Notices handles GET /teacher/notices: notices delivered to the teacher (Feature 19).
func (h *TeacherPortalHandler) Notices(c *gin.Context) {
	in, ok := userNoticesInput(c)
	if !ok {
		return
	}
	res, err := h.s.Notices(c.Request.Context(), middleware.CurrentUser(c), in)
	replyNoticeList(c, res, err)
}

// Account handles GET /teacher/account.
func (h *TeacherPortalHandler) Account(c *gin.Context) {
	v, err := h.s.Account(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, v, err, false)
}

// UpdateAccount handles PUT /teacher/account (phone only).
func (h *TeacherPortalHandler) UpdateAccount(c *gin.Context) {
	withBody(c, func(in service.TeacherAccountInput) {
		v, err := h.s.UpdateAccount(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, false)
	})
}
