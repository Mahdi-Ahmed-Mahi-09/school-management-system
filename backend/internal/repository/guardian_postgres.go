package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// PostgresGuardianRepository stores guardian–student links in PostgreSQL.
type PostgresGuardianRepository struct {
	db *pgxpool.Pool
}

// NewPostgresGuardianRepository creates the repository.
func NewPostgresGuardianRepository(db *pgxpool.Pool) *PostgresGuardianRepository {
	return &PostgresGuardianRepository{db: db}
}

const guardianLinkSelect = `
	SELECT l.id, g.id, g.first_name || ' ' || g.last_name, g.username, g.email, g.phone, g.status,
	       s.id, s.admission_number, s.full_name, s.status, s.photo_updated_at,
	       l.relationship, l.relationship_note, l.is_primary, l.status, l.verification_note,
	       l.linked_by, lb.first_name || ' ' || lb.last_name, l.linked_at,
	       l.deactivated_by, db.first_name || ' ' || db.last_name, l.deactivated_at, l.deactivation_reason, l.version, l.updated_at
	FROM guardian_student_links l
	JOIN users g ON g.id = l.guardian_user_id
	JOIN students s ON s.id = l.student_id
	LEFT JOIN users lb ON lb.id = l.linked_by
	LEFT JOIN users db ON db.id = l.deactivated_by`

func scanGuardianLink(row pgx.Row) (*models.GuardianLink, error) {
	var (
		l                    models.GuardianLink
		gStatus, sStatus     string
		lStatus, rel         string
		photo                *time.Time
		linkedBy, deactBy    *uuid.UUID
		linkedName, deactNam *string
	)
	err := row.Scan(&l.ID, &l.Guardian.ID, &l.Guardian.FullName, &l.Guardian.Username, &l.Guardian.Email, &l.Guardian.Phone, &gStatus,
		&l.Student.ID, &l.Student.AdmissionNumber, &l.Student.FullName, &sStatus, &photo,
		&rel, &l.RelationshipNote, &l.IsPrimary, &lStatus, &l.VerificationNote,
		&linkedBy, &linkedName, &l.LinkedAt, &deactBy, &deactNam, &l.DeactivatedAt, &l.DeactivationReason, &l.Version, &l.UpdatedAt)
	if err != nil {
		return nil, err
	}
	l.Guardian.Status, l.Student.Status, l.Status = models.Status(gStatus), models.Status(sStatus), models.Status(lStatus)
	l.Relationship = models.GuardianRelationship(rel)
	st := models.Student{ID: l.Student.ID, PhotoUpdatedAt: photo}
	l.Student.PhotoURL = st.PhotoURL()
	l.LinkedBy, l.DeactivatedBy = actorRef(linkedBy, linkedName), actorRef(deactBy, deactNam)
	return &l, nil
}

func collectGuardianLinks(rows pgx.Rows) ([]models.GuardianLink, error) {
	defer rows.Close()
	out := []models.GuardianLink{}
	for rows.Next() {
		l, err := scanGuardianLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

func mapGuardianError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "guardian_links_one_active":
			return ErrGuardianAlreadyLinked
		case pgErr.Code == "23505" && pgErr.ConstraintName == "guardian_links_one_primary":
			return ErrPrimaryGuardianExists
		case pgErr.Code == "23514" && pgErr.ConstraintName == "guardian_links_guardian_role":
			return ErrNotGuardianAccount
		case pgErr.Code == "23514" && pgErr.ConstraintName == "guardian_links_history":
			return ErrGuardianLinkInactive
		case pgErr.Code == "23503":
			return ErrNotFound
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Links lists links for administrators (active first, newest first).
func (r *PostgresGuardianRepository) Links(ctx context.Context, f GuardianLinkFilter) ([]models.GuardianLink, int, error) {
	where, args := []string{"TRUE"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.GuardianUserID != nil {
		add("l.guardian_user_id = $%d", *f.GuardianUserID)
	}
	if f.StudentID != nil {
		add("l.student_id = $%d", *f.StudentID)
	}
	if f.Status != nil {
		add("l.status = $%d", string(*f.Status))
	}
	if f.Search != "" {
		args = append(args, "%"+escapeLike(f.Search)+"%")
		n := len(args)
		where = append(where, fmt.Sprintf(`(g.first_name || ' ' || g.last_name ILIKE $%[1]d OR g.username ILIKE $%[1]d OR g.email ILIKE $%[1]d
			OR s.full_name ILIKE $%[1]d OR s.admission_number ILIKE $%[1]d)`, n))
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM guardian_student_links l JOIN users g ON g.id = l.guardian_user_id
		JOIN students s ON s.id = l.student_id WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, fmt.Sprintf(guardianLinkSelect+` WHERE %s
		ORDER BY l.status = 'active' DESC, l.linked_at DESC, l.id LIMIT $%d OFFSET $%d`, cond, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	out, err := collectGuardianLinks(rows)
	return out, total, err
}

// Link reads one link.
func (r *PostgresGuardianRepository) Link(ctx context.Context, id uuid.UUID) (*models.GuardianLink, error) {
	l, err := scanGuardianLink(r.db.QueryRow(ctx, guardianLinkSelect+` WHERE l.id = $1`, id))
	if err != nil {
		return nil, mapGuardianError(err)
	}
	return l, nil
}

// CreateLink links a guardian account to a student. The guardian account is
// locked and checked (role guardian, active), the student must exist.
func (r *PostgresGuardianRepository) CreateLink(ctx context.Context, in NewGuardianLink) (uuid.UUID, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var role, status string
		err := tx.QueryRow(ctx, `SELECT role, status FROM users WHERE id = $1 FOR SHARE`, in.GuardianUserID).Scan(&role, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotGuardianAccount
		}
		if err != nil {
			return err
		}
		if role != string(models.RoleGuardian) || status != string(models.StatusActive) {
			return ErrNotGuardianAccount
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM students WHERE id = $1)`, in.StudentID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		if in.IsPrimary {
			if err := clearPrimary(ctx, tx, in.StudentID, uuid.Nil); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `INSERT INTO guardian_student_links
			(guardian_user_id, student_id, relationship, relationship_note, is_primary, verification_note, linked_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			in.GuardianUserID, in.StudentID, string(in.Relationship), in.RelationshipNote, in.IsPrimary, in.VerificationNote, in.ActorID).Scan(&id)
	})
	if err != nil {
		return uuid.Nil, mapGuardianError(err)
	}
	return id, nil
}

// UpdateLink changes an active link's relationship and primary flag.
// Making a link primary moves the primary flag from the student's previous
// primary guardian in the same transaction.
func (r *PostgresGuardianRepository) UpdateLink(ctx context.Context, id uuid.UUID, in GuardianLinkChange, _ uuid.UUID) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var studentID uuid.UUID
		var status string
		var version int
		err := tx.QueryRow(ctx, `SELECT student_id, status, version FROM guardian_student_links WHERE id = $1 FOR UPDATE`, id).Scan(&studentID, &status, &version)
		if err != nil {
			return err
		}
		if status != string(models.StatusActive) {
			return ErrGuardianLinkInactive
		}
		if version != in.Version {
			return ErrGuardianLinkConflict
		}
		if in.IsPrimary {
			if err := clearPrimary(ctx, tx, studentID, id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE guardian_student_links SET relationship = $2, relationship_note = $3, is_primary = $4,
			version = version + 1, updated_at = now() WHERE id = $1`, id, string(in.Relationship), in.RelationshipNote, in.IsPrimary)
		return err
	})
	return mapGuardianError(err)
}

// clearPrimary removes the primary flag from the student's other active links.
func clearPrimary(ctx context.Context, tx pgx.Tx, studentID, except uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE guardian_student_links SET is_primary = false, version = version + 1, updated_at = now()
		WHERE student_id = $1 AND is_primary AND status = 'active' AND id <> $2`, studentID, except)
	return err
}

// DeactivateLink ends a link; the guardian loses access immediately.
func (r *PostgresGuardianRepository) DeactivateLink(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `UPDATE guardian_student_links SET status = 'inactive', is_primary = false, deactivated_by = $2,
		deactivated_at = now(), deactivation_reason = $3, version = version + 1, updated_at = now() WHERE id = $1 AND status = 'active'`,
		id, actorID, reason)
	if err != nil {
		return mapGuardianError(err)
	}
	if tag.RowsAffected() == 0 {
		return r.whyUnchanged(ctx, id)
	}
	return nil
}

func (r *PostgresGuardianRepository) whyUnchanged(ctx context.Context, id uuid.UUID) error {
	var status string
	err := r.db.QueryRow(ctx, `SELECT status FROM guardian_student_links WHERE id = $1`, id).Scan(&status)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case status != string(models.StatusActive):
		return ErrGuardianLinkInactive
	}
	return ErrGuardianLinkConflict
}

// ActiveLinks lists a guardian's active links, primary and oldest first.
func (r *PostgresGuardianRepository) ActiveLinks(ctx context.Context, guardianUserID uuid.UUID) ([]models.GuardianLink, error) {
	rows, err := r.db.Query(ctx, guardianLinkSelect+` WHERE l.guardian_user_id = $1 AND l.status = 'active'
		ORDER BY lower(s.full_name), s.id`, guardianUserID)
	if err != nil {
		return nil, err
	}
	return collectGuardianLinks(rows)
}

// ActiveLink returns the guardian's active link to a student, or ErrNotFound.
func (r *PostgresGuardianRepository) ActiveLink(ctx context.Context, guardianUserID, studentID uuid.UUID) (*models.GuardianLink, error) {
	l, err := scanGuardianLink(r.db.QueryRow(ctx, guardianLinkSelect+` WHERE l.guardian_user_id = $1 AND l.student_id = $2 AND l.status = 'active'`,
		guardianUserID, studentID))
	if err != nil {
		return nil, mapGuardianError(err)
	}
	return l, nil
}
