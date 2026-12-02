package router

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// noStudentAccounts is a student account repository without any links:
// every student account resolves to "no linked student record".
type noStudentAccounts struct{}

func (noStudentAccounts) StudentForAccount(context.Context, uuid.UUID) (*models.StudentRef, error) {
	return nil, repository.ErrNotFound
}
func (noStudentAccounts) AccountLink(context.Context, uuid.UUID) (*models.StudentAccountLink, error) {
	return nil, repository.ErrNotFound
}
func (noStudentAccounts) LinkAccount(context.Context, uuid.UUID, uuid.UUID, string, uuid.UUID) error {
	return repository.ErrNotStudentAccount
}
func (noStudentAccounts) UnlinkAccount(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, repository.ErrNotFound
}
func (noStudentAccounts) UpdateContact(context.Context, uuid.UUID, repository.StudentContact, uuid.UUID) error {
	return repository.ErrNotFound
}
