// Package router wires middleware and handlers into the Gin engine.
package router

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/handler"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
)

// maxBodyBytes caps every request body: 2 MiB leaves room for a 1 MiB photo
// plus multipart overhead; JSON endpoints are far smaller.
const maxBodyBytes = 2 << 20

// Deps are the collaborators the router needs.
type Deps struct {
	AuthService         *service.AuthService
	UserService         *service.UserService
	DashboardService    *service.DashboardService
	StudentService      *service.StudentService
	TeacherService      *service.TeacherService
	AcademicYearService *service.AcademicYearService
	ClassService        *service.ClassService
	SectionService      *service.SectionService
	SubjectService      *service.SubjectService
	ClassSubjectService *service.ClassSubjectService
	EnrollmentService   *service.EnrollmentService
	PromotionService    *service.PromotionService
	TeacherAssignments  *service.TeacherAssignmentService
	Attendance          *service.AttendanceService
	Examinations        *service.ExaminationService
	Results             *service.ResultService
	Routines            *service.RoutineService
	Fees                *service.FeeService
	Finance             *service.FinanceService
	Guardian            *service.GuardianService
	StudentPortal       *service.StudentPortalService
	TeacherPortal       *service.TeacherPortalService
	Notices             *service.NoticeService
	// Feature 20: reports, settings, system overview and audit log.
	Reports         *service.ReportService
	Settings        *service.SettingsService
	System          *service.SystemService
	Cookie          handler.CookieConfig
	AllowedOrigins  []string
	LoginRateLimit  int
	LoginRateWindow time.Duration
	// HealthCheck verifies dependencies such as the database. Optional.
	HealthCheck func(ctx context.Context) error
}

// New builds the HTTP handler for the API.
func New(d Deps) *gin.Engine {
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.HandleMethodNotAllowed = true

	r.Use(
		gin.CustomRecovery(func(c *gin.Context, rec any) {
			response.Error(c, apperror.Internal(fmt.Errorf("panic: %v", rec)))
		}),
		middleware.RequestLogger(slog.Info),
		middleware.SecurityHeaders(),
		middleware.CORS(d.AllowedOrigins),
		middleware.BodyLimit(maxBodyBytes),
	)
	r.NoRoute(func(c *gin.Context) { response.Error(c, apperror.NotFound("Endpoint not found.")) })
	r.NoMethod(func(c *gin.Context) {
		response.Error(c, &apperror.Error{Status: http.StatusMethodNotAllowed, Code: "METHOD_NOT_ALLOWED", Message: "Method not allowed."})
	})

	authH := handler.NewAuthHandler(d.AuthService, d.Cookie)
	profileH := handler.NewProfileHandler(d.UserService, d.AuthService, authH)
	userH := handler.NewUserHandler(d.UserService)
	dashboardH := handler.NewDashboardHandler(d.DashboardService)
	studentH := handler.NewStudentHandler(d.StudentService)
	teacherH := handler.NewTeacherHandler(d.TeacherService)
	yearH := handler.NewAcademicYearHandler(d.AcademicYearService)
	classH := handler.NewClassHandler(d.ClassService, d.SectionService)
	subjectH := handler.NewSubjectHandler(d.SubjectService, d.ClassSubjectService)
	enrollH := handler.NewEnrollmentHandler(d.EnrollmentService, d.PromotionService)
	assignH := handler.NewTeacherAssignmentHandler(d.TeacherAssignments)
	attendanceH := handler.NewAttendanceHandler(d.Attendance)
	examH := handler.NewExaminationHandler(d.Examinations)
	routineH := handler.NewRoutineHandler(d.Routines)
	feeH := handler.NewFeeHandler(d.Fees)
	finH := handler.NewFinanceHandler(d.Finance)
	guardianH := handler.NewGuardianHandler(d.Guardian)
	studentPortalH := handler.NewStudentPortalHandler(d.StudentPortal)
	teacherPortalH := handler.NewTeacherPortalHandler(d.TeacherPortal)
	noticeH := handler.NewNoticeHandler(d.Notices)
	systemH := handler.NewSystemHandler(d.Reports, d.Settings, d.System)
	resultH := handler.NewResultHandler(d.Results)
	loginLimiter := middleware.NewRateLimiter(d.LoginRateLimit, d.LoginRateWindow)

	api := r.Group("/api/v1", middleware.CSRFGuard())

	api.GET("/health", func(c *gin.Context) {
		if d.HealthCheck != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			if err := d.HealthCheck(ctx); err != nil {
				response.Error(c, &apperror.Error{Status: http.StatusServiceUnavailable, Code: "UNAVAILABLE", Message: "Service unavailable.", Err: err})
				return
			}
		}
		response.OK(c, gin.H{"status": "ok"})
	})

	// Public authentication endpoints.
	api.POST("/auth/login", loginLimiter.Middleware(), authH.Login)
	api.POST("/auth/logout", authH.Logout)

	// Everything below requires a valid session.
	protected := api.Group("", middleware.Authenticate(d.AuthService, d.Cookie.Name))
	protected.GET("/auth/me", authH.Me)
	protected.GET("/roles", authH.Roles)

	profile := protected.Group("/profile")
	profile.GET("", middleware.RequirePermission(models.PermProfileRead), profileH.Get)
	profile.PATCH("", middleware.RequirePermission(models.PermProfileUpdate), profileH.Update)
	profile.PUT("/password", middleware.RequirePermission(models.PermPasswordChange), profileH.ChangePassword)

	// User administration: admin role AND the specific permission are both required.
	users := protected.Group("/users", middleware.RequireRoles(models.RoleAdmin))
	users.GET("", middleware.RequirePermission(models.PermUsersRead), userH.List)
	users.GET("/stats", middleware.RequirePermission(models.PermUsersRead), userH.Stats)
	users.GET("/:id", middleware.RequirePermission(models.PermUsersRead), userH.Get)
	users.POST("", middleware.RequirePermission(models.PermUsersCreate), userH.Create)
	users.PATCH("/:id", middleware.RequirePermission(models.PermUsersUpdate), userH.Update)
	users.PATCH("/:id/role", middleware.RequirePermission(models.PermUsersManageRoles), userH.ChangeRole)
	users.PATCH("/:id/status", middleware.RequirePermission(models.PermUsersManageStatus), userH.ChangeStatus)
	users.PUT("/:id/password", middleware.RequirePermission(models.PermUsersResetPassword), userH.ResetPassword)
	users.GET("/:id/student", middleware.RequirePermission(models.PermUsersRead), studentPortalH.AccountStudent)

	// Admin dashboard: admin role AND the dashboard permission are both required.
	admin := protected.Group("/admin", middleware.RequireRoles(models.RoleAdmin))
	admin.GET("/dashboard", middleware.RequirePermission(models.PermDashboardAdmin), dashboardH.Admin)
	admin.GET("/notices/summary", middleware.RequirePermission(models.PermNoticesRead), noticeH.Summary)

	// Reports, settings, system overview and audit trail (Feature 20): admin
	// role AND the specific permission. Reports read the existing modules'
	// services and records; exports apply the same filters.
	rr := middleware.RequirePermission(models.PermReportsRead)
	rx := middleware.RequirePermission(models.PermReportsExport)
	admin.GET("/reports", rr, systemH.Catalog)
	admin.GET("/reports/overview", rr, systemH.ReportsOverview)
	admin.GET("/reports/export", rx, systemH.Export)
	admin.GET("/reports/:key", rr, systemH.Report)
	admin.GET("/reports/:key/export", rx, systemH.Export)
	sr := middleware.RequirePermission(models.PermSettingsRead)
	sm := middleware.RequirePermission(models.PermSettingsManage)
	admin.GET("/settings", sr, systemH.Settings)
	admin.PUT("/settings", sm, systemH.UpdateSettings)
	admin.GET("/settings/history", sr, systemH.SettingsHistory)
	admin.GET("/settings/school-profile", sr, systemH.Profile)
	admin.PUT("/settings/school-profile", sm, systemH.SaveProfile)
	admin.PUT("/settings/school-logo", sm, systemH.UploadLogo)
	admin.DELETE("/settings/school-logo", sm, systemH.RemoveLogo)
	sys := middleware.RequirePermission(models.PermSystemRead)
	admin.GET("/system-overview", sys, systemH.Overview)
	admin.GET("/system-overview/statistics", sys, systemH.Overview)
	admin.GET("/system-overview/health", sys, systemH.Health)
	admin.GET("/system-overview/recent-activity", middleware.RequirePermission(models.PermAuditRead), systemH.AuditLogs)
	audit := middleware.RequirePermission(models.PermAuditRead)
	admin.GET("/audit-logs", audit, systemH.AuditLogs)
	admin.GET("/audit-logs/options", audit, systemH.AuditOptions)
	admin.GET("/audit-logs/:id", audit, systemH.AuditLog)

	// Display settings (date/time/currency format, bell badge) and the school
	// logo are needed by every signed-in role to render pages.
	protected.GET("/settings/display", systemH.Display)
	protected.GET("/settings/school-logo", systemH.Logo)

	// Notices and categories (Feature 19): admin role AND the permission.
	// Saving never publishes; publishing (or scheduling) is its own action.
	nc := protected.Group("/notice-categories", middleware.RequireRoles(models.RoleAdmin))
	nc.GET("", middleware.RequirePermission(models.PermNoticesRead), noticeH.Categories)
	nc.GET("/:id", middleware.RequirePermission(models.PermNoticesRead), noticeH.Category)
	nc.POST("", middleware.RequirePermission(models.PermNoticesManage), noticeH.CreateCategory)
	nc.PUT("/:id", middleware.RequirePermission(models.PermNoticesManage), noticeH.UpdateCategory)
	nc.PATCH("/:id/status", middleware.RequirePermission(models.PermNoticesManage), noticeH.SetCategoryStatus)
	notices := protected.Group("/notices", middleware.RequireRoles(models.RoleAdmin))
	notices.GET("", middleware.RequirePermission(models.PermNoticesRead), noticeH.Notices)
	notices.GET("/statistics", middleware.RequirePermission(models.PermNoticesRead), noticeH.Stats)
	notices.GET("/:id", middleware.RequirePermission(models.PermNoticesRead), noticeH.Notice)
	notices.GET("/:id/recipients", middleware.RequirePermission(models.PermNoticesRead), noticeH.Recipients)
	notices.GET("/:id/delivery-summary", middleware.RequirePermission(models.PermNoticesRead), noticeH.Delivery)
	notices.GET("/:id/history", middleware.RequirePermission(models.PermNoticesRead), noticeH.History)
	notices.POST("", middleware.RequirePermission(models.PermNoticesManage), noticeH.CreateNotice)
	notices.PUT("/:id", middleware.RequirePermission(models.PermNoticesManage), noticeH.UpdateNotice)
	notices.DELETE("/:id", middleware.RequirePermission(models.PermNoticesManage), noticeH.DeleteNotice)
	notices.POST("/:id/preview-audience", middleware.RequirePermission(models.PermNoticesManage), noticeH.PreviewAudience)
	notices.POST("/:id/publish", middleware.RequirePermission(models.PermNoticesPublish), noticeH.Publish)
	notices.POST("/:id/cancel", middleware.RequirePermission(models.PermNoticesPublish), noticeH.Cancel)
	notices.POST("/:id/archive", middleware.RequirePermission(models.PermNoticesPublish), noticeH.Archive)

	// Every role: the notices delivered to the signed-in account and its
	// own in-app inbox. No route takes a recipient id.
	own := protected.Group("", middleware.RequirePermission(models.PermNotificationsOwn))
	own.GET("/user/notices", noticeH.UserNotices)
	own.GET("/user/notices/:id", noticeH.UserNotice)
	own.GET("/notifications", noticeH.Notifications)
	own.GET("/notifications/unread-count", noticeH.UnreadCount)
	own.POST("/notifications/mark-all-read", noticeH.MarkAllRead)
	own.GET("/notifications/:id", noticeH.Notification)
	own.PATCH("/notifications/:id/read", noticeH.MarkRead)
	own.PATCH("/notifications/:id/unread", noticeH.MarkUnread)

	// Guardian–student links (Feature 16): administrators only.
	links := admin.Group("/guardian-relationships")
	links.GET("", middleware.RequirePermission(models.PermGuardianLinksRead), guardianH.Links)
	links.GET("/:id", middleware.RequirePermission(models.PermGuardianLinksRead), guardianH.Link)
	links.POST("", middleware.RequirePermission(models.PermGuardianLinksManage), guardianH.CreateLink)
	links.PATCH("/:id", middleware.RequirePermission(models.PermGuardianLinksManage), guardianH.UpdateLink)
	links.PATCH("/:id/status", middleware.RequirePermission(models.PermGuardianLinksManage), guardianH.SetLinkStatus)

	// Guardian portal (Feature 16): guardian role AND the portal permission.
	// Read-only; every child route checks the guardian's active link.
	guardian := protected.Group("/guardian", middleware.RequireRoles(models.RoleGuardian), middleware.RequirePermission(models.PermGuardianPortal))
	guardian.GET("/dashboard", guardianH.Dashboard)
	guardian.GET("/profile", guardianH.Profile)
	guardian.PUT("/profile", guardianH.UpdateProfile)
	guardian.GET("/children", guardianH.Children)
	guardian.GET("/notices", guardianH.Notices)
	child := guardian.Group("/children/:studentId")
	child.GET("", guardianH.Child)
	child.GET("/profile", guardianH.Child)
	child.GET("/overview", guardianH.Overview)
	child.GET("/photo", guardianH.Photo)
	child.GET("/attendance", guardianH.Attendance)
	child.GET("/attendance/summary", guardianH.AttendanceSummary)
	child.GET("/examinations", guardianH.Examinations)
	child.GET("/examinations/:examinationId/timetable", guardianH.Timetable)
	child.GET("/results", guardianH.Results)
	child.GET("/results/:resultId", guardianH.Result)
	child.GET("/report-card", guardianH.ReportCard)
	child.GET("/routine", guardianH.Routine)
	child.GET("/routine/daily", guardianH.DailyRoutine)
	child.GET("/fee-summary", guardianH.FeeSummary)
	child.GET("/invoices", guardianH.Invoices)
	child.GET("/invoices/:invoiceId", guardianH.Invoice)
	child.GET("/payments", guardianH.Payments)
	child.GET("/receipts/:receiptId", guardianH.Receipt)
	child.GET("/fee-ledger", guardianH.FeeLedger)

	// Student portal (Feature 17): student role AND the portal permission.
	// No route takes a student id: every request resolves the record linked
	// to the signed-in account. Only the student's own contact details,
	// photo and account phone can be changed; everything else is read-only.
	me := protected.Group("/student", middleware.RequireRoles(models.RoleStudent), middleware.RequirePermission(models.PermStudentPortal))
	me.GET("/dashboard", studentPortalH.Dashboard)
	me.GET("/profile", studentPortalH.Profile)
	me.PUT("/profile", studentPortalH.UpdateProfile)
	me.GET("/photo", studentPortalH.Photo)
	me.PUT("/photo", studentPortalH.UploadPhoto)
	me.DELETE("/photo", studentPortalH.RemovePhoto)
	me.GET("/academics", studentPortalH.Academics)
	me.GET("/enrollment-history", studentPortalH.EnrollmentHistory)
	me.GET("/attendance", studentPortalH.Attendance)
	me.GET("/attendance/summary", studentPortalH.AttendanceSummary)
	me.GET("/examinations", studentPortalH.Examinations)
	me.GET("/examinations/upcoming", studentPortalH.UpcomingExams)
	me.GET("/examinations/:examinationId/timetable", studentPortalH.Timetable)
	me.GET("/results", studentPortalH.Results)
	me.GET("/results/:resultId", studentPortalH.Result)
	me.GET("/report-card/:resultId", studentPortalH.ReportCard)
	me.GET("/routine", studentPortalH.Routine)
	me.GET("/routine/daily", studentPortalH.DailyRoutine)
	me.GET("/fee-summary", studentPortalH.FeeSummary)
	me.GET("/invoices", studentPortalH.Invoices)
	me.GET("/invoices/:invoiceId", studentPortalH.Invoice)
	me.GET("/payments", studentPortalH.Payments)
	me.GET("/receipts/:receiptId", studentPortalH.Receipt)
	me.GET("/fee-ledger", studentPortalH.FeeLedger)
	me.GET("/notices", studentPortalH.Notices)
	me.GET("/account", studentPortalH.Account)
	me.PUT("/account", studentPortalH.UpdateAccount)

	// Teacher portal (Feature 18): teacher role AND the portal permission.
	// No route takes a teacher id: every request resolves the teacher linked
	// to the signed-in account and their ACTIVE assignments (Feature 09).
	// Attendance marking (/attendance/...) and marks entry and submission
	// (/mark-entry/..., /examination-schedules/:id/marks...) stay in Features
	// 10 and 12, whose services already limit teachers to their sections and
	// papers; this group adds the read-only workspace around them.
	tp := protected.Group("/teacher", middleware.RequireRoles(models.RoleTeacher), middleware.RequirePermission(models.PermTeacherPortal))
	tp.GET("/dashboard", teacherPortalH.Dashboard)
	tp.GET("/profile", teacherPortalH.Profile)
	tp.PUT("/profile", teacherPortalH.UpdateProfile)
	tp.GET("/photo", teacherPortalH.Photo)
	tp.PUT("/photo", teacherPortalH.UploadPhoto)
	tp.DELETE("/photo", teacherPortalH.RemovePhoto)
	tp.GET("/my-assignments", teacherPortalH.MyAssignments)
	tp.GET("/my-classes", teacherPortalH.MyClasses)
	tp.GET("/my-subjects", teacherPortalH.MySubjects)
	tp.GET("/my-students", teacherPortalH.MyStudents)
	tp.GET("/classes/:classId/sections/:sectionId", teacherPortalH.Section)
	tp.GET("/classes/:classId/sections/:sectionId/students", teacherPortalH.SectionStudents)
	tp.GET("/students/:studentId", teacherPortalH.Student)
	tp.GET("/students/:studentId/photo", teacherPortalH.StudentPhoto)
	tp.GET("/routine", teacherPortalH.Routine)
	tp.GET("/routine/daily", teacherPortalH.DailyRoutine)
	tp.GET("/examinations", teacherPortalH.Examinations)
	tp.GET("/examinations/:examinationId/timetable", teacherPortalH.Timetable)
	tp.GET("/marks", teacherPortalH.Marks)
	tp.GET("/results", teacherPortalH.Results)
	tp.GET("/results/examinations/:examinationId/sections/:sectionId", teacherPortalH.SectionResults)
	tp.GET("/results/:resultId", teacherPortalH.Result)
	tp.GET("/notices", teacherPortalH.Notices)
	tp.GET("/account", teacherPortalH.Account)
	tp.PUT("/account", teacherPortalH.UpdateAccount)

	// Student management: admin role AND the specific permission are both required.
	students := protected.Group("/students", middleware.RequireRoles(models.RoleAdmin))
	students.GET("", middleware.RequirePermission(models.PermStudentsRead), studentH.List)
	students.GET("/stats", middleware.RequirePermission(models.PermStudentsRead), studentH.Stats)
	students.GET("/:id", middleware.RequirePermission(models.PermStudentsRead), studentH.Get)
	students.GET("/:id/photo", middleware.RequirePermission(models.PermStudentsRead), studentH.Photo)
	students.POST("", middleware.RequirePermission(models.PermStudentsCreate), studentH.Create)
	students.PUT("/:id", middleware.RequirePermission(models.PermStudentsUpdate), studentH.Update)
	students.PUT("/:id/photo", middleware.RequirePermission(models.PermStudentsUpdate), studentH.UploadPhoto)
	students.DELETE("/:id/photo", middleware.RequirePermission(models.PermStudentsUpdate), studentH.RemovePhoto)
	students.DELETE("/:id", middleware.RequirePermission(models.PermStudentsDelete), studentH.Delete)
	// Student account links (Feature 17).
	students.GET("/:id/account", middleware.RequirePermission(models.PermStudentsRead), studentPortalH.AccountLink)
	students.PUT("/:id/account", middleware.RequirePermission(models.PermStudentAccountsManage), studentPortalH.LinkAccount)
	students.DELETE("/:id/account", middleware.RequirePermission(models.PermStudentAccountsManage), studentPortalH.UnlinkAccount)
	students.GET("/:id/enrollment-history", middleware.RequirePermission(models.PermEnrollmentsRead), enrollH.StudentEnrollmentHistory)
	students.GET("/:id/attendance", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.StudentAttendance)
	students.GET("/:id/attendance/summary", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.StudentAttendanceSummary)

	// Teacher management: admin role AND the specific permission are both required.
	// Salary visibility is decided per field by the teachers:view_salary permission.
	teachers := protected.Group("/teachers", middleware.RequireRoles(models.RoleAdmin))
	teachers.GET("", middleware.RequirePermission(models.PermTeachersRead), teacherH.List)
	teachers.GET("/stats", middleware.RequirePermission(models.PermTeachersRead), teacherH.Stats)
	teachers.GET("/linkable-accounts", middleware.RequirePermission(models.PermTeachersUpdate), teacherH.LinkableAccounts)
	teachers.GET("/:id", middleware.RequirePermission(models.PermTeachersRead), teacherH.Get)
	teachers.GET("/:id/photo", middleware.RequirePermission(models.PermTeachersRead), teacherH.Photo)
	teachers.POST("", middleware.RequirePermission(models.PermTeachersCreate), teacherH.Create)
	teachers.PUT("/:id", middleware.RequirePermission(models.PermTeachersUpdate), teacherH.Update)
	teachers.PUT("/:id/photo", middleware.RequirePermission(models.PermTeachersUpdate), teacherH.UploadPhoto)
	teachers.DELETE("/:id/photo", middleware.RequirePermission(models.PermTeachersUpdate), teacherH.RemovePhoto)
	teachers.DELETE("/:id", middleware.RequirePermission(models.PermTeachersDelete), teacherH.Delete)
	teachers.GET("/:id/assignments", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.TeacherAssignments)

	// Academic years: admin role AND the specific permission are both required.
	years := protected.Group("/academic-years", middleware.RequireRoles(models.RoleAdmin))
	years.GET("", middleware.RequirePermission(models.PermAcademicYearsRead), yearH.List)
	years.GET("/stats", middleware.RequirePermission(models.PermAcademicYearsRead), yearH.Stats)
	years.GET("/:id", middleware.RequirePermission(models.PermAcademicYearsRead), yearH.Get)
	years.POST("", middleware.RequirePermission(models.PermAcademicYearsCreate), yearH.Create)
	years.PUT("/:id", middleware.RequirePermission(models.PermAcademicYearsUpdate), yearH.Update)
	years.PATCH("/:id/activate", middleware.RequirePermission(models.PermAcademicYearsManageStatus), yearH.Activate)
	years.PATCH("/:id/complete", middleware.RequirePermission(models.PermAcademicYearsManageStatus), yearH.Complete)
	years.DELETE("/:id", middleware.RequirePermission(models.PermAcademicYearsDelete), yearH.Delete)

	// Classes and sections: admin role AND the specific permission are both
	// required. Status changes and ordering use the update permission.
	classes := protected.Group("/classes", middleware.RequireRoles(models.RoleAdmin))
	classes.GET("", middleware.RequirePermission(models.PermClassesRead), classH.ListClasses)
	classes.GET("/stats", middleware.RequirePermission(models.PermClassesRead), classH.ClassStats)
	classes.GET("/:id", middleware.RequirePermission(models.PermClassesRead), classH.GetClass)
	classes.GET("/:id/sections", middleware.RequirePermission(models.PermSectionsRead), classH.ClassSections)
	classes.GET("/:id/subjects", middleware.RequirePermission(models.PermSubjectsRead), subjectH.ClassSubjects)
	classes.GET("/:id/teacher-assignments", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.ClassTeachers)
	classes.POST("", middleware.RequirePermission(models.PermClassesCreate), classH.CreateClass)
	classes.PUT("/order", middleware.RequirePermission(models.PermClassesUpdate), classH.ReorderClasses)
	classes.PUT("/:id", middleware.RequirePermission(models.PermClassesUpdate), classH.UpdateClass)
	classes.PATCH("/:id/status", middleware.RequirePermission(models.PermClassesUpdate), classH.SetClassStatus)
	classes.DELETE("/:id", middleware.RequirePermission(models.PermClassesDelete), classH.DeleteClass)

	sections := protected.Group("/sections", middleware.RequireRoles(models.RoleAdmin))
	sections.GET("", middleware.RequirePermission(models.PermSectionsRead), classH.ListSections)
	sections.GET("/:id", middleware.RequirePermission(models.PermSectionsRead), classH.GetSection)
	sections.GET("/:id/teacher-assignments", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.SectionTeachers)
	sections.POST("", middleware.RequirePermission(models.PermSectionsCreate), classH.CreateSection)
	sections.PUT("/:id", middleware.RequirePermission(models.PermSectionsUpdate), classH.UpdateSection)
	sections.PATCH("/:id/status", middleware.RequirePermission(models.PermSectionsUpdate), classH.SetSectionStatus)
	sections.DELETE("/:id", middleware.RequirePermission(models.PermSectionsDelete), classH.DeleteSection)

	// Subjects and class-subject assignments: admin role AND the specific
	// permission are both required. Status changes use the update permission;
	// adding, editing and removing assignments use subjects:assign.
	subjects := protected.Group("/subjects", middleware.RequireRoles(models.RoleAdmin))
	subjects.GET("", middleware.RequirePermission(models.PermSubjectsRead), subjectH.ListSubjects)
	subjects.GET("/stats", middleware.RequirePermission(models.PermSubjectsRead), subjectH.SubjectStats)
	subjects.GET("/:id", middleware.RequirePermission(models.PermSubjectsRead), subjectH.GetSubject)
	subjects.GET("/:id/classes", middleware.RequirePermission(models.PermSubjectsRead), subjectH.SubjectClasses)
	subjects.POST("", middleware.RequirePermission(models.PermSubjectsCreate), subjectH.CreateSubject)
	subjects.PUT("/:id", middleware.RequirePermission(models.PermSubjectsUpdate), subjectH.UpdateSubject)
	subjects.PATCH("/:id/status", middleware.RequirePermission(models.PermSubjectsUpdate), subjectH.SetSubjectStatus)
	subjects.DELETE("/:id", middleware.RequirePermission(models.PermSubjectsDelete), subjectH.DeleteSubject)

	classSubjects := protected.Group("/class-subjects", middleware.RequireRoles(models.RoleAdmin))
	classSubjects.GET("", middleware.RequirePermission(models.PermSubjectsRead), subjectH.ListAssignments)
	classSubjects.GET("/:id", middleware.RequirePermission(models.PermSubjectsRead), subjectH.GetAssignment)
	classSubjects.POST("", middleware.RequirePermission(models.PermSubjectsAssign), subjectH.AssignSubjects)
	classSubjects.PUT("/:id", middleware.RequirePermission(models.PermSubjectsAssign), subjectH.UpdateAssignment)
	classSubjects.DELETE("/:id", middleware.RequirePermission(models.PermSubjectsAssign), subjectH.DeleteAssignment)

	// Enrollments and promotions: admin role AND the specific permission are
	// both required. Withdrawing/re-admitting uses the update permission.
	enrollments := protected.Group("/enrollments", middleware.RequireRoles(models.RoleAdmin))
	enrollments.GET("", middleware.RequirePermission(models.PermEnrollmentsRead), enrollH.ListEnrollments)
	enrollments.GET("/stats", middleware.RequirePermission(models.PermEnrollmentsRead), enrollH.EnrollmentStats)
	enrollments.GET("/unenrolled-students", middleware.RequirePermission(models.PermEnrollmentsCreate), enrollH.UnenrolledStudents)
	enrollments.GET("/:id", middleware.RequirePermission(models.PermEnrollmentsRead), enrollH.GetEnrollment)
	enrollments.POST("", middleware.RequirePermission(models.PermEnrollmentsCreate), enrollH.CreateEnrollment)
	enrollments.POST("/bulk", middleware.RequirePermission(models.PermEnrollmentsCreate), enrollH.BulkEnroll)
	enrollments.PUT("/:id", middleware.RequirePermission(models.PermEnrollmentsUpdate), enrollH.UpdateEnrollment)
	enrollments.PATCH("/:id/status", middleware.RequirePermission(models.PermEnrollmentsUpdate), enrollH.SetEnrollmentStatus)
	enrollments.DELETE("/:id", middleware.RequirePermission(models.PermEnrollmentsDelete), enrollH.DeleteEnrollment)

	promotions := protected.Group("/promotions", middleware.RequireRoles(models.RoleAdmin))
	promotions.GET("", middleware.RequirePermission(models.PermPromotionsRead), enrollH.ListPromotions)
	promotions.GET("/:id", middleware.RequirePermission(models.PermPromotionsRead), enrollH.GetPromotion)
	promotions.POST("/preview", middleware.RequirePermission(models.PermPromotionsExecute), enrollH.PreviewPromotion)
	promotions.POST("/execute", middleware.RequirePermission(models.PermPromotionsExecute), enrollH.ExecutePromotion)

	// Teacher assignments: admin role AND the specific permission are both
	// required. Changing the teacher and (de)activating use the update permission.
	assignments := protected.Group("/teacher-assignments", middleware.RequireRoles(models.RoleAdmin))
	assignments.GET("", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.ListAssignments)
	assignments.GET("/stats", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.AssignmentStats)
	assignments.GET("/:id", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.GetAssignment)
	assignments.POST("", middleware.RequirePermission(models.PermTeacherAssignmentsCreate), assignH.CreateAssignment)
	assignments.POST("/bulk", middleware.RequirePermission(models.PermTeacherAssignmentsCreate), assignH.BulkAssign)
	assignments.PUT("/:id", middleware.RequirePermission(models.PermTeacherAssignmentsUpdate), assignH.UpdateAssignment)
	assignments.PATCH("/:id/status", middleware.RequirePermission(models.PermTeacherAssignmentsUpdate), assignH.SetAssignmentStatus)
	assignments.DELETE("/:id", middleware.RequirePermission(models.PermTeacherAssignmentsDelete), assignH.DeleteAssignment)

	// Class-teacher views of the same assignments.
	classTeachers := protected.Group("/class-teacher-assignments", middleware.RequireRoles(models.RoleAdmin))
	classTeachers.GET("", middleware.RequirePermission(models.PermTeacherAssignmentsRead), assignH.ListClassTeachers)
	classTeachers.POST("", middleware.RequirePermission(models.PermTeacherAssignmentsCreate), assignH.CreateClassTeacher)
	classTeachers.PUT("/:id", middleware.RequirePermission(models.PermTeacherAssignmentsUpdate), assignH.UpdateAssignment)

	// Attendance: admins and teachers. Teachers are further limited by the
	// service to the sections of their active assignments, and to today.
	attendance := protected.Group("/attendance", middleware.RequireRoles(models.RoleAdmin, models.RoleTeacher))
	attendance.GET("/options", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.Options)
	attendance.GET("", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.List)
	attendance.GET("/session", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.Session)
	attendance.GET("/session/summary", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.Summary)
	attendance.GET("/:id", middleware.RequirePermission(models.PermAttendanceRead), attendanceH.Get)
	attendance.POST("", middleware.RequirePermission(models.PermAttendanceMark), attendanceH.Mark)
	attendance.POST("/bulk", middleware.RequirePermission(models.PermAttendanceMark), attendanceH.SaveSession)
	attendance.PUT("/:id", middleware.RequirePermission(models.PermAttendanceMark), attendanceH.Update)
	attendance.PATCH("/:id/status", middleware.RequirePermission(models.PermAttendanceMark), attendanceH.SetStatus)

	// Reports and CSV export: admin role AND the specific permission.
	attendanceAdmin := protected.Group("/attendance", middleware.RequireRoles(models.RoleAdmin))
	attendanceAdmin.GET("/reports/daily", middleware.RequirePermission(models.PermAttendanceReports), attendanceH.DailyReport)
	attendanceAdmin.GET("/reports/monthly", middleware.RequirePermission(models.PermAttendanceReports), attendanceH.MonthlyReport)
	attendanceAdmin.GET("/reports/class-wise", middleware.RequirePermission(models.PermAttendanceReports), attendanceH.ClassWiseReport)
	attendanceAdmin.GET("/reports/student-wise", middleware.RequirePermission(models.PermAttendanceReports), attendanceH.StudentWiseReport)
	attendanceAdmin.GET("/export", middleware.RequirePermission(models.PermAttendanceExport), attendanceH.Export)

	// Examinations: admin role AND the specific permission are both required.
	// Update covers classes and schedules; publish covers publish/complete/cancel.
	exams := protected.Group("/examinations", middleware.RequireRoles(models.RoleAdmin))
	exams.GET("", middleware.RequirePermission(models.PermExamsRead), examH.List)
	exams.GET("/statistics", middleware.RequirePermission(models.PermExamsRead), examH.Stats)
	exams.GET("/:id", middleware.RequirePermission(models.PermExamsRead), examH.Get)
	exams.GET("/:id/history", middleware.RequirePermission(models.PermExamsRead), examH.History)
	exams.GET("/:id/classes", middleware.RequirePermission(models.PermExamsRead), examH.Classes)
	exams.GET("/:id/schedules", middleware.RequirePermission(models.PermExamsRead), examH.Classes)
	exams.GET("/:id/publish-check", middleware.RequirePermission(models.PermExamsPublish), examH.PublishCheck)
	exams.POST("", middleware.RequirePermission(models.PermExamsCreate), examH.Create)
	exams.PUT("/:id", middleware.RequirePermission(models.PermExamsUpdate), examH.Update)
	exams.DELETE("/:id", middleware.RequirePermission(models.PermExamsDelete), examH.Delete)
	exams.POST("/:id/classes", middleware.RequirePermission(models.PermExamsUpdate), examH.AddClasses)
	exams.DELETE("/:id/classes/:classId", middleware.RequirePermission(models.PermExamsUpdate), examH.RemoveClass)
	exams.POST("/:id/schedules", middleware.RequirePermission(models.PermExamsUpdate), examH.AddSchedules)
	exams.PUT("/:id/classes/:classId/schedules", middleware.RequirePermission(models.PermExamsUpdate), examH.ReplaceClassSchedule)
	exams.PATCH("/:id/publish", middleware.RequirePermission(models.PermExamsPublish), examH.Publish)
	exams.PATCH("/:id/complete", middleware.RequirePermission(models.PermExamsPublish), examH.Complete)
	exams.PATCH("/:id/cancel", middleware.RequirePermission(models.PermExamsPublish), examH.Cancel)

	examSchedules := protected.Group("/examination-schedules", middleware.RequireRoles(models.RoleAdmin))
	examSchedules.PUT("/:id", middleware.RequirePermission(models.PermExamsUpdate), examH.UpdateSchedule)
	examSchedules.DELETE("/:id", middleware.RequirePermission(models.PermExamsUpdate), examH.DeleteSchedule)

	examTypes := protected.Group("/exam-types", middleware.RequireRoles(models.RoleAdmin))
	examTypes.GET("", middleware.RequirePermission(models.PermExamsRead), examH.Types)
	examTypes.POST("", middleware.RequirePermission(models.PermExamsCreate), examH.CreateType)
	examTypes.PUT("/:id", middleware.RequirePermission(models.PermExamsUpdate), examH.UpdateType)
	examTypes.DELETE("/:id", middleware.RequirePermission(models.PermExamsDelete), examH.DeleteType)

	// Timetables: read-only for admins and teachers. The service limits
	// teachers to published/past examinations of the classes they teach.
	timetables := protected.Group("", middleware.RequireRoles(models.RoleAdmin, models.RoleTeacher), middleware.RequirePermission(models.PermExamTimetablesRead))
	timetables.GET("/exam-timetables", examH.Timetables)
	timetables.GET("/examinations/:id/timetable", examH.Timetable)
	timetables.GET("/examinations/:id/classes/:classId/timetable", examH.ClassTimetable)

	// Marks entry: admins and teachers. The service limits teachers to the
	// subjects and sections they teach (Feature 09) and to drafts.
	marks := protected.Group("", middleware.RequireRoles(models.RoleAdmin, models.RoleTeacher), middleware.RequirePermission(models.PermMarksEnter))
	marks.GET("/mark-entry/examinations", resultH.MarkExams)
	marks.GET("/examinations/:id/mark-sheets", resultH.Sheets)
	marks.GET("/examination-schedules/:id/mark-configuration", resultH.Scheme)
	marks.GET("/examination-schedules/:id/marks", resultH.Sheet)
	marks.POST("/examination-schedules/:id/marks", resultH.SaveMark)
	marks.POST("/examination-schedules/:id/marks/bulk", resultH.SaveMarks)
	marks.POST("/examination-schedules/:id/marks/submit", resultH.SheetAction((*service.ResultService).Submit))
	marks.PUT("/examination-marks/:id", resultH.UpdateMark)
	marks.GET("/examination-marks/:id/history", resultH.MarkHistory)

	// Marking schemes, verification, processing, publication and reports:
	// admin role AND the specific permission are both required.
	resultsAdmin := protected.Group("", middleware.RequireRoles(models.RoleAdmin))
	resultsAdmin.GET("/examinations/:id/mark-configurations", middleware.RequirePermission(models.PermMarksConfigure), resultH.Schemes)
	resultsAdmin.POST("/examination-schedules/:id/mark-configuration", middleware.RequirePermission(models.PermMarksConfigure), resultH.SaveScheme)
	resultsAdmin.PUT("/examination-schedules/:id/mark-configuration", middleware.RequirePermission(models.PermMarksConfigure), resultH.SaveScheme)
	resultsAdmin.GET("/examinations/:id/marks-review", middleware.RequirePermission(models.PermMarksVerify), resultH.Sheets)
	resultsAdmin.PATCH("/examination-schedules/:id/marks/verify", middleware.RequirePermission(models.PermMarksVerify), resultH.SheetAction((*service.ResultService).Verify))
	resultsAdmin.PATCH("/examination-schedules/:id/marks/finalize", middleware.RequirePermission(models.PermMarksVerify), resultH.SheetAction((*service.ResultService).Finalize))
	resultsAdmin.PATCH("/examination-schedules/:id/marks/reopen", middleware.RequirePermission(models.PermMarksVerify), resultH.SheetAction((*service.ResultService).Reopen))
	resultsAdmin.POST("/examinations/:id/process-subject-results", middleware.RequirePermission(models.PermResultsProcess), resultH.Step((*service.ResultService).ProcessSubjectResults))
	resultsAdmin.POST("/examinations/:id/process-overall-results", middleware.RequirePermission(models.PermResultsProcess), resultH.Step((*service.ResultService).ProcessOverallResults))
	resultsAdmin.PATCH("/examinations/:id/verify-results", middleware.RequirePermission(models.PermResultsProcess), resultH.Step((*service.ResultService).VerifyResults))
	resultsAdmin.POST("/examinations/:id/publish-results", middleware.RequirePermission(models.PermResultsPublish), resultH.Step((*service.ResultService).PublishResults))
	resultsAdmin.POST("/examinations/:id/correct-published-results", middleware.RequirePermission(models.PermResultsPublish), resultH.Correct)
	resultsAdmin.GET("/examinations/:id/result-status", middleware.RequirePermission(models.PermResultsRead), resultH.Status)
	resultsAdmin.GET("/examinations/:id/result-statistics", middleware.RequirePermission(models.PermResultsRead), resultH.Status)
	resultsAdmin.GET("/examinations/:id/results", middleware.RequirePermission(models.PermResultsRead), resultH.Results)
	resultsAdmin.GET("/examinations/:id/classes/:classId/results", middleware.RequirePermission(models.PermResultsRead), resultH.ClassResults)
	resultsAdmin.GET("/examinations/:id/merit-list", middleware.RequirePermission(models.PermResultsRead), resultH.MeritList)
	resultsAdmin.GET("/examinations/:id/classes/:classId/merit-list", middleware.RequirePermission(models.PermResultsRead), resultH.ClassMeritList)
	resultsAdmin.GET("/examinations/:id/students/:studentId/report-card", middleware.RequirePermission(models.PermResultsRead), resultH.ReportCard)
	resultsAdmin.GET("/examination-results/:id", middleware.RequirePermission(models.PermResultsRead), resultH.Result)
	resultsAdmin.GET("/students/:id/examination-results", middleware.RequirePermission(models.PermResultsRead), resultH.StudentResults)

	// Class routines: admin role AND the specific permission are both
	// required. Manage covers routines, periods and copies; publish covers
	// publishing and archiving.
	routines := protected.Group("/routines", middleware.RequireRoles(models.RoleAdmin))
	routines.GET("", middleware.RequirePermission(models.PermRoutinesRead), routineH.List)
	routines.GET("/statistics", middleware.RequirePermission(models.PermRoutinesRead), routineH.Stats)
	routines.GET("/daily", middleware.RequirePermission(models.PermRoutinesRead), routineH.Daily)
	routines.GET("/:id", middleware.RequirePermission(models.PermRoutinesRead), routineH.Get)
	routines.GET("/:id/entries", middleware.RequirePermission(models.PermRoutinesRead), routineH.Entries)
	routines.GET("/:id/history", middleware.RequirePermission(models.PermRoutinesRead), routineH.History)
	routines.GET("/:id/publish-check", middleware.RequirePermission(models.PermRoutinesPublish), routineH.PublishCheck)
	routines.POST("", middleware.RequirePermission(models.PermRoutinesManage), routineH.Create)
	routines.PUT("/:id", middleware.RequirePermission(models.PermRoutinesManage), routineH.Update)
	routines.DELETE("/:id", middleware.RequirePermission(models.PermRoutinesManage), routineH.Delete)
	routines.POST("/:id/entries", middleware.RequirePermission(models.PermRoutinesManage), routineH.AddEntry)
	routines.POST("/:id/entries/bulk", middleware.RequirePermission(models.PermRoutinesManage), routineH.AddEntries)
	routines.POST("/:id/copy", middleware.RequirePermission(models.PermRoutinesManage), routineH.Copy)
	routines.POST("/:id/publish", middleware.RequirePermission(models.PermRoutinesPublish), routineH.Publish)
	routines.PATCH("/:id/archive", middleware.RequirePermission(models.PermRoutinesPublish), routineH.Archive)

	routineEntries := protected.Group("/routine-entries", middleware.RequireRoles(models.RoleAdmin))
	routineEntries.PUT("/:id", middleware.RequirePermission(models.PermRoutinesManage), routineH.UpdateEntry)
	routineEntries.DELETE("/:id", middleware.RequirePermission(models.PermRoutinesManage), routineH.DeleteEntry)

	sections.GET("/:id/routine", middleware.RequirePermission(models.PermRoutinesRead), routineH.SectionRoutine)
	teachers.GET("/:id/routine", middleware.RequirePermission(models.PermRoutinesRead), routineH.TeacherRoutine)

	// Fee categories and fee structures (fee policies only; no billing or
	// payments): admin role AND the specific permission are both required.
	feeCats := protected.Group("/fee-categories", middleware.RequireRoles(models.RoleAdmin))
	feeCats.GET("", middleware.RequirePermission(models.PermFeesRead), feeH.Categories)
	feeCats.GET("/:id", middleware.RequirePermission(models.PermFeesRead), feeH.Category)
	feeCats.POST("", middleware.RequirePermission(models.PermFeesManage), feeH.CreateCategory)
	feeCats.PUT("/:id", middleware.RequirePermission(models.PermFeesManage), feeH.UpdateCategory)
	feeCats.PATCH("/:id/status", middleware.RequirePermission(models.PermFeesManage), feeH.SetCategoryStatus)
	feeCats.DELETE("/:id", middleware.RequirePermission(models.PermFeesManage), feeH.DeleteCategory)

	fees := protected.Group("/fee-structures", middleware.RequireRoles(models.RoleAdmin))
	fees.GET("", middleware.RequirePermission(models.PermFeesRead), feeH.Structures)
	fees.GET("/statistics", middleware.RequirePermission(models.PermFeesRead), feeH.Stats)
	fees.GET("/applicable", middleware.RequirePermission(models.PermFeesRead), feeH.Applicable)
	fees.GET("/:id", middleware.RequirePermission(models.PermFeesRead), feeH.Structure)
	fees.GET("/:id/preview", middleware.RequirePermission(models.PermFeesRead), feeH.Structure)
	fees.GET("/:id/items", middleware.RequirePermission(models.PermFeesRead), feeH.Items)
	fees.GET("/:id/history", middleware.RequirePermission(models.PermFeesRead), feeH.History)
	fees.GET("/:id/publish-check", middleware.RequirePermission(models.PermFeesPublish), feeH.PublishCheck)
	fees.POST("", middleware.RequirePermission(models.PermFeesManage), feeH.CreateStructure)
	fees.PUT("/:id", middleware.RequirePermission(models.PermFeesManage), feeH.UpdateStructure)
	fees.DELETE("/:id", middleware.RequirePermission(models.PermFeesManage), feeH.DeleteStructure)
	fees.POST("/:id/items", middleware.RequirePermission(models.PermFeesManage), feeH.AddItems)
	fees.PUT("/:id/items/order", middleware.RequirePermission(models.PermFeesManage), feeH.ReorderItems)
	fees.POST("/:id/publish", middleware.RequirePermission(models.PermFeesPublish), feeH.Publish)
	fees.POST("/:id/archive", middleware.RequirePermission(models.PermFeesPublish), feeH.Archive)
	fees.POST("/:id/revisions", middleware.RequirePermission(models.PermFeesPublish), feeH.Revise)

	feeItems := protected.Group("/fee-structure-items", middleware.RequireRoles(models.RoleAdmin))
	feeItems.PUT("/:id", middleware.RequirePermission(models.PermFeesManage), feeH.UpdateItem)
	feeItems.DELETE("/:id", middleware.RequirePermission(models.PermFeesManage), feeH.DeleteItem)
	feeItems.GET("/:id/installments", middleware.RequirePermission(models.PermFeesRead), feeH.Installments)
	feeItems.PUT("/:id/installments", middleware.RequirePermission(models.PermFeesManage), feeH.SetInstallments)
	feeItems.DELETE("/:id/installments", middleware.RequirePermission(models.PermFeesManage), feeH.ClearInstallments)

	enrollments.GET("/:id/fee-structure", middleware.RequirePermission(models.PermFeesRead), feeH.EnrollmentFee)

	// Payments and finance: admin role AND the specific permission. Payments
	// are recorded manually; there is no payment gateway.
	rd, inv, col, adj := middleware.RequirePermission(models.PermFinanceRead), middleware.RequirePermission(models.PermFinanceInvoice),
		middleware.RequirePermission(models.PermFinanceCollect), middleware.RequirePermission(models.PermFinanceAdjust)
	exp, accs := middleware.RequirePermission(models.PermFinanceExpense), middleware.RequirePermission(models.PermFinanceAccounts)
	finance := protected.Group("/finance", middleware.RequireRoles(models.RoleAdmin))
	finance.GET("/dashboard", rd, finH.Dashboard)
	finance.GET("/transactions", rd, finH.Transactions)
	finance.GET("/cashbook", rd, finH.Report("cashbook"))
	finance.GET("/reports/daily-collection", rd, finH.Report("daily"))
	finance.GET("/reports/monthly-collection", rd, finH.Report("monthly"))
	finance.GET("/reports/class-wise", rd, finH.Report("class"))
	finance.GET("/reports/student-wise", rd, finH.Report("student"))
	finance.GET("/reports/category-wise", rd, finH.Report("category"))
	finance.GET("/reports/expenses", rd, finH.Report("expenses"))
	finance.GET("/reports/income-expense", rd, finH.Report("income"))
	finance.GET("/reports/export", middleware.RequirePermission(models.PermFinanceExport), finH.Export)

	invoices := protected.Group("/invoices", middleware.RequireRoles(models.RoleAdmin))
	invoices.GET("", rd, finH.Invoices)
	invoices.GET("/:id", rd, finH.Invoice)
	invoices.GET("/:id/items", rd, finH.InvoiceItems)
	invoices.GET("/:id/discounts", rd, finH.Discounts)
	invoices.POST("", inv, finH.GenerateInvoice)
	invoices.POST("/bulk", inv, finH.GenerateInvoices)
	invoices.PATCH("/:id/cancel", inv, finH.CancelInvoice)
	invoices.POST("/:id/discounts", adj, finH.ApplyDiscount)
	protected.POST("/discounts/:id/reverse", middleware.RequireRoles(models.RoleAdmin), adj, finH.ReverseDiscount)

	payments := protected.Group("/payments", middleware.RequireRoles(models.RoleAdmin))
	payments.GET("", rd, finH.Payments)
	payments.GET("/:id", rd, finH.Payment)
	payments.GET("/:id/receipt", rd, finH.Receipt)
	payments.POST("", col, finH.RecordPayment)
	payments.POST("/:id/verify", col, finH.VerifyPayment)
	payments.POST("/:id/clear", col, finH.ClearCheque)
	payments.POST("/:id/bounce", col, finH.BounceCheque)
	payments.POST("/:id/reverse", adj, finH.ReversePayment)
	payments.POST("/:id/refunds", adj, finH.RefundPayment)
	protected.GET("/receipts/:id", middleware.RequireRoles(models.RoleAdmin), rd, finH.Receipt)
	protected.GET("/refunds", middleware.RequireRoles(models.RoleAdmin), rd, finH.Refunds)

	students.GET("/:id/fee-summary", rd, finH.StudentFeeSummary)
	students.GET("/:id/fee-ledger", rd, finH.StudentLedger)
	dues := protected.Group("/dues", middleware.RequireRoles(models.RoleAdmin))
	dues.GET("", rd, finH.Dues)
	dues.GET("/summary", rd, finH.DueSummary)

	accounts := protected.Group("/financial-accounts", middleware.RequireRoles(models.RoleAdmin))
	accounts.GET("", rd, finH.Accounts)
	accounts.POST("", accs, finH.CreateAccount)
	accounts.PUT("/:id", accs, finH.UpdateAccount)
	accounts.PATCH("/:id/status", accs, finH.SetAccountStatus)

	expenseCats := protected.Group("/expense-categories", middleware.RequireRoles(models.RoleAdmin))
	expenseCats.GET("", rd, finH.ExpenseCategories)
	expenseCats.POST("", exp, finH.CreateExpenseCategory)
	expenseCats.PUT("/:id", exp, finH.UpdateExpenseCategory)
	expenses := protected.Group("/expenses", middleware.RequireRoles(models.RoleAdmin))
	expenses.GET("", rd, finH.Expenses)
	expenses.GET("/:id", rd, finH.Expense)
	expenses.POST("", exp, finH.CreateExpense)
	expenses.PUT("/:id", exp, finH.UpdateExpense)
	expenses.POST("/:id/record", exp, finH.RecordExpense)
	expenses.POST("/:id/reverse", exp, finH.ReverseExpense)
	expenses.DELETE("/:id", exp, finH.DeleteExpense)

	// A teacher's own teaching schedule, from published routines only.
	protected.GET("/my-routine", middleware.RequireRoles(models.RoleAdmin, models.RoleTeacher),
		middleware.RequirePermission(models.PermRoutineScheduleOwn), routineH.MyRoutine)

	return r
}
