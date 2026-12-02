package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// PortalTeacher is the teacher record linked to a login account.
type PortalTeacher struct {
	ID             uuid.UUID
	EmployeeID     string
	FullName       string
	Status         models.Status
	PhotoUpdatedAt *time.Time
}

// TeacherContact is what a teacher may change on their own record.
type TeacherContact struct {
	Phone   string
	Email   *string
	Address *string
}

// TeacherStudentFilter lists students of the given sections.
type TeacherStudentFilter struct {
	SectionIDs     []uuid.UUID
	Search         string
	Status         *models.EnrollmentStatus
	Page, PageSize int
}

// TeacherStudent is a student in one of a teacher's sections.
type TeacherStudent struct {
	EnrollmentID   uuid.UUID
	StudentID      uuid.UUID
	Admission      string
	FullName       string
	StudentStatus  models.Status
	PhotoUpdatedAt *time.Time
	RollNumber     int
	Status         models.EnrollmentStatus
	AcademicYear   models.YearRef
	Class          models.ClassRef
	Section        models.SectionRef
}

// TeacherPortalRepository resolves the signed-in teacher and reads the
// students of their sections. Assignments, attendance, marks, routines and
// results are read through the existing modules.
type TeacherPortalRepository interface {
	// TeacherForAccount is the teacher record linked to the account (ErrNotFound if none).
	TeacherForAccount(ctx context.Context, userID uuid.UUID) (*PortalTeacher, error)
	// UpdateContact changes only phone, email and address.
	UpdateContact(ctx context.Context, teacherID uuid.UUID, c TeacherContact, actorID uuid.UUID) error
	// Students lists the enrollments of the given sections.
	Students(ctx context.Context, f TeacherStudentFilter) ([]TeacherStudent, int, error)
	// StudentInSections is a student's enrollment in one of the sections, preferring the newest year (ErrNotFound if none).
	StudentInSections(ctx context.Context, studentID uuid.UUID, sectionIDs []uuid.UUID) (*TeacherStudent, error)
	// EnrolledCounts counts currently enrolled students per section.
	EnrolledCounts(ctx context.Context, sectionIDs []uuid.UUID) (map[uuid.UUID]int, error)
}
