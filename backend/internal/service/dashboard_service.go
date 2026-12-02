package service

import (
	"context"
	"time"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

const (
	dashboardGrowthMonths   = 6
	dashboardActivityLimit  = 8
	dashboardAdmissionLimit = 5
)

// implementedModules lists modules whose data exists in the database.
// Each future feature flips its module to true and supplies the matching
// dashboard section, keeping the response contract unchanged.
var implementedModules = map[string]bool{
	models.ModuleUsers.Key:         true,
	models.ModuleAcademicYears.Key: true,  // Feature 05
	models.ModuleAcademic.Key:      true,  // Feature 06
	models.ModuleSubjects.Key:      true,  // Feature 07
	models.ModuleEnrollment.Key:    true,  // Feature 08
	models.ModuleStudents.Key:      true,  // Feature 03
	models.ModuleTeachers.Key:      true,  // Feature 04
	models.ModuleAttendance.Key:    true,  // Feature 10
	models.ModuleFees.Key:          true,  // Feature 14 (structures) and 15 (payments)
	models.ModuleExams.Key:         true,  // Feature 11
	models.ModuleNotices.Key:       false, // set when the notice service is connected (Feature 19)
}

var dashboardModules = []models.ModuleInfo{
	models.ModuleUsers,
	models.ModuleAcademicYears,
	models.ModuleAcademic,
	models.ModuleSubjects,
	models.ModuleStudents,
	models.ModuleEnrollment,
	models.ModuleTeachers,
	models.ModuleAttendance,
	models.ModuleFees,
	models.ModuleExams,
	models.ModuleNotices,
}

// DashboardService assembles the admin dashboard.
type DashboardService struct {
	notices interface {
		RecentForDashboard(ctx context.Context, limit int) ([]models.Notice, error)
	}
	repo repository.DashboardRepository
	loc  *time.Location
	now  func() time.Time
}

// NewDashboardService creates a DashboardService. loc is the school's IANA
// timezone, used for "this month" and monthly buckets; it defaults to UTC.
func NewDashboardService(repo repository.DashboardRepository, loc *time.Location) *DashboardService {
	// PostgreSQL needs a real IANA name, which the "Local" location lacks.
	if loc == nil || loc.String() == "Local" || loc.String() == "" {
		loc = time.UTC
	}
	return &DashboardService{repo: repo, loc: loc, now: time.Now}
}

func classDistribution(items []models.ClassDistributionItem) []models.ClassDistributionItem {
	if items == nil {
		return []models.ClassDistributionItem{}
	}
	return items
}

// monthStarts returns the first instant of the last n months (oldest first).
func monthStarts(now time.Time, loc *time.Location, n int) []time.Time {
	local := now.In(loc)
	current := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc)
	out := make([]time.Time, n)
	for i := 0; i < n; i++ {
		out[i] = current.AddDate(0, -(n - 1 - i), 0)
	}
	return out
}

// AdminDashboard builds the admin dashboard from real data. Sections whose
// module is not implemented are explicitly marked unavailable — never zero.
func (s *DashboardService) AdminDashboard(ctx context.Context) (*models.AdminDashboard, error) {
	now := s.now()
	y, m, day := now.In(s.loc).Date()
	today := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	months := monthStarts(now, s.loc, dashboardGrowthMonths)
	snap, err := s.repo.AdminSnapshot(ctx, repository.DashboardQuery{
		MonthStarts:    months,
		Timezone:       s.loc.String(),
		ActivityLimit:  dashboardActivityLimit,
		AdmissionLimit: dashboardAdmissionLimit,
		Today:          today,
	})
	if err != nil {
		return nil, apperror.Internal(err)
	}

	roleSection := func(r models.Role) models.Section[models.RoleMetric] {
		return models.Available(snap.Accounts.ByRole[r])
	}

	d := &models.AdminDashboard{
		GeneratedAt: now.UTC(),
		Timezone:    s.loc.String(),
		Overview: models.DashboardOverview{
			// Students are counted from student records (Feature 03), not login accounts.
			Students: models.Available(snap.Students),
			// Teachers are counted from teacher records (Feature 04), not login accounts.
			Teachers:  models.Available(snap.Teachers),
			Guardians: roleSection(models.RoleGuardian),
			// Classes and sections come from Feature 06; sections are those
			// of the current academic year (zero when no year is current).
			Classes:  models.Available(snap.Classes),
			Sections: models.Available(snap.Sections),
		},
		Accounts:      models.Available(snap.Accounts),
		AccountGrowth: models.Available(snap.AccountGrowth),
		Academic: models.AcademicOverview{
			// Available with no data means no academic year is current yet.
			AcademicYear: academicYearSection(snap.CurrentAcademicYear, today),
			Enrollment: models.Available(models.EnrollmentSummary{
				TotalEnrolled: snap.Students.Active,
				NewThisMonth:  snap.Students.NewThisMonth,
				Monthly:       snap.AdmissionsByMonth,
			}),
			// Students per class in the current academic year, from enrollments
			// (Feature 08); empty when no year is current.
			ClassDistribution: models.Available(classDistribution(snap.ClassDistribution)),
		},
		// Today's attendance in the current academic year (Feature 10).
		Attendance: models.Available(attendanceToday(snap.Attendance, today)),
		// Examinations and published timetables (Feature 11).
		Examinations: models.Available(examSummary(snap.Exams)),
		// Net collections (payments less refunds) and dues from the finance ledger (Feature 15).
		Fees:             models.Available(feeSummary(snap.Fees, months)),
		RecentAdmissions: models.Available(snap.RecentAdmissions),
		RecentNotices:    s.recentNotices(ctx),
		RecentActivity:   models.Available(snap.RecentActivity),
	}
	for _, m := range dashboardModules {
		d.Modules = append(d.Modules, models.ModuleStatus{ModuleInfo: m, Available: implementedModules[m.Key] || (m.Key == models.ModuleNotices.Key && s.notices != nil)})
	}
	return d, nil
}

// academicYearSection reports the current academic year. When none is
// current the section is still available (the module exists) but has no data,
// which clients show as a setup prompt rather than "not implemented".
func academicYearSection(current *models.AcademicYear, today time.Time) models.Section[models.AcademicYearSummary] {
	if current == nil {
		return models.Section[models.AcademicYearSummary]{Status: models.SectionAvailable}
	}
	return models.Available(current.Summary(today))
}

// attendanceToday dates the attendance summary with the school's today.
func attendanceToday(a models.AttendanceSummary, today time.Time) models.AttendanceSummary {
	a.Date = today.Format(models.DateLayout)
	return a
}

// examSummary makes sure the lists serialise as [] rather than null.
func examSummary(e models.ExamSummary) models.ExamSummary {
	if e.Upcoming == nil {
		e.Upcoming = []models.ExamItem{}
	}
	if e.Recent == nil {
		e.Recent = []models.ExamItem{}
	}
	return e
}

// feeSummary fills a zero summary when there is no finance data source.
func feeSummary(f *models.FeeSummary, months []time.Time) models.FeeSummary {
	if f != nil {
		return *f
	}
	out := models.FeeSummary{Currency: "BDT", CollectedThisMonth: "0.00", Outstanding: "0.00", Monthly: []models.MonthAmount{}}
	for _, m := range months {
		out.Monthly = append(out.Monthly, models.MonthAmount{Month: m.Format("2006-01"), Amount: "0.00"})
	}
	return out
}

// SetNotices connects the dashboard's "recent notices" to the notice
// service (Feature 19).
func (s *DashboardService) SetNotices(n *NoticeService) { s.notices = n }

func (s *DashboardService) recentNotices(ctx context.Context) models.Section[[]models.Notice] {
	if s.notices == nil {
		return models.Unavailable[[]models.Notice](models.ModuleNotices)
	}
	list, err := s.notices.RecentForDashboard(ctx, 5)
	if err != nil {
		return models.Available([]models.Notice{})
	}
	return models.Available(list)
}
