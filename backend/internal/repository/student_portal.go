package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// Errors returned when linking student accounts (Feature 17).
var (
	// ErrStudentHasAccount: the record is already linked to an account.
	ErrStudentHasAccount = errors.New("student record already has a linked account")
	// ErrAccountLinkedElsewhere: the account is linked to another record.
	ErrAccountLinkedElsewhere = errors.New("account is already linked to another student record")
	// ErrNotStudentAccount: the account isn't an active student account.
	ErrNotStudentAccount = errors.New("account is not an active student account")
	// ErrStudentNoAccount: the record has no linked account to remove.
	ErrStudentNoAccount = errors.New("student record has no linked account")
)

// StudentContact is the contact information a student may change on their
// own record: phone, email and address. Nothing else.
type StudentContact struct {
	Phone   *string
	Email   *string
	Address string
}

// StudentPortalRepository resolves and manages the link between a student
// record and its login account.
type StudentPortalRepository interface {
	// StudentForAccount is the student record linked to the account
	// (ErrNotFound when none).
	StudentForAccount(ctx context.Context, userID uuid.UUID) (*models.StudentRef, error)
	// AccountLink is a record's link (Account nil when unlinked).
	AccountLink(ctx context.Context, studentID uuid.UUID) (*models.StudentAccountLink, error)
	// LinkAccount links an active student account to an unlinked record.
	LinkAccount(ctx context.Context, studentID, userID uuid.UUID, verificationNote string, actorID uuid.UUID) error
	// UnlinkAccount removes the record's link and returns the old account id.
	UnlinkAccount(ctx context.Context, studentID uuid.UUID, actorID uuid.UUID) (uuid.UUID, error)
	// UpdateContact changes only the record's phone, email and address.
	UpdateContact(ctx context.Context, studentID uuid.UUID, c StudentContact, actorID uuid.UUID) error
}
