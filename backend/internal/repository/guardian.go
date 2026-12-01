package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

var (
	// ErrGuardianAlreadyLinked: the guardian already has an active link to the student.
	ErrGuardianAlreadyLinked = errors.New("guardian already linked to this student")
	// ErrPrimaryGuardianExists: the student already has an active primary guardian.
	ErrPrimaryGuardianExists = errors.New("student already has a primary guardian")
	// ErrNotGuardianAccount: only accounts with the guardian role can be linked.
	ErrNotGuardianAccount = errors.New("account is not a guardian")
	// ErrGuardianLinkInactive: deactivated links are history and never change.
	ErrGuardianLinkInactive = errors.New("guardian link is inactive")
	// ErrGuardianLinkConflict: the link changed since it was read (version).
	ErrGuardianLinkConflict = errors.New("guardian link changed concurrently")
)

// GuardianLinkFilter narrows the administrators' list of links.
type GuardianLinkFilter struct {
	GuardianUserID *uuid.UUID
	StudentID      *uuid.UUID
	Status         *models.Status
	Search         string // guardian name, username, email or student name / admission number
	Page, PageSize int
}

// NewGuardianLink is a link to create.
type NewGuardianLink struct {
	GuardianUserID   uuid.UUID
	StudentID        uuid.UUID
	Relationship     models.GuardianRelationship
	RelationshipNote *string
	IsPrimary        bool
	VerificationNote string
	ActorID          uuid.UUID
}

// GuardianLinkChange is an update of an active link.
type GuardianLinkChange struct {
	Relationship     models.GuardianRelationship
	RelationshipNote *string
	IsPrimary        bool
	Version          int
}

// GuardianRepository stores guardian–student links.
type GuardianRepository interface {
	Links(ctx context.Context, f GuardianLinkFilter) ([]models.GuardianLink, int, error)
	Link(ctx context.Context, id uuid.UUID) (*models.GuardianLink, error)
	CreateLink(ctx context.Context, in NewGuardianLink) (uuid.UUID, error)
	UpdateLink(ctx context.Context, id uuid.UUID, in GuardianLinkChange, actorID uuid.UUID) error
	DeactivateLink(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error

	// ActiveLinks are the signed-in guardian's active links (their children).
	ActiveLinks(ctx context.Context, guardianUserID uuid.UUID) ([]models.GuardianLink, error)
	// ActiveLink is the guardian's active link to one student, or ErrNotFound.
	// Every guardian request about a student is authorised by this lookup.
	ActiveLink(ctx context.Context, guardianUserID, studentID uuid.UUID) (*models.GuardianLink, error)
}
