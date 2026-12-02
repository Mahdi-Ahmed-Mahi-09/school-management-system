package router

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// noTeacherAccounts is a teacher portal repository where no account is
// linked to a teacher record.
type noTeacherAccounts struct{}

func (noTeacherAccounts) TeacherForAccount(context.Context, uuid.UUID) (*repository.PortalTeacher, error) {
	return nil, repository.ErrNotFound
}
func (noTeacherAccounts) UpdateContact(context.Context, uuid.UUID, repository.TeacherContact, uuid.UUID) error {
	return repository.ErrNotFound
}
func (noTeacherAccounts) Students(context.Context, repository.TeacherStudentFilter) ([]repository.TeacherStudent, int, error) {
	return []repository.TeacherStudent{}, 0, nil
}
func (noTeacherAccounts) StudentInSections(context.Context, uuid.UUID, []uuid.UUID) (*repository.TeacherStudent, error) {
	return nil, repository.ErrNotFound
}
func (noTeacherAccounts) EnrolledCounts(context.Context, []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
