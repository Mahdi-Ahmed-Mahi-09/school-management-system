package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// PostgresNoticeRepository stores notices and notifications in PostgreSQL.
type PostgresNoticeRepository struct {
	db *pgxpool.Pool
}

// NewPostgresNoticeRepository creates the repository.
func NewPostgresNoticeRepository(db *pgxpool.Pool) *PostgresNoticeRepository {
	return &PostgresNoticeRepository{db: db}
}

var _ NoticeRepository = (*PostgresNoticeRepository)(nil)

type noticeQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func mapNoticeError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.ConstraintName == "notice_categories_code_key" || pgErr.ConstraintName == "notice_categories_name_key":
			return ErrNoticeCategoryTaken
		case pgErr.ConstraintName == "notice_targets_unique":
			return ErrNoticeDuplicateTarget
		case pgErr.Code == "23503":
			return ErrNoticeTargetInvalid
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---- recipient resolution ----

// args collects positional SQL arguments.
type args struct{ list []any }

func (a *args) add(v any) string {
	a.list = append(a.list, v)
	return fmt.Sprintf("$%d", len(a.list))
}

const enrolledStudents = `
	FROM student_enrollments e
	JOIN students st ON st.id = e.student_id AND st.status = 'active'
	JOIN sections sec ON sec.id = e.section_id
	WHERE e.status = 'enrolled'`

// recipientsSQL turns audience rules into one query returning the DISTINCT
// ids of the ACTIVE accounts they reach (column user_id). Students count
// only with an active linked student account (Feature 17), guardians only
// through an active guardian–student link (Feature 16), teachers only
// through an active assignment and their linked teacher account (Features
// 04, 09). An empty rule list resolves to nobody.
func recipientsSQL(targets []TargetSpec, a *args) string {
	parts := []string{}
	activeUser := func(col, role string) string {
		q := fmt.Sprintf(` JOIN users u ON u.id = %s AND u.status = 'active'`, col)
		if role != "" {
			q += fmt.Sprintf(` AND u.role = '%s'`, role)
		}
		return q
	}
	for _, t := range targets {
		switch t.Type {
		case models.TargetAllUsers:
			parts = append(parts, `SELECT id AS user_id FROM users WHERE status = 'active'`)
		case models.TargetRole:
			parts = append(parts, `SELECT id AS user_id FROM users WHERE status = 'active' AND role = `+a.add(string(*t.Role)))
		case models.TargetUser:
			parts = append(parts, `SELECT id AS user_id FROM users WHERE status = 'active' AND id = `+a.add(*t.UserID))
		case models.TargetAcademicYear, models.TargetClass, models.TargetSection:
			var scope, teacherScope string
			switch t.Type {
			case models.TargetAcademicYear:
				p := a.add(*t.YearID)
				scope, teacherScope = ` AND e.academic_year_id = `+p, ` AND ta.academic_year_id = `+p
			case models.TargetClass:
				y, c := a.add(*t.YearID), a.add(*t.ClassID)
				scope, teacherScope = ` AND e.academic_year_id = `+y+` AND sec.class_id = `+c, ` AND ta.academic_year_id = `+y+` AND ta.class_id = `+c
			case models.TargetSection:
				p := a.add(*t.SectionID)
				scope, teacherScope = ` AND e.section_id = `+p, ` AND ta.section_id = `+p
			}
			if t.Students {
				parts = append(parts, `SELECT st.user_id FROM (SELECT st.user_id `+enrolledStudents+scope+`) st`+activeUser("st.user_id", "student"))
			}
			if t.Guardians {
				parts = append(parts, `SELECT l.guardian_user_id AS user_id FROM student_enrollments e
					JOIN students st ON st.id = e.student_id AND st.status = 'active'
					JOIN sections sec ON sec.id = e.section_id
					JOIN guardian_student_links l ON l.student_id = st.id AND l.status = 'active'`+activeUser("l.guardian_user_id", "guardian")+`
					WHERE e.status = 'enrolled'`+scope)
			}
			if t.Teachers {
				parts = append(parts, `SELECT t.user_id FROM teacher_assignments ta
					JOIN teachers t ON t.id = ta.teacher_id AND t.status = 'active'`+activeUser("t.user_id", "teacher")+`
					WHERE ta.status = 'active'`+teacherScope)
			}
		}
		if len(t.StudentIDs) > 0 {
			p := a.add(t.StudentIDs)
			if t.Students {
				parts = append(parts, `SELECT st.user_id FROM students st`+activeUser("st.user_id", "student")+` WHERE st.status = 'active' AND st.id = ANY(`+p+`)`)
			}
			if t.Guardians {
				parts = append(parts, `SELECT l.guardian_user_id AS user_id FROM guardian_student_links l
					JOIN students st ON st.id = l.student_id AND st.status = 'active'`+activeUser("l.guardian_user_id", "guardian")+`
					WHERE l.status = 'active' AND st.id = ANY(`+p+`)`)
			}
		}
	}
	if len(parts) == 0 {
		return `SELECT NULL::uuid AS user_id WHERE false`
	}
	return `SELECT DISTINCT user_id FROM (` + strings.Join(parts, "\nUNION\n") + `) r WHERE user_id IS NOT NULL`
}

// Audience counts the accounts the rules reach now, by role.
func (r *PostgresNoticeRepository) Audience(ctx context.Context, targets []TargetSpec) (*AudienceCount, error) {
	a := &args{}
	rows, err := r.db.Query(ctx, `SELECT u.role, count(*) FROM (`+recipientsSQL(targets, a)+`) x JOIN users u ON u.id = x.user_id GROUP BY u.role`, a.list...)
	if err != nil {
		return nil, fmt.Errorf("notice audience: %w", err)
	}
	defer rows.Close()
	out := &AudienceCount{ByRole: map[models.Role]int{}}
	for rows.Next() {
		var (
			role string
			n    int
		)
		if err := rows.Scan(&role, &n); err != nil {
			return nil, err
		}
		out.ByRole[models.Role(role)] = n
		out.Total += n
	}
	return out, rows.Err()
}

// ---- categories ----

const categorySelect = `SELECT c.id, c.name, c.code, c.description, c.status, c.created_at, c.updated_at,
	(SELECT count(*) FROM notices n WHERE n.category_id = c.id) FROM notice_categories c`

func scanCategory(row pgx.Row) (*models.NoticeCategory, error) {
	var (
		c      models.NoticeCategory
		status string
	)
	if err := row.Scan(&c.ID, &c.Name, &c.Code, &c.Description, &status, &c.CreatedAt, &c.UpdatedAt, &c.Notices); err != nil {
		return nil, err
	}
	c.Status = models.Status(status)
	return &c, nil
}

// Categories lists categories by name.
func (r *PostgresNoticeRepository) Categories(ctx context.Context, f NoticeCategoryFilter) ([]models.NoticeCategory, error) {
	a := &args{}
	where := []string{"true"}
	if f.Status != nil {
		where = append(where, "c.status = "+a.add(string(*f.Status)))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		p := a.add("%" + escapeLike(strings.ToLower(q)) + "%")
		where = append(where, "(lower(c.name) LIKE "+p+" ESCAPE '\\' OR lower(c.code) LIKE "+p+" ESCAPE '\\')")
	}
	rows, err := r.db.Query(ctx, categorySelect+` WHERE `+strings.Join(where, " AND ")+` ORDER BY lower(c.name)`, a.list...)
	if err != nil {
		return nil, fmt.Errorf("list notice categories: %w", err)
	}
	defer rows.Close()
	out := []models.NoticeCategory{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// Category reads one category.
func (r *PostgresNoticeRepository) Category(ctx context.Context, id uuid.UUID) (*models.NoticeCategory, error) {
	c, err := scanCategory(r.db.QueryRow(ctx, categorySelect+` WHERE c.id = $1`, id))
	if err != nil {
		return nil, mapNoticeError(err)
	}
	return c, nil
}

// CreateCategory adds a category.
func (r *PostgresNoticeRepository) CreateCategory(ctx context.Context, c NoticeCategoryWrite, actorID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `INSERT INTO notice_categories (name, code, description, created_by, updated_by) VALUES ($1, $2, $3, $4, $4) RETURNING id`,
		c.Name, c.Code, c.Description, actorID).Scan(&id)
	return id, mapNoticeError(err)
}

// UpdateCategory changes a category.
func (r *PostgresNoticeRepository) UpdateCategory(ctx context.Context, id uuid.UUID, c NoticeCategoryWrite, actorID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `UPDATE notice_categories SET name = $2, code = $3, description = $4, updated_by = $5, updated_at = now() WHERE id = $1`,
		id, c.Name, c.Code, c.Description, actorID)
	if err != nil {
		return mapNoticeError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetCategoryStatus activates or deactivates a category.
func (r *PostgresNoticeRepository) SetCategoryStatus(ctx context.Context, id uuid.UUID, st models.Status, actorID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `UPDATE notice_categories SET status = $2, updated_by = $3, updated_at = now() WHERE id = $1`, id, string(st), actorID)
	if err != nil {
		return mapNoticeError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- notices ----

const noticeSelect = `
	SELECT n.id, n.title, n.body, c.id, c.name, c.code, n.priority, n.status, n.publish_at, n.expires_at,
	       n.published_at, n.published_by, pb.first_name || ' ' || pb.last_name, n.archived_at, n.cancelled_at, n.cancel_reason,
	       n.recipient_count, (SELECT count(*) FROM notifications x WHERE x.notice_id = n.id AND x.is_read),
	       n.version, n.created_by, cb.first_name || ' ' || cb.last_name, n.created_at, n.updated_at
	FROM notices n
	JOIN notice_categories c ON c.id = n.category_id
	LEFT JOIN users pb ON pb.id = n.published_by
	LEFT JOIN users cb ON cb.id = n.created_by`

func scanNotice(row pgx.Row) (*models.SchoolNotice, error) {
	var (
		n                models.SchoolNotice
		priority, status string
		pubBy, crBy      *uuid.UUID
		pubName, crName  *string
	)
	if err := row.Scan(&n.ID, &n.Title, &n.Body, &n.Category.ID, &n.Category.Name, &n.Category.Code, &priority, &status, &n.PublishAt, &n.ExpiresAt,
		&n.PublishedAt, &pubBy, &pubName, &n.ArchivedAt, &n.CancelledAt, &n.CancelReason, &n.RecipientCount, &n.ReadCount,
		&n.Version, &crBy, &crName, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return nil, err
	}
	n.Priority, n.Status = models.NoticePriority(priority), models.NoticeStatus(status)
	n.PublishedBy, n.CreatedBy = actorRef(pubBy, pubName), actorRef(crBy, crName)
	n.Targets = []models.NoticeTarget{}
	return &n, nil
}

// loadTargets attaches the audience rules of the notices.
func (r *PostgresNoticeRepository) loadTargets(ctx context.Context, q noticeQuerier, list []*models.SchoolNotice) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(list))
	byID := map[uuid.UUID]*models.SchoolNotice{}
	for _, n := range list {
		ids = append(ids, n.ID)
		byID[n.ID] = n
	}
	rows, err := q.Query(ctx, `
		SELECT t.notice_id, t.id, t.target_type, t.role, y.id, y.name, c.id, c.name, s.id, s.name,
		       u.id, u.first_name || ' ' || u.last_name, u.username, u.role, t.include_students, t.include_guardians, t.include_teachers
		FROM notice_targets t
		LEFT JOIN academic_years y ON y.id = t.academic_year_id
		LEFT JOIN classes c ON c.id = t.class_id
		LEFT JOIN sections s ON s.id = t.section_id
		LEFT JOIN users u ON u.id = t.user_id
		WHERE t.notice_id = ANY($1) ORDER BY t.created_at, t.id`, ids)
	if err != nil {
		return fmt.Errorf("load notice targets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			noticeID                          uuid.UUID
			t                                 models.NoticeTarget
			typ                               string
			role, uRole                       *string
			yID, cID, sID, uID                *uuid.UUID
			yName, cName, sName, uName, uUser *string
		)
		if err := rows.Scan(&noticeID, &t.ID, &typ, &role, &yID, &yName, &cID, &cName, &sID, &sName, &uID, &uName, &uUser, &uRole,
			&t.IncludeStudents, &t.IncludeGuardians, &t.IncludeTeachers); err != nil {
			return err
		}
		t.Type = models.NoticeTargetType(typ)
		if role != nil {
			rr := models.Role(*role)
			t.Role = &rr
		}
		if yID != nil {
			t.AcademicYear = &models.NamedRef{ID: *yID, Name: *yName}
		}
		if cID != nil {
			t.Class = &models.NamedRef{ID: *cID, Name: *cName}
		}
		if sID != nil {
			t.Section = &models.NamedRef{ID: *sID, Name: *sName}
		}
		if uID != nil {
			t.User = &models.NoticeUserRef{ID: *uID, FullName: *uName, Username: *uUser, Role: models.Role(*uRole)}
		}
		byID[noticeID].Targets = append(byID[noticeID].Targets, t)
	}
	return rows.Err()
}

// Notices lists notices, newest first.
func (r *PostgresNoticeRepository) Notices(ctx context.Context, f NoticeFilter) ([]models.SchoolNotice, int, error) {
	a := &args{}
	where := []string{"true"}
	if f.Status != nil {
		where = append(where, "n.status = "+a.add(string(*f.Status)))
	}
	if f.Priority != nil {
		where = append(where, "n.priority = "+a.add(string(*f.Priority)))
	}
	if f.CategoryID != nil {
		where = append(where, "n.category_id = "+a.add(*f.CategoryID))
	}
	if f.Role != nil {
		p := a.add(string(*f.Role))
		where = append(where, `EXISTS (SELECT 1 FROM notice_targets t LEFT JOIN users tu ON tu.id = t.user_id WHERE t.notice_id = n.id AND (
			t.target_type = 'all_users' OR t.role = `+p+` OR tu.role = `+p+`
			OR (t.target_type IN ('academic_year', 'class', 'section') AND ((`+p+` = 'student' AND t.include_students) OR (`+p+` = 'guardian' AND t.include_guardians) OR (`+p+` = 'teacher' AND t.include_teachers)))))`)
	}
	for col, v := range map[string]*uuid.UUID{"academic_year_id": f.YearID, "class_id": f.ClassID, "section_id": f.SectionID} {
		if v != nil {
			where = append(where, "EXISTS (SELECT 1 FROM notice_targets t WHERE t.notice_id = n.id AND t."+col+" = "+a.add(*v)+")")
		}
	}
	if f.PublishFrom != nil {
		where = append(where, "COALESCE(n.published_at, n.publish_at) >= "+a.add(*f.PublishFrom))
	}
	if f.PublishTo != nil {
		where = append(where, "COALESCE(n.published_at, n.publish_at) < "+a.add(*f.PublishTo))
	}
	if f.ExpiresFrom != nil {
		where = append(where, "n.expires_at >= "+a.add(*f.ExpiresFrom))
	}
	if f.ExpiresTo != nil {
		where = append(where, "n.expires_at < "+a.add(*f.ExpiresTo))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		p := a.add("%" + escapeLike(strings.ToLower(q)) + "%")
		where = append(where, "(lower(n.title) LIKE "+p+" ESCAPE '\\' OR lower(n.body) LIKE "+p+" ESCAPE '\\')")
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM notices n WHERE `+cond, a.list...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count notices: %w", err)
	}
	lim, off := a.add(f.PageSize), a.add((f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, noticeSelect+` WHERE `+cond+` ORDER BY COALESCE(n.published_at, n.publish_at, n.created_at) DESC, n.created_at DESC LIMIT `+lim+` OFFSET `+off, a.list...)
	if err != nil {
		return nil, 0, fmt.Errorf("list notices: %w", err)
	}
	ptrs := []*models.SchoolNotice{}
	for rows.Next() {
		n, err := scanNotice(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		ptrs = append(ptrs, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := r.loadTargets(ctx, r.db, ptrs); err != nil {
		return nil, 0, err
	}
	out := make([]models.SchoolNotice, 0, len(ptrs))
	for _, n := range ptrs {
		out = append(out, *n)
	}
	return out, total, nil
}

// Notice reads one notice with its audience rules.
func (r *PostgresNoticeRepository) Notice(ctx context.Context, id uuid.UUID) (*models.SchoolNotice, error) {
	n, err := scanNotice(r.db.QueryRow(ctx, noticeSelect+` WHERE n.id = $1`, id))
	if err != nil {
		return nil, mapNoticeError(err)
	}
	if err := r.loadTargets(ctx, r.db, []*models.SchoolNotice{n}); err != nil {
		return nil, err
	}
	return n, nil
}

func insertTargets(ctx context.Context, tx pgx.Tx, noticeID uuid.UUID, targets []TargetSpec) error {
	for _, t := range targets {
		var role *string
		if t.Role != nil {
			s := string(*t.Role)
			role = &s
		}
		if _, err := tx.Exec(ctx, `INSERT INTO notice_targets (notice_id, target_type, role, academic_year_id, class_id, section_id, user_id, include_students, include_guardians, include_teachers)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, noticeID, string(t.Type), role, t.YearID, t.ClassID, t.SectionID, t.UserID, t.Students, t.Guardians, t.Teachers); err != nil {
			return mapNoticeError(err)
		}
	}
	return nil
}

func checkCategoryActive(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM notice_categories WHERE id = $1 FOR SHARE`, id).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoticeTargetInvalid
		}
		return err
	}
	if status != string(models.StatusActive) {
		return ErrNoticeCategoryInactive
	}
	return nil
}

// CreateNotice saves a draft with its audience rules.
func (r *PostgresNoticeRepository) CreateNotice(ctx context.Context, w NoticeWrite, actorID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := checkCategoryActive(ctx, tx, w.CategoryID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO notices (title, body, category_id, priority, publish_at, expires_at, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7) RETURNING id`, w.Title, w.Body, w.CategoryID, string(w.Priority), w.PublishAt, w.ExpiresAt, actorID).Scan(&id); err != nil {
			return mapNoticeError(err)
		}
		return insertTargets(ctx, tx, id, w.Targets)
	})
	return id, err
}

func lockNotice(ctx context.Context, tx pgx.Tx, id uuid.UUID) (status models.NoticeStatus, version int, err error) {
	var s string
	err = tx.QueryRow(ctx, `SELECT status, version FROM notices WHERE id = $1 FOR UPDATE`, id).Scan(&s, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	return models.NoticeStatus(s), version, err
}

// UpdateNotice replaces a draft's content and audience.
func (r *PostgresNoticeRepository) UpdateNotice(ctx context.Context, id uuid.UUID, version int, w NoticeWrite, actorID uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		st, v, err := lockNotice(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != models.NoticeDraft {
			return ErrNoticeNotEditable
		}
		if v != version {
			return ErrNoticeConflict
		}
		if err := checkCategoryActive(ctx, tx, w.CategoryID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE notices SET title = $2, body = $3, category_id = $4, priority = $5, publish_at = $6, expires_at = $7,
			updated_by = $8, updated_at = now(), version = version + 1 WHERE id = $1`, id, w.Title, w.Body, w.CategoryID, string(w.Priority), w.PublishAt, w.ExpiresAt, actorID); err != nil {
			return mapNoticeError(err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM notice_targets WHERE notice_id = $1`, id); err != nil {
			return err
		}
		return insertTargets(ctx, tx, id, w.Targets)
	})
}

// DeleteNotice removes a draft.
func (r *PostgresNoticeRepository) DeleteNotice(ctx context.Context, id uuid.UUID) (*models.SchoolNotice, error) {
	n, err := r.Notice(ctx, id)
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		st, _, err := lockNotice(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != models.NoticeDraft {
			return ErrNoticeNotEditable
		}
		_, err = tx.Exec(ctx, `DELETE FROM notices WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return n, nil
}

// noticeTargetSpecs reads a notice's stored rules for resolution.
func noticeTargetSpecs(ctx context.Context, q noticeQuerier, id uuid.UUID) ([]TargetSpec, error) {
	rows, err := q.Query(ctx, `SELECT target_type, role, academic_year_id, class_id, section_id, user_id, include_students, include_guardians, include_teachers
		FROM notice_targets WHERE notice_id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TargetSpec{}
	for rows.Next() {
		var (
			t    TargetSpec
			typ  string
			role *string
		)
		if err := rows.Scan(&typ, &role, &t.YearID, &t.ClassID, &t.SectionID, &t.UserID, &t.Students, &t.Guardians, &t.Teachers); err != nil {
			return nil, err
		}
		t.Type = models.NoticeTargetType(typ)
		if role != nil {
			rr := models.Role(*role)
			t.Role = &rr
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Schedule moves a draft to scheduled.
func (r *PostgresNoticeRepository) Schedule(ctx context.Context, id uuid.UUID, version int, publishAt time.Time, actorID uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		st, v, err := lockNotice(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != models.NoticeDraft {
			return ErrNoticeWrongStatus
		}
		if version > 0 && v != version {
			return ErrNoticeConflict
		}
		_, err = tx.Exec(ctx, `UPDATE notices SET status = 'scheduled', publish_at = $2, scheduled_by = $3, updated_by = $3, updated_at = now(), version = version + 1 WHERE id = $1`,
			id, publishAt, actorID)
		return mapNoticeError(err)
	})
}

func preview(body string, max int) string {
	s := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

// Publish delivers a notice in one transaction.
func (r *PostgresNoticeRepository) Publish(ctx context.Context, id uuid.UUID, from models.NoticeStatus, now time.Time, actorID *uuid.UUID) (int, error) {
	var delivered int
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		st, _, err := lockNotice(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != from || (from != models.NoticeDraft && from != models.NoticeScheduled) {
			return ErrNoticeWrongStatus
		}
		var (
			title, body, priority string
			publishAt             *time.Time
		)
		if err := tx.QueryRow(ctx, `SELECT title, body, priority, publish_at FROM notices WHERE id = $1`, id).Scan(&title, &body, &priority, &publishAt); err != nil {
			return err
		}
		if from == models.NoticeScheduled && (publishAt == nil || publishAt.After(now)) {
			return ErrNoticeNotDue
		}
		targets, err := noticeTargetSpecs(ctx, tx, id)
		if err != nil {
			return err
		}
		a := &args{}
		rec := recipientsSQL(targets, a)
		pNotice, pTitle, pMsg, pPrio, pLink, pNow := a.add(id), a.add(title), a.add(preview(body, 240)), a.add(priority), a.add("/notices/"+id.String()), a.add(now)
		tag, err := tx.Exec(ctx, `INSERT INTO notifications (user_id, notice_id, type, title, message, priority, entity_type, entity_id, link, created_at, updated_at)
			SELECT r.user_id, `+pNotice+`, 'notice', `+pTitle+`, `+pMsg+`, `+pPrio+`, 'notice', `+pNotice+`, `+pLink+`, `+pNow+`, `+pNow+` FROM (`+rec+`) r
			ON CONFLICT (notice_id, user_id) WHERE notice_id IS NOT NULL DO NOTHING`, a.list...)
		if err != nil {
			return fmt.Errorf("deliver notice: %w", err)
		}
		delivered = int(tag.RowsAffected())
		_, err = tx.Exec(ctx, `UPDATE notices SET status = 'published', published_at = $2, publish_at = COALESCE(publish_at, $2), published_by = COALESCE($3, scheduled_by),
			recipient_count = (SELECT count(*) FROM notifications WHERE notice_id = $1), updated_at = now(), version = version + 1 WHERE id = $1`, id, now, actorID)
		return err
	})
	return delivered, err
}

func (r *PostgresNoticeRepository) transition(ctx context.Context, id uuid.UUID, from models.NoticeStatus, set string, setArgs ...any) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		st, _, err := lockNotice(ctx, tx, id)
		if err != nil {
			return err
		}
		if st != from {
			return ErrNoticeWrongStatus
		}
		_, err = tx.Exec(ctx, `UPDATE notices SET `+set+`, updated_at = now(), version = version + 1 WHERE id = $1`, append([]any{id}, setArgs...)...)
		return err
	})
}

// Cancel stops a scheduled notice before anything is delivered.
func (r *PostgresNoticeRepository) Cancel(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error {
	return r.transition(ctx, id, models.NoticeScheduled, `status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = $3, updated_by = $2`, actorID, reason)
}

// Archive takes a published notice off the notice boards (history stays).
func (r *PostgresNoticeRepository) Archive(ctx context.Context, id uuid.UUID, actorID uuid.UUID) error {
	return r.transition(ctx, id, models.NoticePublished, `status = 'archived', archived_at = now(), archived_by = $2, updated_by = $2`, actorID)
}

// DueNotices lists scheduled notices that are due.
func (r *PostgresNoticeRepository) DueNotices(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `SELECT id FROM notices WHERE status = 'scheduled' AND publish_at <= $1 ORDER BY publish_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// Stats counts notices and notifications.
func (r *PostgresNoticeRepository) Stats(ctx context.Context) (*models.NoticeStats, error) {
	var s models.NoticeStats
	err := r.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE status = 'draft'), count(*) FILTER (WHERE status = 'scheduled'),
		       count(*) FILTER (WHERE status = 'published'), count(*) FILTER (WHERE status = 'archived'), count(*) FILTER (WHERE status = 'cancelled'),
		       count(*) FILTER (WHERE status = 'published' AND priority = 'urgent' AND (expires_at IS NULL OR expires_at > now())),
		       (SELECT count(*) FROM notifications WHERE notice_id IS NOT NULL),
		       (SELECT count(*) FROM notifications WHERE notice_id IS NOT NULL AND NOT is_read),
		       (SELECT count(*) FROM notifications WHERE NOT is_read)
		FROM notices`).Scan(&s.Total, &s.Draft, &s.Scheduled, &s.Published, &s.Archived, &s.Cancelled, &s.Urgent, &s.Recipients, &s.UnreadNotices, &s.Unread)
	if err != nil {
		return nil, fmt.Errorf("notice stats: %w", err)
	}
	return &s, nil
}

// Recipients lists the accounts a notice reached, with read state.
func (r *PostgresNoticeRepository) Recipients(ctx context.Context, noticeID uuid.UUID, f RecipientFilter) ([]models.NoticeRecipient, int, error) {
	a := &args{}
	where := []string{"x.notice_id = " + a.add(noticeID)}
	if f.Read != nil {
		where = append(where, "x.is_read = "+a.add(*f.Read))
	}
	if f.Role != nil {
		where = append(where, "u.role = "+a.add(string(*f.Role)))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		p := a.add("%" + escapeLike(strings.ToLower(q)) + "%")
		where = append(where, "(lower(u.first_name || ' ' || u.last_name) LIKE "+p+" ESCAPE '\\' OR lower(u.username) LIKE "+p+" ESCAPE '\\')")
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM notifications x JOIN users u ON u.id = x.user_id WHERE `+cond, a.list...).Scan(&total); err != nil {
		return nil, 0, err
	}
	lim, off := a.add(f.PageSize), a.add((f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, `SELECT u.id, u.first_name || ' ' || u.last_name, u.username, u.role, x.is_read, x.read_at, x.created_at
		FROM notifications x JOIN users u ON u.id = x.user_id WHERE `+cond+` ORDER BY u.role, lower(u.first_name), lower(u.last_name) LIMIT `+lim+` OFFSET `+off, a.list...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.NoticeRecipient{}
	for rows.Next() {
		var (
			rc   models.NoticeRecipient
			role string
		)
		if err := rows.Scan(&rc.UserID, &rc.FullName, &rc.Username, &role, &rc.IsRead, &rc.ReadAt, &rc.DeliveredAt); err != nil {
			return nil, 0, err
		}
		rc.Role = models.Role(role)
		out = append(out, rc)
	}
	return out, total, rows.Err()
}

// Delivery counts a notice's deliveries.
func (r *PostgresNoticeRepository) Delivery(ctx context.Context, noticeID uuid.UUID) (*DeliverySummary, error) {
	s := &DeliverySummary{ByRole: map[models.Role]int{}}
	if err := r.db.QueryRow(ctx, `SELECT recipient_count FROM notices WHERE id = $1`, noticeID).Scan(&s.Eligible); err != nil {
		return nil, mapNoticeError(err)
	}
	rows, err := r.db.Query(ctx, `SELECT u.role, count(*), count(*) FILTER (WHERE x.is_read) FROM notifications x JOIN users u ON u.id = x.user_id
		WHERE x.notice_id = $1 GROUP BY u.role`, noticeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			role    string
			n, read int
		)
		if err := rows.Scan(&role, &n, &read); err != nil {
			return nil, err
		}
		s.ByRole[models.Role(role)] = n
		s.Created += n
		s.Read += read
	}
	s.Unread = s.Created - s.Read
	return s, rows.Err()
}

// History lists a notice's activity.
func (r *PostgresNoticeRepository) History(ctx context.Context, noticeID uuid.UUID) ([]models.ActivityItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT l.id, l.action, l.entity_type, l.entity_id, l.summary, l.metadata, l.created_at, a.first_name || ' ' || a.last_name, a.role
		FROM activity_logs l LEFT JOIN users a ON a.id = l.actor_id
		WHERE l.entity_type = 'notice' AND l.entity_id = $1 ORDER BY l.created_at DESC, l.id DESC LIMIT 100`, noticeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ActivityItem{}
	for rows.Next() {
		var (
			item       models.ActivityItem
			name, role *string
		)
		if err := rows.Scan(&item.ID, &item.Action, &item.EntityType, &item.EntityID, &item.Summary, &item.Metadata, &item.CreatedAt, &name, &role); err != nil {
			return nil, err
		}
		if name != nil && role != nil {
			item.Actor = &models.ActivityActor{Name: *name, Role: models.Role(*role)}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RecentPublished lists the latest published, unexpired notices.
func (r *PostgresNoticeRepository) RecentPublished(ctx context.Context, now time.Time, limit int) ([]models.SchoolNotice, error) {
	rows, err := r.db.Query(ctx, noticeSelect+` WHERE n.status = 'published' AND (n.expires_at IS NULL OR n.expires_at > $1) ORDER BY n.published_at DESC LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	ptrs := []*models.SchoolNotice{}
	for rows.Next() {
		n, err := scanNotice(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ptrs = append(ptrs, n)
	}
	rows.Close()
	if err := r.loadTargets(ctx, r.db, ptrs); err != nil {
		return nil, err
	}
	out := []models.SchoolNotice{}
	for _, n := range ptrs {
		out = append(out, *n)
	}
	return out, rows.Err()
}

// ---- a user's notices ----

const userNoticeSelect = `
	SELECT n.id, n.title, n.body, c.id, c.name, c.code, n.priority, n.status, n.published_at, n.expires_at,
	       (n.expires_at IS NOT NULL AND n.expires_at <= $2), x.is_read, x.id
	FROM notifications x
	JOIN notices n ON n.id = x.notice_id
	JOIN notice_categories c ON c.id = n.category_id
	WHERE x.user_id = $1 AND n.status IN ('published', 'archived')`

func scanUserNotice(row pgx.Row) (*UserNotice, error) {
	var (
		n                UserNotice
		priority, status string
	)
	if err := row.Scan(&n.ID, &n.Title, &n.Body, &n.Category.ID, &n.Category.Name, &n.Category.Code, &priority, &status, &n.PublishedAt, &n.ExpiresAt,
		&n.Expired, &n.IsRead, &n.NotificationID); err != nil {
		return nil, err
	}
	n.Priority, n.Status = models.NoticePriority(priority), models.NoticeStatus(status)
	return &n, nil
}

// UserNotices lists the notices delivered to the user. Only published (or,
// in history, archived) notices; never drafts, scheduled or cancelled ones.
func (r *PostgresNoticeRepository) UserNotices(ctx context.Context, userID uuid.UUID, now time.Time, f UserNoticeFilter) ([]UserNotice, int, error) {
	a := &args{list: []any{userID, now}}
	cond := ""
	if !f.History {
		cond += ` AND n.status = 'published' AND (n.expires_at IS NULL OR n.expires_at > $2)`
	}
	if f.CategoryID != nil {
		cond += " AND n.category_id = " + a.add(*f.CategoryID)
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		p := a.add("%" + escapeLike(strings.ToLower(q)) + "%")
		cond += " AND (lower(n.title) LIKE " + p + " ESCAPE '\\' OR lower(n.body) LIKE " + p + " ESCAPE '\\')"
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM notifications x JOIN notices n ON n.id = x.notice_id
		WHERE x.user_id = $1 AND n.status IN ('published', 'archived') AND $2::timestamptz IS NOT NULL`+cond, a.list...).Scan(&total); err != nil {
		return nil, 0, err
	}
	lim, off := a.add(f.PageSize), a.add((f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, userNoticeSelect+cond+` ORDER BY (n.priority = 'urgent' AND n.status = 'published' AND NOT (n.expires_at IS NOT NULL AND n.expires_at <= $2)) DESC, n.published_at DESC
		LIMIT `+lim+` OFFSET `+off, a.list...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []UserNotice{}
	for rows.Next() {
		n, err := scanUserNotice(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *n)
	}
	return out, total, rows.Err()
}

// UserNotice is one notice delivered to the user (ErrNotFound otherwise).
func (r *PostgresNoticeRepository) UserNotice(ctx context.Context, userID, noticeID uuid.UUID, now time.Time) (*UserNotice, error) {
	n, err := scanUserNotice(r.db.QueryRow(ctx, userNoticeSelect+` AND n.id = $3`, userID, now, noticeID))
	if err != nil {
		return nil, mapNoticeError(err)
	}
	return n, nil
}

// ---- inbox ----

const notificationSelect = `SELECT id, user_id, notice_id, type, title, message, priority, entity_type, entity_id, link, is_read, read_at, created_at FROM notifications`

func scanNotification(row pgx.Row) (*models.Notification, error) {
	var (
		n             models.Notification
		typ, priority string
	)
	if err := row.Scan(&n.ID, &n.UserID, &n.NoticeID, &typ, &n.Title, &n.Message, &priority, &n.EntityType, &n.EntityID, &n.Link, &n.IsRead, &n.ReadAt, &n.CreatedAt); err != nil {
		return nil, err
	}
	n.Type, n.Priority = models.NotificationType(typ), models.NoticePriority(priority)
	return &n, nil
}

// inboxVisible hides notifications of notices that were never (or are no
// longer validly) published: drafts, scheduled and cancelled ones can't
// have notifications, but this keeps the rule explicit.
const inboxVisible = ` AND (notice_id IS NULL OR EXISTS (SELECT 1 FROM notices n WHERE n.id = notice_id AND n.status IN ('published', 'archived')))`

// Notifications lists the user's own notifications, newest first.
func (r *PostgresNoticeRepository) Notifications(ctx context.Context, userID uuid.UUID, f NotificationFilter) ([]models.Notification, int, error) {
	a := &args{list: []any{userID}}
	cond := ` WHERE user_id = $1` + inboxVisible
	if f.Read != nil {
		cond += " AND is_read = " + a.add(*f.Read)
	}
	if f.Type != nil {
		cond += " AND type = " + a.add(string(*f.Type))
	}
	if f.From != nil {
		cond += " AND created_at >= " + a.add(*f.From)
	}
	if f.To != nil {
		cond += " AND created_at < " + a.add(*f.To)
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM notifications`+cond, a.list...).Scan(&total); err != nil {
		return nil, 0, err
	}
	lim, off := a.add(f.PageSize), a.add((f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, notificationSelect+cond+` ORDER BY created_at DESC, id DESC LIMIT `+lim+` OFFSET `+off, a.list...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.Notification{}
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *n)
	}
	return out, total, rows.Err()
}

// Notification reads one of the user's own notifications.
func (r *PostgresNoticeRepository) Notification(ctx context.Context, userID, id uuid.UUID) (*models.Notification, error) {
	n, err := scanNotification(r.db.QueryRow(ctx, notificationSelect+` WHERE id = $2 AND user_id = $1`+inboxVisible, userID, id))
	if err != nil {
		return nil, mapNoticeError(err)
	}
	return n, nil
}

// UnreadCount counts the user's unread notifications.
func (r *PostgresNoticeRepository) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND NOT is_read`+inboxVisible, userID).Scan(&n)
	return n, err
}

// SetRead marks one of the user's notifications read or unread.
func (r *PostgresNoticeRepository) SetRead(ctx context.Context, userID, id uuid.UUID, read bool) (*models.Notification, error) {
	n, err := scanNotification(r.db.QueryRow(ctx, `UPDATE notifications SET is_read = $3, read_at = CASE WHEN $3 THEN COALESCE(read_at, now()) END, updated_at = now()
		WHERE id = $2 AND user_id = $1`+inboxVisible+` RETURNING id, user_id, notice_id, type, title, message, priority, entity_type, entity_id, link, is_read, read_at, created_at`,
		userID, id, read))
	if err != nil {
		return nil, mapNoticeError(err)
	}
	return n, nil
}

// MarkAllRead marks every unread notification of the user read.
func (r *PostgresNoticeRepository) MarkAllRead(ctx context.Context, userID uuid.UUID) (int, error) {
	tag, err := r.db.Exec(ctx, `UPDATE notifications SET is_read = true, read_at = now(), updated_at = now() WHERE user_id = $1 AND NOT is_read`, userID)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// MarkNoticeRead marks the user's notification of a notice read.
func (r *PostgresNoticeRepository) MarkNoticeRead(ctx context.Context, userID, noticeID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE notifications SET is_read = true, read_at = now(), updated_at = now() WHERE user_id = $1 AND notice_id = $2 AND NOT is_read`, userID, noticeID)
	return err
}

// NotifyEvent creates one event notification per resolved account.
func (r *PostgresNoticeRepository) NotifyEvent(ctx context.Context, targets []TargetSpec, n EventNotification) (int, error) {
	a := &args{}
	rec := recipientsSQL(targets, a)
	var link *string
	if n.Link != "" {
		link = &n.Link
	}
	tag, err := r.db.Exec(ctx, `INSERT INTO notifications (user_id, type, title, message, priority, entity_type, entity_id, link, event_key)
		SELECT r.user_id, `+a.add(string(n.Type))+`, `+a.add(n.Title)+`, `+a.add(preview(n.Message, 480))+`, `+a.add(string(n.Priority))+`, `+a.add(n.EntityType)+`, `+
		a.add(n.EntityID)+`, `+a.add(link)+`, `+a.add(n.EventKey)+` FROM (`+rec+`) r
		ON CONFLICT (user_id, event_key) WHERE event_key IS NOT NULL DO NOTHING`, a.list...)
	if err != nil {
		return 0, fmt.Errorf("notify event: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// CheckTarget verifies a rule against the database.
func (r *PostgresNoticeRepository) CheckTarget(ctx context.Context, t *TargetSpec) error {
	var ok bool
	var err error
	switch t.Type {
	case models.TargetAllUsers, models.TargetRole:
		return nil
	case models.TargetUser:
		err = r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND status = 'active')`, *t.UserID).Scan(&ok)
	case models.TargetAcademicYear:
		err = r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM academic_years WHERE id = $1)`, *t.YearID).Scan(&ok)
	case models.TargetClass:
		// The class must have a section in that academic year.
		err = r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sections WHERE class_id = $1 AND academic_year_id = $2)`, *t.ClassID, *t.YearID).Scan(&ok)
	case models.TargetSection:
		var classID, yearID uuid.UUID
		err = r.db.QueryRow(ctx, `SELECT class_id, academic_year_id FROM sections WHERE id = $1`, *t.SectionID).Scan(&classID, &yearID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoticeTargetInvalid
		}
		if err != nil {
			return err
		}
		if (t.ClassID != nil && *t.ClassID != classID) || (t.YearID != nil && *t.YearID != yearID) {
			return ErrNoticeTargetInvalid
		}
		t.ClassID, t.YearID = &classID, &yearID
		return nil
	default:
		return ErrNoticeTargetInvalid
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoticeTargetInvalid
	}
	return nil
}
