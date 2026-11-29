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

const routineSelect = `
	SELECT r.id, r.name, r.status, r.working_days::int[], r.version,
	       y.id, y.name, y.status, y.is_current, y.start_date, y.end_date,
	       c.id, c.name, c.code, c.display_order, c.status,
	       s.id, s.name, s.code, s.room_number, s.status,
	       (SELECT count(*) FROM class_routine_entries e WHERE e.routine_id = r.id AND e.entry_type = 'class'),
	       (SELECT count(*) FROM class_routine_entries e WHERE e.routine_id = r.id AND e.entry_type = 'break'),
	       (SELECT count(DISTINCT e.teacher_id) FROM class_routine_entries e WHERE e.routine_id = r.id),
	       r.published_at, r.published_by, pu.first_name || ' ' || pu.last_name,
	       r.archived_at, r.archived_by, au.first_name || ' ' || au.last_name, r.archive_reason,
	       r.created_by, cu.first_name || ' ' || cu.last_name,
	       r.updated_by, uu.first_name || ' ' || uu.last_name,
	       r.created_at, r.updated_at
	FROM class_routines r
	JOIN academic_years y ON y.id = r.academic_year_id
	JOIN classes c ON c.id = r.class_id
	JOIN sections s ON s.id = r.section_id
	LEFT JOIN users pu ON pu.id = r.published_by
	LEFT JOIN users au ON au.id = r.archived_by
	LEFT JOIN users cu ON cu.id = r.created_by
	LEFT JOIN users uu ON uu.id = r.updated_by`

const routineOrder = ` ORDER BY y.start_date DESC, c.display_order, lower(c.name), lower(s.name), r.status = 'archived', r.created_at DESC, r.id`

const entryColumns = `e.id, e.routine_id, e.day_of_week::int, to_char(e.start_time, 'HH24:MI'), to_char(e.end_time, 'HH24:MI'),
	       e.period_number::int, e.label, e.entry_type,
	       sb.id, sb.name, sb.code, sb.subject_type, sb.full_marks, sb.pass_marks, sb.status,
	       t.id, t.employee_id, t.full_name, t.designation, t.status, t.photo_updated_at,
	       e.room_number, e.version, e.updated_by, eu.first_name || ' ' || eu.last_name, e.updated_at`

const entryJoins = `
	LEFT JOIN subjects sb ON sb.id = e.subject_id
	LEFT JOIN teachers t ON t.id = e.teacher_id
	LEFT JOIN users eu ON eu.id = e.updated_by`

const entrySelect = `SELECT ` + entryColumns + ` FROM class_routine_entries e` + entryJoins

const entryOrder = ` ORDER BY e.day_of_week, e.start_time, e.end_time, e.id`

// PostgresRoutineRepository implements RoutineRepository using pgx.
type PostgresRoutineRepository struct {
	db *pgxpool.Pool
}

// NewPostgresRoutineRepository creates a routine repository.
func NewPostgresRoutineRepository(db *pgxpool.Pool) *PostgresRoutineRepository {
	return &PostgresRoutineRepository{db: db}
}

func yearRef(id uuid.UUID, name, status string, current bool, start, end time.Time) models.YearRef {
	return models.YearRef{ID: id, Name: name, Status: models.AcademicYearStatus(status), IsCurrent: current,
		StartDate: start.Format(models.DateLayout), EndDate: end.Format(models.DateLayout)}
}

func scanRoutine(row pgx.Row) (*models.ClassRoutine, error) {
	var (
		r                               models.ClassRoutine
		status, yName, yStatus          string
		cStatus, sStatus                string
		yID                             uuid.UUID
		yCurrent                        bool
		days                            []int32
		yStart, yEnd                    time.Time
		pubBy, arBy, crBy, upBy         *uuid.UUID
		pubName, arName, crName, upName *string
	)
	err := row.Scan(&r.ID, &r.Name, &status, &days, &r.Version,
		&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd,
		&r.Class.ID, &r.Class.Name, &r.Class.Code, &r.Class.DisplayOrder, &cStatus,
		&r.Section.ID, &r.Section.Name, &r.Section.Code, &r.Section.RoomNumber, &sStatus,
		&r.Periods, &r.Breaks, &r.Teachers,
		&r.PublishedAt, &pubBy, &pubName, &r.ArchivedAt, &arBy, &arName, &r.ArchiveReason,
		&crBy, &crName, &upBy, &upName, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	r.Status = models.RoutineStatus(status)
	r.AcademicYear = yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
	r.Class.Status, r.Section.Status = models.Status(cStatus), models.Status(sStatus)
	r.WorkingDays = make([]int, len(days))
	for i, d := range days {
		r.WorkingDays[i] = int(d)
	}
	r.PublishedBy, r.ArchivedBy = actorRef(pubBy, pubName), actorRef(arBy, arName)
	r.CreatedBy, r.UpdatedBy = actorRef(crBy, crName), actorRef(upBy, upName)
	return &r, nil
}

// entryScan holds the scan targets of entryColumns.
type entryScan struct {
	e                                models.RoutineEntry
	typ                              string
	sbID                             *uuid.UUID
	sbName, sbCode, sbType, sbStatus *string
	sbFull, sbPass                   *int
	tID                              *uuid.UUID
	tEmp, tName, tDes, tStatus       *string
	tPhoto                           *time.Time
	upBy                             *uuid.UUID
	upName                           *string
}

func (s *entryScan) targets() []any {
	e := &s.e
	return []any{&e.ID, &e.RoutineID, &e.Day, &e.StartTime, &e.EndTime, &e.PeriodNumber, &e.Label, &s.typ,
		&s.sbID, &s.sbName, &s.sbCode, &s.sbType, &s.sbFull, &s.sbPass, &s.sbStatus,
		&s.tID, &s.tEmp, &s.tName, &s.tDes, &s.tStatus, &s.tPhoto,
		&e.RoomNumber, &e.Version, &s.upBy, &s.upName, &e.UpdatedAt}
}

func (s *entryScan) entry() models.RoutineEntry {
	e := s.e
	e.Type = models.EntryType(s.typ)
	if s.sbID != nil {
		e.Subject = &models.SubjectRef{ID: *s.sbID, Name: *s.sbName, Code: *s.sbCode, Type: models.SubjectType(*s.sbType),
			FullMarks: s.sbFull, PassMarks: s.sbPass, Status: models.Status(*s.sbStatus)}
	}
	if s.tID != nil {
		t := teacherRef(*s.tID, *s.tEmp, *s.tName, *s.tDes, *s.tStatus, s.tPhoto)
		e.Teacher = &t
	}
	e.UpdatedBy = actorRef(s.upBy, s.upName)
	return e
}

func readEntries(ctx context.Context, q attendanceQuerier, routineID uuid.UUID) ([]models.RoutineEntry, error) {
	rows, err := q.Query(ctx, entrySelect+` WHERE e.routine_id = $1`+entryOrder, routineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.RoutineEntry{}
	for rows.Next() {
		var s entryScan
		if err := rows.Scan(s.targets()...); err != nil {
			return nil, err
		}
		out = append(out, s.entry())
	}
	return out, rows.Err()
}

func readRoutineSubjects(ctx context.Context, q attendanceQuerier, classID, yearID, sectionID uuid.UUID) ([]RoutineSubject, error) {
	rows, err := q.Query(ctx, `
		SELECT sb.id, sb.name, sb.code, sb.subject_type, sb.full_marks, sb.pass_marks, sb.status, cs.is_compulsory,
		       t.id, t.employee_id, t.full_name, t.designation, t.status, t.photo_updated_at
		FROM class_subjects cs
		JOIN subjects sb ON sb.id = cs.subject_id
		LEFT JOIN teacher_assignments a ON a.section_id = $3 AND a.subject_id = cs.subject_id
		     AND a.assignment_type = 'subject_teacher' AND a.status = 'active'
		LEFT JOIN teachers t ON t.id = a.teacher_id
		WHERE cs.class_id = $1 AND cs.academic_year_id = $2
		ORDER BY NOT cs.is_compulsory, lower(sb.name)`, classID, yearID, sectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoutineSubject{}
	for rows.Next() {
		var (
			rs                         RoutineSubject
			sbType, sbStatus           string
			tID                        *uuid.UUID
			tEmp, tName, tDes, tStatus *string
			tPhoto                     *time.Time
		)
		if err := rows.Scan(&rs.Subject.ID, &rs.Subject.Name, &rs.Subject.Code, &sbType, &rs.Subject.FullMarks, &rs.Subject.PassMarks, &sbStatus, &rs.IsCompulsory,
			&tID, &tEmp, &tName, &tDes, &tStatus, &tPhoto); err != nil {
			return nil, err
		}
		rs.Subject.Type, rs.Subject.Status = models.SubjectType(sbType), models.Status(sbStatus)
		if tID != nil {
			t := teacherRef(*tID, *tEmp, *tName, *tDes, *tStatus, tPhoto)
			rs.Teacher = &t
		}
		out = append(out, rs)
	}
	return out, rows.Err()
}

// readBusy lists the class periods of the year's current routines, except one routine.
func readBusy(ctx context.Context, q attendanceQuerier, yearID uuid.UUID, exclude *uuid.UUID) ([]BusyEntry, error) {
	rows, err := q.Query(ctx, `
		SELECT e.id, e.routine_id, r.status, c.name, s.name, e.day_of_week::int,
		       to_char(e.start_time, 'HH24:MI'), to_char(e.end_time, 'HH24:MI'), sb.name, e.teacher_id, t.full_name, e.room_number
		FROM class_routine_entries e
		JOIN class_routines r ON r.id = e.routine_id
		JOIN classes c ON c.id = e.class_id
		JOIN sections s ON s.id = e.section_id
		JOIN subjects sb ON sb.id = e.subject_id
		JOIN teachers t ON t.id = e.teacher_id
		WHERE e.academic_year_id = $1 AND e.is_active AND e.entry_type = 'class' AND ($2::uuid IS NULL OR e.routine_id <> $2)
		ORDER BY e.day_of_week, e.start_time`, yearID, exclude)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BusyEntry{}
	for rows.Next() {
		var (
			b      BusyEntry
			status string
		)
		if err := rows.Scan(&b.EntryID, &b.RoutineID, &status, &b.ClassName, &b.SectionName, &b.Day,
			&b.Start, &b.End, &b.SubjectName, &b.TeacherID, &b.TeacherName, &b.Room); err != nil {
			return nil, err
		}
		b.RoutineStatus = models.RoutineStatus(status)
		out = append(out, b)
	}
	return out, rows.Err()
}

func mapRoutineError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "class_routines_one_current_key":
			return ErrRoutineExists
		case pgErr.Code == "23505" && pgErr.ConstraintName == "class_routine_entries_period_key":
			return ErrRoutinePeriodTaken
		case pgErr.Code == "23503" && pgErr.ConstraintName == "class_routine_entries_teacher_assigned":
			return ErrRoutineTeacherNotAssigned
		case pgErr.Code == "23505", pgErr.Code == "23503":
			return ErrRoutineConflict
		case pgErr.Code == "23P01" && pgErr.ConstraintName == "class_routine_entries_teacher_overlap":
			return ErrRoutineTeacherOverlap
		case pgErr.Code == "23P01" && pgErr.ConstraintName == "class_routine_entries_room_overlap":
			return ErrRoutineRoomOverlap
		case pgErr.Code == "23P01":
			return ErrRoutineSectionOverlap
		case pgErr.Code == "23514" && (pgErr.ConstraintName == "class_routine_entries_working_day" || pgErr.ConstraintName == "class_routines_days_have_periods"):
			return ErrRoutineNotWorkingDay
		case pgErr.Code == "23514" && (pgErr.ConstraintName == "class_routine_entries_routine_current" || pgErr.ConstraintName == "class_routines_archive_final"):
			return ErrRoutineArchived
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// lockRoutineYear serialises routine writes of one academic year, so teacher
// and room clash checks across sections see a stable picture.
func lockRoutineYear(ctx context.Context, tx pgx.Tx, yearID uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('classora:routines:' || $1, 0))`, yearID.String())
	return err
}

// lockRoutine takes the year lock and row-locks the routine.
func lockRoutine(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*models.ClassRoutine, error) {
	var yearID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT academic_year_id FROM class_routines WHERE id = $1`, id).Scan(&yearID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := lockRoutineYear(ctx, tx, yearID); err != nil {
		return nil, err
	}
	return scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1 FOR UPDATE OF r`, id))
}

func loadRoutineContext(ctx context.Context, q attendanceQuerier, r *models.ClassRoutine) (*RoutineContext, error) {
	rc := &RoutineContext{Routine: *r}
	var err error
	if rc.Entries, err = readEntries(ctx, q, r.ID); err != nil {
		return nil, err
	}
	if rc.Subjects, err = readRoutineSubjects(ctx, q, r.Class.ID, r.AcademicYear.ID, r.Section.ID); err != nil {
		return nil, err
	}
	if rc.Others, err = readBusy(ctx, q, r.AcademicYear.ID, &r.ID); err != nil {
		return nil, err
	}
	return rc, nil
}

func loadTarget(ctx context.Context, q attendanceQuerier, sectionID uuid.UUID) (*RoutineTarget, error) {
	t := &RoutineTarget{}
	var (
		yName, yStatus, cStatus, sStatus string
		yID                              uuid.UUID
		yCurrent                         bool
		yStart, yEnd                     time.Time
	)
	err := q.QueryRow(ctx, `
		SELECT s.id, s.name, s.code, s.room_number, s.status, c.id, c.name, c.code, c.display_order, c.status,
		       y.id, y.name, y.status, y.is_current, y.start_date, y.end_date
		FROM sections s
		JOIN classes c ON c.id = s.class_id
		JOIN academic_years y ON y.id = s.academic_year_id
		WHERE s.id = $1`, sectionID).Scan(&t.Section.ID, &t.Section.Name, &t.Section.Code, &t.Section.RoomNumber, &sStatus,
		&t.Class.ID, &t.Class.Name, &t.Class.Code, &t.Class.DisplayOrder, &cStatus,
		&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, nil
	}
	if err != nil {
		return nil, err
	}
	t.Found = true
	t.Section.Status, t.Class.Status = models.Status(sStatus), models.Status(cStatus)
	t.Year = yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
	cur, err := scanRoutine(q.QueryRow(ctx, routineSelect+` WHERE r.section_id = $1 AND r.status <> 'archived'`, sectionID))
	switch {
	case err == nil:
		t.Current = cur
	case !errors.Is(err, ErrNotFound):
		return nil, err
	}
	if t.Subjects, err = readRoutineSubjects(ctx, q, t.Class.ID, yID, sectionID); err != nil {
		return nil, err
	}
	if t.Others, err = readBusy(ctx, q, yID, nil); err != nil {
		return nil, err
	}
	return t, nil
}

func days16(days []int) []int16 {
	out := make([]int16, len(days))
	for i, d := range days {
		out[i] = int16(d)
	}
	return out
}

func insertEntries(ctx context.Context, tx pgx.Tx, r *models.ClassRoutine, entries []EntryFields, actorID uuid.UUID) error {
	for _, c := range entries {
		if _, err := tx.Exec(ctx, `
			INSERT INTO class_routine_entries (routine_id, academic_year_id, class_id, section_id, day_of_week, start_time, end_time,
			                                   period_number, label, entry_type, subject_id, teacher_id, room_number, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6::time, $7::time, $8, $9, $10, $11, $12, $13, $14, $14)`,
			r.ID, r.AcademicYear.ID, r.Class.ID, r.Section.ID, c.Day, c.Start, c.End,
			c.PeriodNumber, c.Label, string(c.Type), c.SubjectID, c.TeacherID, c.Room, actorID); err != nil {
			return err
		}
	}
	return nil
}

// ---- reads ----

// List returns a filtered page of routines.
func (r *PostgresRoutineRepository) List(ctx context.Context, f RoutineFilter) ([]models.ClassRoutine, int, error) {
	where, args := []string{"TRUE"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.AcademicYearID != nil {
		add("r.academic_year_id = $%d", *f.AcademicYearID)
	}
	if f.ClassID != nil {
		add("r.class_id = $%d", *f.ClassID)
	}
	if f.SectionID != nil {
		add("r.section_id = $%d", *f.SectionID)
	}
	if f.Status != nil {
		add("r.status = $%d", string(*f.Status))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		add(`(r.name ILIKE $%[1]d OR c.name ILIKE $%[1]d OR s.name ILIKE $%[1]d OR (c.name || ' ' || s.name) ILIKE $%[1]d)`, "%"+escapeLike(s)+"%")
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM class_routines r JOIN classes c ON c.id = r.class_id JOIN sections s ON s.id = r.section_id`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, routineSelect+cond+routineOrder+fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.ClassRoutine{}
	for rows.Next() {
		x, err := scanRoutine(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *x)
	}
	return out, total, rows.Err()
}

// Stats counts one academic year's routines (the current year when yearID is Nil).
func (r *PostgresRoutineRepository) Stats(ctx context.Context, yearID uuid.UUID, weekday int) (*models.RoutineStats, error) {
	st := &models.RoutineStats{Today: weekday}
	y, err := r.Year(ctx, yearID)
	if err != nil {
		return nil, err
	}
	if y == nil {
		if yearID != uuid.Nil {
			return nil, ErrYearNotFound
		}
		return st, nil
	}
	st.AcademicYear = y
	yID := y.ID
	if err := r.db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status <> 'archived'), count(*) FILTER (WHERE status = 'published'),
		       count(*) FILTER (WHERE status = 'draft'), count(*) FILTER (WHERE status = 'archived')
		FROM class_routines WHERE academic_year_id = $1`, yID).Scan(&st.Active, &st.Published, &st.Draft, &st.Archived); err != nil {
		return nil, err
	}
	if err := r.db.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE e.entry_type = 'class'), count(DISTINCT e.teacher_id),
		       count(*) FILTER (WHERE e.entry_type = 'class' AND r.status = 'published' AND e.day_of_week = $2)
		FROM class_routine_entries e JOIN class_routines r ON r.id = e.routine_id
		WHERE e.academic_year_id = $1 AND r.status <> 'archived'`, yID, weekday).Scan(&st.Periods, &st.Teachers, &st.PeriodsToday); err != nil {
		return nil, err
	}
	err = r.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM class_routines r WHERE r.section_id = s.id AND r.status <> 'archived'))
		FROM sections s WHERE s.academic_year_id = $1 AND s.status = 'active'`, yID).Scan(&st.Sections, &st.SectionsNoRoutine)
	if err != nil {
		return nil, err
	}
	return st, nil
}

// Year reads an academic year; Nil means the current one. It returns nil when none matches.
func (r *PostgresRoutineRepository) Year(ctx context.Context, id uuid.UUID) (*models.YearRef, error) {
	var (
		yName, yStatus string
		yID            uuid.UUID
		yCurrent       bool
		yStart, yEnd   time.Time
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, name, status, is_current, start_date, end_date FROM academic_years
		WHERE ($1::uuid IS NULL AND is_current) OR id = $1`, nullableID(id)).Scan(&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	y := yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
	return &y, nil
}

func nullableID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// GetByID reads one routine.
func (r *PostgresRoutineRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.ClassRoutine, error) {
	return scanRoutine(r.db.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
}

// Context reads a routine with its entries, subjects and the year's other periods.
func (r *PostgresRoutineRepository) Context(ctx context.Context, id uuid.UUID) (*RoutineContext, error) {
	var rc *RoutineContext
	// One repeatable-read snapshot so the pieces agree with each other.
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		cur, err := scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
		if err != nil {
			return err
		}
		rc, err = loadRoutineContext(ctx, tx, cur)
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return rc, nil
}

// EntryByID reads one entry.
func (r *PostgresRoutineRepository) EntryByID(ctx context.Context, id uuid.UUID) (*models.RoutineEntry, error) {
	var s entryScan
	if err := r.db.QueryRow(ctx, entrySelect+` WHERE e.id = $1`, id).Scan(s.targets()...); err != nil {
		return nil, mapRoutineError(err)
	}
	e := s.entry()
	return &e, nil
}

// SectionRoutine returns the section's current routine.
func (r *PostgresRoutineRepository) SectionRoutine(ctx context.Context, sectionID uuid.UUID) (*models.ClassRoutine, error) {
	return scanRoutine(r.db.QueryRow(ctx, routineSelect+` WHERE r.section_id = $1 AND r.status <> 'archived'`, sectionID))
}

// Target reads a section as a routine target.
func (r *PostgresRoutineRepository) Target(ctx context.Context, sectionID uuid.UUID) (*RoutineTarget, error) {
	return loadTarget(ctx, r.db, sectionID)
}

// ---- writes ----

// Create creates a draft routine for a section.
func (r *PostgresRoutineRepository) Create(ctx context.Context, sectionID uuid.UUID, f RoutineFields, actorID uuid.UUID, check func(t *RoutineTarget) error) (*models.ClassRoutine, error) {
	var created *models.ClassRoutine
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var yearID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT academic_year_id FROM sections WHERE id = $1`, sectionID).Scan(&yearID)
		if errors.Is(err, pgx.ErrNoRows) {
			return check(&RoutineTarget{})
		}
		if err != nil {
			return err
		}
		if err := lockRoutineYear(ctx, tx, yearID); err != nil {
			return err
		}
		t, err := loadTarget(ctx, tx, sectionID)
		if err != nil {
			return err
		}
		if err := check(t); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO class_routines (academic_year_id, class_id, section_id, name, working_days, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5::smallint[], $6, $6) RETURNING id`,
			t.Year.ID, t.Class.ID, sectionID, f.Name, days16(f.WorkingDays), actorID).Scan(&id); err != nil {
			return err
		}
		created, err = scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return created, nil
}

// Update saves plan's name and working days.
func (r *PostgresRoutineRepository) Update(ctx context.Context, id, actorID uuid.UUID, plan func(rc *RoutineContext) (*RoutineFields, error)) (*models.ClassRoutine, error) {
	var updated *models.ClassRoutine
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockRoutine(ctx, tx, id)
		if err != nil {
			return err
		}
		rc, err := loadRoutineContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		f, err := plan(rc)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE class_routines SET name = $2, working_days = $3::smallint[], version = version + 1, updated_by = $4, updated_at = now()
			WHERE id = $1`, id, f.Name, days16(f.WorkingDays), actorID); err != nil {
			return err
		}
		updated, err = scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return updated, nil
}

// Delete removes a routine with its entries.
func (r *PostgresRoutineRepository) Delete(ctx context.Context, id uuid.UUID, check func(rc *RoutineContext) error) (*models.ClassRoutine, error) {
	var deleted *models.ClassRoutine
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockRoutine(ctx, tx, id)
		if err != nil {
			return err
		}
		rc, err := loadRoutineContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		if err := check(rc); err != nil {
			return err
		}
		deleted = cur
		_, err = tx.Exec(ctx, `DELETE FROM class_routines WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return deleted, nil
}

// SaveEntries saves plan's entry changes in one transaction.
func (r *PostgresRoutineRepository) SaveEntries(ctx context.Context, id, actorID uuid.UUID, plan func(rc *RoutineContext) (*EntryWrite, error)) (*RoutineContext, error) {
	var after *RoutineContext
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockRoutine(ctx, tx, id)
		if err != nil {
			return err
		}
		rc, err := loadRoutineContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		w, err := plan(rc)
		if err != nil {
			return err
		}
		for _, d := range w.Deletes {
			tag, err := tx.Exec(ctx, `DELETE FROM class_routine_entries WHERE id = $1 AND routine_id = $2`, d, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrRoutineConflict
			}
		}
		// Moves are checked at commit, so swapping two periods' times doesn't
		// trip the overlap constraints halfway through.
		if len(w.Updates) > 0 {
			if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL DEFERRED`); err != nil {
				return err
			}
		}
		for _, u := range w.Updates {
			tag, err := tx.Exec(ctx, `
				UPDATE class_routine_entries SET day_of_week = $3, start_time = $4::time, end_time = $5::time, period_number = $6,
				       label = $7, entry_type = $8, subject_id = $9, teacher_id = $10, room_number = $11,
				       version = version + 1, updated_by = $12, updated_at = now()
				WHERE id = $1 AND version = $2 AND routine_id = $13`,
				u.ID, u.Version, u.Day, u.Start, u.End, u.PeriodNumber, u.Label, string(u.Type), u.SubjectID, u.TeacherID, u.Room, actorID, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrRoutineConflict
			}
		}
		if err := insertEntries(ctx, tx, cur, w.Creates, actorID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE class_routines SET version = version + 1, updated_by = $2, updated_at = now() WHERE id = $1`, id, actorID); err != nil {
			return err
		}
		// Surface deferred constraint violations here rather than at commit.
		if len(w.Updates) > 0 {
			if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
				return err
			}
		}
		saved, err := scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
		if err != nil {
			return err
		}
		after, err = loadRoutineContext(ctx, tx, saved)
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return after, nil
}

// Copy creates a draft routine for the target section from a source routine.
func (r *PostgresRoutineRepository) Copy(ctx context.Context, sourceID, targetSectionID uuid.UUID, actorID uuid.UUID,
	plan func(src *RoutineContext, t *RoutineTarget) (*RoutineFields, []EntryFields, error)) (*models.ClassRoutine, error) {
	var created *models.ClassRoutine
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var srcYear, dstYear uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT academic_year_id FROM class_routines WHERE id = $1`, sourceID).Scan(&srcYear); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT academic_year_id FROM sections WHERE id = $1`, targetSectionID).Scan(&dstYear)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Lock years in a fixed order so two copies never deadlock.
		years := []uuid.UUID{srcYear}
		if dstYear != uuid.Nil && dstYear != srcYear {
			years = append(years, dstYear)
			if years[1].String() < years[0].String() {
				years[0], years[1] = years[1], years[0]
			}
		}
		for _, y := range years {
			if err := lockRoutineYear(ctx, tx, y); err != nil {
				return err
			}
		}
		src, err := scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, sourceID))
		if err != nil {
			return err
		}
		sc, err := loadRoutineContext(ctx, tx, src)
		if err != nil {
			return err
		}
		t := &RoutineTarget{}
		if dstYear != uuid.Nil {
			if t, err = loadTarget(ctx, tx, targetSectionID); err != nil {
				return err
			}
		}
		f, entries, err := plan(sc, t)
		if err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO class_routines (academic_year_id, class_id, section_id, name, working_days, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5::smallint[], $6, $6) RETURNING id`,
			t.Year.ID, t.Class.ID, targetSectionID, f.Name, days16(f.WorkingDays), actorID).Scan(&id); err != nil {
			return err
		}
		dst := &models.ClassRoutine{ID: id, AcademicYear: t.Year, Class: t.Class, Section: t.Section}
		if err := insertEntries(ctx, tx, dst, entries, actorID); err != nil {
			return err
		}
		created, err = scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return created, nil
}

// SetStatus saves plan's status transition.
func (r *PostgresRoutineRepository) SetStatus(ctx context.Context, id, actorID uuid.UUID, plan func(rc *RoutineContext) (*RoutineStatusChange, error)) (*models.ClassRoutine, error) {
	var updated *models.ClassRoutine
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockRoutine(ctx, tx, id)
		if err != nil {
			return err
		}
		rc, err := loadRoutineContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		ch, err := plan(rc)
		if err != nil {
			return err
		}
		switch ch.Status {
		case models.RoutinePublished:
			_, err = tx.Exec(ctx, `UPDATE class_routines SET status = 'published', published_at = now(), published_by = $2,
				version = version + 1, updated_by = $2, updated_at = now() WHERE id = $1`, id, actorID)
		case models.RoutineArchived:
			_, err = tx.Exec(ctx, `UPDATE class_routines SET status = 'archived', archived_at = now(), archived_by = $2, archive_reason = $3,
				version = version + 1, updated_by = $2, updated_at = now() WHERE id = $1`, id, actorID, ch.Reason)
		default:
			err = fmt.Errorf("unsupported routine status %q", ch.Status)
		}
		if err != nil {
			return err
		}
		updated, err = scanRoutine(tx.QueryRow(ctx, routineSelect+` WHERE r.id = $1`, id))
		return err
	})
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return updated, nil
}

// ---- schedules, teachers & history ----

// Schedule lists entries with where they are taught.
func (r *PostgresRoutineRepository) Schedule(ctx context.Context, f ScheduleFilter) ([]models.ScheduleItem, error) {
	statuses := []string{}
	for _, s := range f.Statuses {
		statuses = append(statuses, string(s))
	}
	if len(statuses) == 0 {
		statuses = []string{string(models.RoutineDraft), string(models.RoutinePublished)}
	}
	where, args := []string{"e.academic_year_id = $1", "r.status = ANY($2)"}, []any{f.AcademicYearID, statuses}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.TeacherID != nil {
		add("e.teacher_id = $%d", *f.TeacherID)
	}
	if f.Day != nil {
		add("e.day_of_week = $%d", *f.Day)
	}
	if f.ClassID != nil {
		add("e.class_id = $%d", *f.ClassID)
	}
	if f.SectionID != nil {
		add("e.section_id = $%d", *f.SectionID)
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+entryColumns+`,
		       r.id, r.name, r.status,
		       y.id, y.name, y.status, y.is_current, y.start_date, y.end_date,
		       c.id, c.name, c.code, c.display_order, c.status,
		       s.id, s.name, s.code, s.room_number, s.status
		FROM class_routine_entries e
		JOIN class_routines r ON r.id = e.routine_id
		JOIN academic_years y ON y.id = e.academic_year_id
		JOIN classes c ON c.id = e.class_id
		JOIN sections s ON s.id = e.section_id`+entryJoins+`
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY e.day_of_week, e.start_time, c.display_order, lower(c.name), lower(s.name), e.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ScheduleItem{}
	for rows.Next() {
		var (
			es                                        entryScan
			it                                        models.ScheduleItem
			rStatus, yName, yStatus, cStatus, sStatus string
			yID                                       uuid.UUID
			yCurrent                                  bool
			yStart, yEnd                              time.Time
		)
		dest := append(es.targets(), &it.Routine.ID, &it.Routine.Name, &rStatus,
			&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd,
			&it.Class.ID, &it.Class.Name, &it.Class.Code, &it.Class.DisplayOrder, &cStatus,
			&it.Section.ID, &it.Section.Name, &it.Section.Code, &it.Section.RoomNumber, &sStatus)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		it.RoutineEntry = es.entry()
		it.Routine.Status = models.RoutineStatus(rStatus)
		it.AcademicYear = yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
		it.Class.Status, it.Section.Status = models.Status(cStatus), models.Status(sStatus)
		out = append(out, it)
	}
	return out, rows.Err()
}

func scanTeacherRef(row pgx.Row) (*models.TeacherRef, error) {
	var (
		id                     uuid.UUID
		emp, name, des, status string
		photo                  *time.Time
	)
	if err := row.Scan(&id, &emp, &name, &des, &status, &photo); err != nil {
		return nil, err
	}
	t := teacherRef(id, emp, name, des, status, photo)
	return &t, nil
}

// Teacher reads a teacher.
func (r *PostgresRoutineRepository) Teacher(ctx context.Context, id uuid.UUID) (*models.TeacherRef, error) {
	t, err := scanTeacherRef(r.db.QueryRow(ctx, `SELECT id, employee_id, full_name, designation, status, photo_updated_at FROM teachers WHERE id = $1`, id))
	if err != nil {
		return nil, mapRoutineError(err)
	}
	return t, nil
}

// TeacherByUser returns the teacher linked to a login (nil when none).
func (r *PostgresRoutineRepository) TeacherByUser(ctx context.Context, userID uuid.UUID) (*models.TeacherRef, error) {
	t, err := scanTeacherRef(r.db.QueryRow(ctx, `SELECT id, employee_id, full_name, designation, status, photo_updated_at FROM teachers WHERE user_id = $1`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

// History lists the routine's activity entries, newest first.
func (r *PostgresRoutineRepository) History(ctx context.Context, id uuid.UUID) ([]models.ActivityItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT l.id, l.action, l.entity_type, l.entity_id, l.summary, l.metadata, l.created_at,
		       a.first_name || ' ' || a.last_name, a.role
		FROM activity_logs l LEFT JOIN users a ON a.id = l.actor_id
		WHERE l.entity_type = 'class_routine' AND l.entity_id = $1
		ORDER BY l.created_at DESC, l.id DESC LIMIT 200`, id)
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
