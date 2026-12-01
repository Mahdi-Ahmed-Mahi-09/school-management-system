package router

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// noGuardianLinks is a guardian repository without any links: every child
// lookup is "not found", as for a guardian who isn't linked to the student.
type noGuardianLinks struct{}

func (noGuardianLinks) Links(context.Context, repository.GuardianLinkFilter) ([]models.GuardianLink, int, error) {
	return []models.GuardianLink{}, 0, nil
}
func (noGuardianLinks) Link(context.Context, uuid.UUID) (*models.GuardianLink, error) {
	return nil, repository.ErrNotFound
}
func (noGuardianLinks) CreateLink(context.Context, repository.NewGuardianLink) (uuid.UUID, error) {
	return uuid.Nil, repository.ErrNotGuardianAccount
}
func (noGuardianLinks) UpdateLink(context.Context, uuid.UUID, repository.GuardianLinkChange, uuid.UUID) error {
	return repository.ErrNotFound
}
func (noGuardianLinks) DeactivateLink(context.Context, uuid.UUID, string, uuid.UUID) error {
	return repository.ErrNotFound
}
func (noGuardianLinks) ActiveLinks(context.Context, uuid.UUID) ([]models.GuardianLink, error) {
	return []models.GuardianLink{}, nil
}
func (noGuardianLinks) ActiveLink(context.Context, uuid.UUID, uuid.UUID) (*models.GuardianLink, error) {
	return nil, repository.ErrNotFound
}
