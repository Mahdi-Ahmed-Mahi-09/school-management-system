package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// PostgresSystemRepository implements SystemRepository.
type PostgresSystemRepository struct {
	db *pgxpool.Pool
}

// NewPostgresSystemRepository creates the system repository.
func NewPostgresSystemRepository(db *pgxpool.Pool) *PostgresSystemRepository {
	return &PostgresSystemRepository{db: db}
}

func decodeJSON(raw []byte) any {
	if raw == nil {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

// Settings returns every stored (non-default) setting.
func (r *PostgresSystemRepository) Settings(ctx context.Context) (map[string]models.StoredSetting, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.key, s.value::text, s.version, s.updated_by, u.first_name || ' ' || u.last_name, s.updated_at
		FROM system_settings s LEFT JOIN users u ON u.id = s.updated_by`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]models.StoredSetting{}
	for rows.Next() {
		var (
			st    models.StoredSetting
			raw   string
			by    *uuid.UUID
			byNam *string
		)
		if err := rows.Scan(&st.Key, &raw, &st.Version, &by, &byNam, &st.UpdatedAt); err != nil {
			return nil, err
		}
		st.Value = decodeJSON([]byte(raw))
		st.UpdatedBy = actorRef(by, byNam)
		out[st.Key] = st
	}
	return out, rows.Err()
}

// SaveSettings writes changed settings, their history and one activity log
// entry in a single transaction. A setting changed by someone else since it
// was read (version mismatch) aborts everything with ErrSettingsConflict.
func (r *PostgresSystemRepository) SaveSettings(ctx context.Context, writes []SettingWrite, actorID uuid.UUID, reason *string, summary string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		keys := make([]string, 0, len(writes))
		for _, w := range writes {
			value, err := json.Marshal(w.Value)
			if err != nil {
				return err
			}
			var tag int64
			if w.ExpectVersion == 0 {
				ct, err := tx.Exec(ctx, `INSERT INTO system_settings (key, value, updated_by) VALUES ($1, $2::jsonb, $3) ON CONFLICT (key) DO NOTHING`, w.Key, string(value), actorID)
				if err != nil {
					return err
				}
				tag = ct.RowsAffected()
			} else {
				ct, err := tx.Exec(ctx, `
					UPDATE system_settings SET value = $2::jsonb, version = version + 1, updated_by = $3, updated_at = now()
					WHERE key = $1 AND version = $4`, w.Key, string(value), actorID, w.ExpectVersion)
				if err != nil {
					return err
				}
				tag = ct.RowsAffected()
			}
			if tag == 0 {
				return ErrSettingsConflict
			}
			var prev *string
			if w.Previous != nil {
				b, err := json.Marshal(w.Previous)
				if err != nil {
					return err
				}
				s := string(b)
				prev = &s
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO setting_changes (setting_key, previous_value, new_value, reason, changed_by)
				VALUES ($1, $2::jsonb, $3::jsonb, $4, $5)`, w.Key, prev, string(value), reason, actorID); err != nil {
				return err
			}
			keys = append(keys, w.Key)
		}
		meta := map[string]any{"keys": keys}
		if reason != nil {
			meta["reason"] = *reason
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO activity_logs (actor_id, action, entity_type, summary, metadata)
			VALUES ($1, $2, 'settings', left($3, 255), $4)`, actorID, models.ActivitySettingsUpdated, summary, meta)
		return err
	})
}

// SettingChanges lists the settings history, newest first.
func (r *PostgresSystemRepository) SettingChanges(ctx context.Context, key string, page, size int) ([]models.SettingChange, int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.id, c.setting_key, c.previous_value::text, c.new_value::text, c.reason, c.changed_by,
		       u.first_name || ' ' || u.last_name, c.changed_at, count(*) OVER ()
		FROM setting_changes c LEFT JOIN users u ON u.id = c.changed_by
		WHERE ($1 = '' OR c.setting_key = $1)
		ORDER BY c.changed_at DESC, c.id DESC LIMIT $2 OFFSET $3`, key, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, total := []models.SettingChange{}, 0
	for rows.Next() {
		var (
			c          models.SettingChange
			prev       *string
			next       string
			by         *uuid.UUID
			byName     *string
			totalCount int
		)
		if err := rows.Scan(&c.ID, &c.Key, &prev, &next, &c.Reason, &by, &byName, &c.ChangedAt, &totalCount); err != nil {
			return nil, 0, err
		}
		if prev != nil {
			c.PreviousValue = decodeJSON([]byte(*prev))
		}
		c.NewValue = decodeJSON([]byte(next))
		c.ChangedBy = actorRef(by, byName)
		total = totalCount
		out = append(out, c)
	}
	return out, total, rows.Err()
}

const profileColumns = `p.school_name, p.school_code, p.address, p.phone, p.email, p.website, p.established_year, p.principal_name,
	p.logo_data IS NOT NULL, p.logo_updated_at, p.version, p.updated_by, u.first_name || ' ' || u.last_name, p.updated_at`

func scanProfile(row pgx.Row) (*models.SchoolProfile, error) {
	p := &models.SchoolProfile{Configured: true}
	var (
		year   *int16
		by     *uuid.UUID
		byName *string
		upd    time.Time
	)
	if err := row.Scan(&p.SchoolName, &p.SchoolCode, &p.Address, &p.Phone, &p.Email, &p.Website, &year, &p.PrincipalName,
		&p.HasLogo, &p.LogoUpdatedAt, &p.Version, &by, &byName, &upd); err != nil {
		return nil, err
	}
	if year != nil {
		y := int(*year)
		p.EstablishedYear = &y
	}
	p.UpdatedBy = actorRef(by, byName)
	p.UpdatedAt = &upd
	return p, nil
}

// Profile returns the school profile (Configured false when never saved).
func (r *PostgresSystemRepository) Profile(ctx context.Context) (*models.SchoolProfile, error) {
	p, err := scanProfile(r.db.QueryRow(ctx, `SELECT `+profileColumns+` FROM school_profile p LEFT JOIN users u ON u.id = p.updated_by WHERE p.id = 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return &models.SchoolProfile{}, nil
	}
	return p, err
}

// SaveProfile creates (version 0) or updates the profile with optimistic locking.
func (r *PostgresSystemRepository) SaveProfile(ctx context.Context, w ProfileWrite, version int, actorID uuid.UUID) (*models.SchoolProfile, error) {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var n int64
		if version == 0 {
			ct, err := tx.Exec(ctx, `
				INSERT INTO school_profile (id, school_name, school_code, address, phone, email, website, established_year, principal_name, updated_by)
				VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT (id) DO NOTHING`,
				w.SchoolName, w.SchoolCode, w.Address, w.Phone, w.Email, w.Website, w.EstablishedYear, w.PrincipalName, actorID)
			if err != nil {
				return err
			}
			n = ct.RowsAffected()
		} else {
			ct, err := tx.Exec(ctx, `
				UPDATE school_profile SET school_name = $1, school_code = $2, address = $3, phone = $4, email = $5, website = $6,
				       established_year = $7, principal_name = $8, updated_by = $9, version = version + 1, updated_at = now()
				WHERE id = 1 AND version = $10`,
				w.SchoolName, w.SchoolCode, w.Address, w.Phone, w.Email, w.Website, w.EstablishedYear, w.PrincipalName, actorID, version)
			if err != nil {
				return err
			}
			n = ct.RowsAffected()
		}
		if n == 0 {
			return ErrProfileConflict
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO activity_logs (actor_id, action, entity_type, summary, metadata)
			VALUES ($1, $2, 'settings', $3, $4)`, actorID, models.ActivitySchoolProfileUpdated, "Updated the school information",
			map[string]any{"fields": w.Changed})
		return err
	})
	if err != nil {
		return nil, err
	}
	return r.Profile(ctx)
}

// Logo returns the school logo.
func (r *PostgresSystemRepository) Logo(ctx context.Context) ([]byte, string, time.Time, error) {
	var (
		data []byte
		ct   *string
		at   *time.Time
	)
	err := r.db.QueryRow(ctx, `SELECT logo_data, logo_content_type, logo_updated_at FROM school_profile WHERE id = 1`).Scan(&data, &ct, &at)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && data == nil) {
		return nil, "", time.Time{}, ErrNotFound
	}
	if err != nil {
		return nil, "", time.Time{}, err
	}
	return data, *ct, *at, nil
}

// SetLogo stores (data non-nil) or removes the logo.
func (r *PostgresSystemRepository) SetLogo(ctx context.Context, data []byte, contentType string, actorID uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var ct *string
		if data != nil {
			ct = &contentType
		}
		tag, err := tx.Exec(ctx, `
			UPDATE school_profile SET logo_data = $1, logo_content_type = $2, logo_updated_at = CASE WHEN $1::bytea IS NULL THEN NULL ELSE now() END,
			       updated_by = $3, version = version + 1, updated_at = now()
			WHERE id = 1`, data, ct, actorID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrProfileMissing
		}
		summary := "Updated the school logo"
		if data == nil {
			summary = "Removed the school logo"
		}
		_, err = tx.Exec(ctx, `INSERT INTO activity_logs (actor_id, action, entity_type, summary) VALUES ($1, $2, 'settings', $3)`,
			actorID, models.ActivitySchoolLogoUpdated, summary)
		return err
	})
}

// ---- audit trail ----

const auditColumns = `l.id, l.action, l.entity_type, l.entity_id, l.summary, l.metadata, l.created_at,
	l.actor_id, u.first_name || ' ' || u.last_name, u.username, u.role`

func scanAudit(row pgx.Row, extra ...any) (*models.AuditEntry, error) {
	var (
		e        models.AuditEntry
		meta     map[string]any
		actorID  *uuid.UUID
		name     *string
		username *string
		role     *string
	)
	dest := append([]any{&e.ID, &e.Action, &e.EntityType, &e.EntityID, &e.Summary, &meta, &e.CreatedAt, &actorID, &name, &username, &role}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	e.Module = e.EntityType
	e.Metadata = meta
	if actorID != nil {
		a := &models.AuditActor{ID: *actorID}
		if name != nil {
			a.Name = *name
		}
		if username != nil {
			a.Username = *username
		}
		if role != nil {
			a.Role = models.Role(*role)
		}
		e.Actor = a
	}
	return &e, nil
}

// AuditLogs lists activity log entries, newest first.
func (r *PostgresSystemRepository) AuditLogs(ctx context.Context, f AuditFilter) ([]models.AuditEntry, int, error) {
	q := &sqlBuilder{}
	where := []string{"TRUE"}
	if f.ActorID != nil {
		where = append(where, "l.actor_id = "+q.arg(*f.ActorID))
	}
	if f.Module != "" {
		where = append(where, "l.entity_type = "+q.arg(f.Module))
	}
	if f.Action != "" {
		where = append(where, "l.action = "+q.arg(f.Action))
	}
	if f.From != nil {
		where = append(where, "l.created_at >= "+q.arg(*f.From))
	}
	if f.To != nil {
		where = append(where, "l.created_at < "+q.arg(f.To.AddDate(0, 0, 1)))
	}
	if f.Search != "" {
		where = append(where, "(l.summary ILIKE "+q.arg("%"+escapeLike(f.Search)+"%")+" OR l.action ILIKE "+q.arg("%"+escapeLike(f.Search)+"%")+")")
	}
	sql := fmt.Sprintf(`SELECT %s, count(*) OVER () FROM activity_logs l LEFT JOIN users u ON u.id = l.actor_id
		WHERE %s ORDER BY l.created_at DESC, l.id DESC LIMIT %s OFFSET %s`,
		auditColumns, strings.Join(where, " AND "), q.arg(f.PageSize), q.arg((f.Page-1)*f.PageSize))
	rows, err := r.db.Query(ctx, sql, q.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, total := []models.AuditEntry{}, 0
	for rows.Next() {
		var n int
		e, err := scanAudit(rows, &n)
		if err != nil {
			return nil, 0, err
		}
		total = n
		out = append(out, *e)
	}
	return out, total, rows.Err()
}

// AuditLog returns one entry.
func (r *PostgresSystemRepository) AuditLog(ctx context.Context, id int64) (*models.AuditEntry, error) {
	e, err := scanAudit(r.db.QueryRow(ctx, `SELECT `+auditColumns+` FROM activity_logs l LEFT JOIN users u ON u.id = l.actor_id WHERE l.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return e, err
}

// AuditOptions lists the filter choices present in the log.
func (r *PostgresSystemRepository) AuditOptions(ctx context.Context) (*AuditOptions, error) {
	out := &AuditOptions{Modules: []string{}, Actions: []string{}, Actors: []models.AuditActor{}}
	list := func(sql string, dst *[]string) error {
		rows, err := r.db.Query(ctx, sql)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return err
			}
			*dst = append(*dst, s)
		}
		return rows.Err()
	}
	if err := list(`SELECT DISTINCT entity_type FROM activity_logs ORDER BY 1`, &out.Modules); err != nil {
		return nil, err
	}
	if err := list(`SELECT DISTINCT action FROM activity_logs ORDER BY 1`, &out.Actions); err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.first_name || ' ' || u.last_name, u.username, u.role FROM users u
		WHERE EXISTS (SELECT 1 FROM activity_logs l WHERE l.actor_id = u.id)
		ORDER BY 2 LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a models.AuditActor
		var role string
		if err := rows.Scan(&a.ID, &a.Name, &a.Username, &role); err != nil {
			return nil, err
		}
		a.Role = models.Role(role)
		out.Actors = append(out.Actors, a)
	}
	return out, rows.Err()
}

// ---- overview and health ----

// CurrentYear returns the current academic year, or nil.
func (r *PostgresSystemRepository) CurrentYear(ctx context.Context) (*models.YearRef, error) {
	var y models.YearRef
	var start, end time.Time
	err := r.db.QueryRow(ctx, `SELECT id, name, status, is_current, start_date, end_date FROM academic_years WHERE is_current LIMIT 1`).
		Scan(&y.ID, &y.Name, &y.Status, &y.IsCurrent, &start, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	y.StartDate, y.EndDate = start.Format(models.DateLayout), end.Format(models.DateLayout)
	return &y, nil
}

// Overview counts the school's records in one statement.
func (r *PostgresSystemRepository) Overview(ctx context.Context, yearID *uuid.UUID, today time.Time) (*OverviewCounts, error) {
	c := &OverviewCounts{}
	var avg *int64
	err := r.db.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM students), (SELECT count(*) FROM students WHERE status = 'active'),
		  (SELECT count(*) FROM teachers), (SELECT count(*) FROM teachers WHERE status = 'active'),
		  (SELECT count(*) FROM users WHERE role = 'guardian'), (SELECT count(*) FROM users WHERE role = 'guardian' AND status = 'active'),
		  (SELECT count(*) FROM classes WHERE status = 'active'),
		  (SELECT count(*) FROM sections WHERE status = 'active' AND academic_year_id = $1),
		  (SELECT count(*) FROM subjects WHERE status = 'active'),
		  (SELECT count(*) FROM users), (SELECT count(*) FROM users WHERE status = 'active'),
		  (SELECT count(*) FROM student_enrollments WHERE academic_year_id = $1 AND status = 'enrolled'),
		  (SELECT count(*) FROM student_enrollments WHERE academic_year_id = $1),
		  (SELECT count(*) FROM examinations WHERE academic_year_id = $1 AND status IN ('published', 'completed')),
		  (SELECT count(*) FROM examinations WHERE academic_year_id = $1 AND status = 'published' AND end_date >= $2),
		  (SELECT count(*) FROM examinations WHERE academic_year_id = $1),
		  (SELECT count(*) FROM exam_results r JOIN examinations e ON e.id = r.examination_id WHERE e.academic_year_id = $1 AND r.published_at IS NOT NULL),
		  (SELECT count(*) FROM exam_results r JOIN examinations e ON e.id = r.examination_id WHERE e.academic_year_id = $1),
		  (SELECT count(*) FROM exam_results r JOIN examinations e ON e.id = r.examination_id WHERE e.academic_year_id = $1 AND r.published_at IS NOT NULL AND r.passed),
		  (SELECT round(avg(r.gpa) * 100)::bigint FROM exam_results r JOIN examinations e ON e.id = r.examination_id WHERE e.academic_year_id = $1 AND r.published_at IS NOT NULL),
		  (SELECT count(*) FROM teacher_assignments WHERE academic_year_id = $1 AND status = 'active'),
		  (SELECT count(*) FROM class_routines WHERE academic_year_id = $1 AND status = 'published'),
		  (SELECT count(*) FROM fee_structures WHERE academic_year_id = $1 AND status = 'published'),
		  (SELECT count(*) FROM notices WHERE status = 'published'),
		  (SELECT count(*) FROM notices WHERE status = 'scheduled'),
		  (SELECT count(*) FROM notifications WHERE NOT is_read),
		  (SELECT count(*) FROM notifications),
		  (SELECT count(*) FROM students WHERE user_id IS NOT NULL),
		  (SELECT count(DISTINCT guardian_user_id) FROM guardian_student_links WHERE status = 'active')`, yearID, today).
		Scan(&c.Students, &c.ActiveStudents, &c.Teachers, &c.ActiveTeachers, &c.Guardians, &c.ActiveGuardians,
			&c.Classes, &c.Sections, &c.Subjects, &c.Users, &c.ActiveUsers, &c.Enrolled, &c.EnrollmentsThisYear,
			&c.ExamsPublished, &c.ExamsUpcoming, &c.ExamsTotal, &c.ResultsPublished, &c.ResultsProcessed, &c.ResultsPassedPublished, &avg,
			&c.ActiveAssignments, &c.PublishedRoutines, &c.ActiveFeeStructures, &c.PublishedNotices, &c.ScheduledNotices,
			&c.UnreadNotifications, &c.Notifications, &c.LinkedStudents, &c.LinkedGuardians)
	if err != nil {
		return nil, err
	}
	if avg != nil {
		m := models.Marks(*avg)
		c.AverageGPAPublished = &m
	}
	return c, nil
}

// Ping checks the database answers a query.
func (r *PostgresSystemRepository) Ping(ctx context.Context) error {
	var one int
	return r.db.QueryRow(ctx, `SELECT 1`).Scan(&one)
}

// AppliedMigrations lists applied migration versions, oldest first.
func (r *PostgresSystemRepository) AppliedMigrations(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// sqlBuilder numbers query arguments.
type sqlBuilder struct{ args []any }

func (q *sqlBuilder) arg(v any) string {
	q.args = append(q.args, v)
	return fmt.Sprintf("$%d", len(q.args))
}
