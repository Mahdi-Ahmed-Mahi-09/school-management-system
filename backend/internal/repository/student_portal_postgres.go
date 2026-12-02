package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// PostgresStudentPortalRepository stores student account links in PostgreSQL.
type PostgresStudentPortalRepository struct {
	db *pgxpool.Pool
}

// NewPostgresStudentPortalRepository creates the repository.
func NewPostgresStudentPortalRepository(db *pgxpool.Pool) *PostgresStudentPortalRepository {
	return &PostgresStudentPortalRepository{db: db}
}

var _ StudentPortalRepository = (*PostgresStudentPortalRepository)(nil)

func mapStudentAccountError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "students_user_id_key":
			return ErrAccountLinkedElsewhere
		case "students_account_student_role":
			return ErrNotStudentAccount
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// StudentForAccount resolves the record linked to an account.
func (r *PostgresStudentPortalRepository) StudentForAccount(ctx context.Context, userID uuid.UUID) (*models.StudentRef, error) {
	var (
		s      models.StudentRef
		status string
		photo  *time.Time
	)
	err := r.db.QueryRow(ctx, `SELECT id, admission_number, full_name, status, photo_updated_at FROM students WHERE user_id = $1`, userID).
		Scan(&s.ID, &s.AdmissionNumber, &s.FullName, &status, &photo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("resolve student for account: %w", err)
	}
	s.Status = models.Status(status)
	s.PhotoURL = models.MyPhotoURL(photo)
	return &s, nil
}

// AccountLink reads a record's account link.
func (r *PostgresStudentPortalRepository) AccountLink(ctx context.Context, studentID uuid.UUID) (*models.StudentAccountLink, error) {
	var (
		l                              models.StudentAccountLink
		sStatus                        string
		photo                          *time.Time
		uID                            *uuid.UUID
		uName, uUser, uEmail, uRole, u *string
		uLogin                         *time.Time
		byID                           *uuid.UUID
		byName                         *string
	)
	err := r.db.QueryRow(ctx, `
		SELECT s.id, s.admission_number, s.full_name, s.status, s.photo_updated_at,
		       u.id, u.first_name || ' ' || u.last_name, u.username, u.email, u.role, u.status, u.last_login_at,
		       s.account_linked_at, s.account_linked_by, lb.first_name || ' ' || lb.last_name, s.account_verification_note
		FROM students s
		LEFT JOIN users u ON u.id = s.user_id
		LEFT JOIN users lb ON lb.id = s.account_linked_by
		WHERE s.id = $1`, studentID).
		Scan(&l.Student.ID, &l.Student.AdmissionNumber, &l.Student.FullName, &sStatus, &photo,
			&uID, &uName, &uUser, &uEmail, &uRole, &u, &uLogin, &l.LinkedAt, &byID, &byName, &l.VerificationNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read student account link: %w", err)
	}
	l.Student.Status = models.Status(sStatus)
	st := models.Student{ID: l.Student.ID, PhotoUpdatedAt: photo}
	l.Student.PhotoURL = st.PhotoURL()
	if uID == nil {
		// The account was deleted (ON DELETE SET NULL) or never linked.
		l.LinkedAt, l.VerificationNote = nil, nil
		return &l, nil
	}
	l.Account = &models.StudentAccountRef{ID: *uID, FullName: *uName, Username: *uUser, Email: *uEmail, Role: models.Role(*uRole),
		Status: models.Status(*u), LastLoginAt: uLogin}
	l.LinkedBy = actorRef(byID, byName)
	return &l, nil
}

// LinkAccount links an active student account to a record that has none.
// The account and record rows are locked so concurrent links can't both
// succeed; the unique index and trigger enforce the same rules again.
func (r *PostgresStudentPortalRepository) LinkAccount(ctx context.Context, studentID, userID uuid.UUID, note string, actorID uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var role, status string
		err := tx.QueryRow(ctx, `SELECT role, status FROM users WHERE id = $1 FOR SHARE`, userID).Scan(&role, &status)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (role != string(models.RoleStudent) || status != string(models.StatusActive))) {
			return ErrNotStudentAccount
		}
		if err != nil {
			return err
		}
		var current *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM students WHERE id = $1 FOR UPDATE`, studentID).Scan(&current); err != nil {
			return mapStudentAccountError(err)
		}
		if current != nil {
			return ErrStudentHasAccount
		}
		var other uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM students WHERE user_id = $1`, userID).Scan(&other)
		if err == nil {
			return ErrAccountLinkedElsewhere
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE students SET user_id = $2, account_linked_at = now(), account_linked_by = $3, account_verification_note = $4
			WHERE id = $1`, studentID, userID, actorID, note)
		return mapStudentAccountError(err)
	})
}

// UnlinkAccount removes the record's account link; access ends at once.
func (r *PostgresStudentPortalRepository) UnlinkAccount(ctx context.Context, studentID uuid.UUID, _ uuid.UUID) (uuid.UUID, error) {
	var old uuid.UUID
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var current *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM students WHERE id = $1 FOR UPDATE`, studentID).Scan(&current); err != nil {
			return mapStudentAccountError(err)
		}
		if current == nil {
			return ErrStudentNoAccount
		}
		old = *current
		_, err := tx.Exec(ctx, `
			UPDATE students SET user_id = NULL, account_linked_at = NULL, account_linked_by = NULL, account_verification_note = NULL
			WHERE id = $1`, studentID)
		return err
	})
	return old, err
}

// UpdateContact changes only phone, email and address.
func (r *PostgresStudentPortalRepository) UpdateContact(ctx context.Context, studentID uuid.UUID, c StudentContact, actorID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE students SET phone = $2, email = $3, address = $4, updated_by = $5, updated_at = now()
		WHERE id = $1`, studentID, c.Phone, c.Email, c.Address, actorID)
	if err != nil {
		return fmt.Errorf("update student contact: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
