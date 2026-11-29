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

const feeCategorySelect = `
	SELECT k.id, k.name, k.code, k.description, k.category_type, k.status,
	       (SELECT count(DISTINCT i.structure_id) FROM fee_structure_items i WHERE i.category_id = k.id),
	       (SELECT count(DISTINCT i.structure_id) FROM fee_structure_items i JOIN fee_structures f ON f.id = i.structure_id
	         WHERE i.category_id = k.id AND f.status <> 'draft'),
	       k.created_at, k.updated_at
	FROM fee_categories k`

const feeStructureSelect = `
	SELECT f.id, f.name, f.code,
	       y.id, y.name, y.status, y.is_current, y.start_date, y.end_date,
	       c.id, c.name, c.code, c.display_order, c.status,
	       s.id, s.name, s.status,
	       f.description, f.currency, f.status, f.revision, f.previous_structure_id,
	       (SELECT n.id FROM fee_structures n WHERE n.previous_structure_id = f.id),
	       f.version, f.published_at, f.published_by, pu.first_name || ' ' || pu.last_name,
	       f.archived_at, f.archived_by, au.first_name || ' ' || au.last_name, f.archive_reason,
	       f.created_by, cu.first_name || ' ' || cu.last_name,
	       f.updated_by, uu.first_name || ' ' || uu.last_name,
	       f.created_at, f.updated_at
	FROM fee_structures f
	JOIN academic_years y ON y.id = f.academic_year_id
	JOIN classes c ON c.id = f.class_id
	LEFT JOIN sections s ON s.id = f.section_id
	LEFT JOIN users pu ON pu.id = f.published_by
	LEFT JOIN users au ON au.id = f.archived_by
	LEFT JOIN users cu ON cu.id = f.created_by
	LEFT JOIN users uu ON uu.id = f.updated_by`

const feeStructureOrder = ` ORDER BY y.start_date DESC, c.display_order, lower(c.name), s.name NULLS FIRST, f.code, f.revision DESC`

// money writes hundredths as an exact NUMERIC.
const money = `::numeric / 100`

// PostgresFeeRepository implements FeeRepository using pgx.
type PostgresFeeRepository struct {
	db *pgxpool.Pool
}

// NewPostgresFeeRepository creates a fee repository.
func NewPostgresFeeRepository(db *pgxpool.Pool) *PostgresFeeRepository {
	return &PostgresFeeRepository{db: db}
}

func mapFeeError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "fee_categories_code_key":
			return ErrFeeCategoryCodeTaken
		case pgErr.Code == "23505" && pgErr.ConstraintName == "fee_categories_name_key":
			return ErrFeeCategoryNameTaken
		case pgErr.Code == "23505" && pgErr.ConstraintName == "fee_structures_code_revision_key":
			return ErrFeeCodeTaken
		case pgErr.Code == "23505" && pgErr.ConstraintName == "fee_structures_one_published":
			return ErrFeeScopePublished
		case pgErr.Code == "23505" && pgErr.ConstraintName == "fee_structures_one_revision":
			return ErrFeeRevisionExists
		case pgErr.Code == "23505" && pgErr.ConstraintName == "fee_structure_items_category_key":
			return ErrFeeDuplicateCategory
		case pgErr.Code == "23514" && pgErr.ConstraintName == "fee_structures_history_kept":
			return ErrFeeLocked
		case pgErr.Code == "23514" && pgErr.ConstraintName == "fee_installments_total":
			return ErrFeeInstallmentTotal
		case pgErr.Code == "23514" && pgErr.ConstraintName == "fee_installments_due_in_year":
			return ErrFeeDueOutsideYear
		case pgErr.Code == "23503" && strings.HasPrefix(pgErr.ConstraintName, "fee_structure_items_category"):
			return ErrFeeCategoryInUse
		case pgErr.Code == "23505", pgErr.Code == "23503":
			return ErrFeeConflict
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---- categories ----

func scanFeeCategory(row pgx.Row) (*models.FeeCategory, error) {
	var (
		k           models.FeeCategory
		typ, status string
	)
	if err := row.Scan(&k.ID, &k.Name, &k.Code, &k.Description, &typ, &status, &k.Structures, &k.Published, &k.CreatedAt, &k.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	k.Type, k.Status = models.FeeCategoryType(typ), models.Status(status)
	return &k, nil
}

// Categories returns a filtered page of categories.
func (r *PostgresFeeRepository) Categories(ctx context.Context, f FeeCategoryFilter) ([]models.FeeCategory, int, error) {
	where, args := []string{"TRUE"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Status != nil {
		add("k.status = $%d", string(*f.Status))
	}
	if f.Type != nil {
		add("k.category_type = $%d", string(*f.Type))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		add("(k.name ILIKE $%[1]d OR k.code ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM fee_categories k`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, feeCategorySelect+cond+fmt.Sprintf(` ORDER BY k.status, lower(k.name) LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.FeeCategory{}
	for rows.Next() {
		k, err := scanFeeCategory(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *k)
	}
	return out, total, rows.Err()
}

// Category reads one category.
func (r *PostgresFeeRepository) Category(ctx context.Context, id uuid.UUID) (*models.FeeCategory, error) {
	return scanFeeCategory(r.db.QueryRow(ctx, feeCategorySelect+` WHERE k.id = $1`, id))
}

// CreateCategory inserts a category.
func (r *PostgresFeeRepository) CreateCategory(ctx context.Context, f FeeCategoryFields, actorID uuid.UUID) (*models.FeeCategory, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		INSERT INTO fee_categories (name, code, description, category_type, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5) RETURNING id`, f.Name, f.Code, f.Description, string(f.Type), actorID).Scan(&id)
	if err != nil {
		return nil, mapFeeError(err)
	}
	return r.Category(ctx, id)
}

// UpdateCategory saves plan's changes under a row lock.
func (r *PostgresFeeRepository) UpdateCategory(ctx context.Context, id, actorID uuid.UUID,
	plan func(cur *models.FeeCategory) (*FeeCategoryFields, *models.Status, error)) (*models.FeeCategory, error) {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := scanFeeCategory(tx.QueryRow(ctx, feeCategorySelect+` WHERE k.id = $1 FOR UPDATE OF k`, id))
		if err != nil {
			return err
		}
		f, st, err := plan(cur)
		if err != nil {
			return err
		}
		if f != nil {
			if _, err := tx.Exec(ctx, `UPDATE fee_categories SET name = $2, code = $3, description = $4, category_type = $5, updated_by = $6, updated_at = now() WHERE id = $1`,
				id, f.Name, f.Code, f.Description, string(f.Type), actorID); err != nil {
				return err
			}
		}
		if st != nil {
			if _, err := tx.Exec(ctx, `UPDATE fee_categories SET status = $2, updated_by = $3, updated_at = now() WHERE id = $1`, id, string(*st), actorID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return r.Category(ctx, id)
}

// DeleteCategory removes a category no structure uses.
func (r *PostgresFeeRepository) DeleteCategory(ctx context.Context, id uuid.UUID, check func(cur *models.FeeCategory) error) (*models.FeeCategory, error) {
	var deleted *models.FeeCategory
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := scanFeeCategory(tx.QueryRow(ctx, feeCategorySelect+` WHERE k.id = $1 FOR UPDATE OF k`, id))
		if err != nil {
			return err
		}
		if err := check(cur); err != nil {
			return err
		}
		deleted = cur
		_, err = tx.Exec(ctx, `DELETE FROM fee_categories WHERE id = $1`, id)
		return err
	})
	if isReferencedError(err) {
		return nil, ErrFeeCategoryInUse
	}
	if err != nil {
		return nil, mapFeeError(err)
	}
	return deleted, nil
}

// ---- structures: reading ----

func scanFeeStructure(row pgx.Row) (*models.FeeStructure, error) {
	var (
		s                               models.FeeStructure
		yID                             uuid.UUID
		yName, yStatus, cStatus, status string
		yCurrent                        bool
		yStart, yEnd                    time.Time
		secID                           *uuid.UUID
		secName, secStatus              *string
		pubBy, arBy, crBy, upBy         *uuid.UUID
		pubName, arName, crName, upName *string
	)
	err := row.Scan(&s.ID, &s.Name, &s.Code,
		&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd,
		&s.Class.ID, &s.Class.Name, &s.Class.Code, &s.Class.DisplayOrder, &cStatus,
		&secID, &secName, &secStatus,
		&s.Description, &s.Currency, &status, &s.Revision, &s.PreviousID, &s.RevisedByID,
		&s.Version, &s.PublishedAt, &pubBy, &pubName, &s.ArchivedAt, &arBy, &arName, &s.ArchiveReason,
		&crBy, &crName, &upBy, &upName, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	s.AcademicYear = yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
	s.Class.Status, s.Status = models.Status(cStatus), models.FeeStructureStatus(status)
	if secID != nil {
		s.Section = &models.FeeSectionRef{ID: *secID, Name: *secName, Status: models.Status(*secStatus)}
	}
	s.PublishedBy, s.ArchivedBy = actorRef(pubBy, pubName), actorRef(arBy, arName)
	s.CreatedBy, s.UpdatedBy = actorRef(crBy, crName), actorRef(upBy, upName)
	s.Summary = models.Summarize(nil)
	return &s, nil
}

// readFeeItems loads the items (with installments) of structures, by structure.
func readFeeItems(ctx context.Context, q attendanceQuerier, ids []uuid.UUID) (map[uuid.UUID][]models.FeeItem, error) {
	out := map[uuid.UUID][]models.FeeItem{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT i.id, i.structure_id, k.id, k.name, k.code, k.category_type, k.status,
		       (i.amount * 100)::bigint, i.billing_frequency, i.is_compulsory, i.description, i.display_order,
		       i.installment_mode, i.version, i.updated_at
		FROM fee_structure_items i JOIN fee_categories k ON k.id = i.category_id
		WHERE i.structure_id = ANY($1)
		ORDER BY i.structure_id, i.display_order, i.created_at, i.id`, ids)
	if err != nil {
		return nil, err
	}
	index := map[uuid.UUID][2]int{}
	var itemIDs []uuid.UUID
	for rows.Next() {
		var (
			it                 models.FeeItem
			typ, kStatus, freq string
			mode               *string
			amount             int64
		)
		if err := rows.Scan(&it.ID, &it.StructureID, &it.Category.ID, &it.Category.Name, &it.Category.Code, &typ, &kStatus,
			&amount, &freq, &it.IsCompulsory, &it.Description, &it.DisplayOrder, &mode, &it.Version, &it.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		it.Category.Type, it.Category.Status = models.FeeCategoryType(typ), models.Status(kStatus)
		it.Amount, it.Frequency = models.Money(amount), models.BillingFrequency(freq)
		if mode != nil {
			m := models.InstallmentMode(*mode)
			it.InstallmentMode = &m
		}
		it.Installments = []models.FeeInstallment{}
		out[it.StructureID] = append(out[it.StructureID], it)
		index[it.ID] = [2]int{0, len(out[it.StructureID]) - 1}
		itemIDs = append(itemIDs, it.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(itemIDs) == 0 {
		return out, nil
	}
	irows, err := q.Query(ctx, `
		SELECT n.id, n.item_id, i.structure_id, n.installment_number, n.name, (n.percentage * 100)::bigint, (n.amount * 100)::bigint, n.due_date
		FROM fee_installments n JOIN fee_structure_items i ON i.id = n.item_id
		WHERE n.item_id = ANY($1) ORDER BY n.item_id, n.installment_number`, itemIDs)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var (
			n           models.FeeInstallment
			structureID uuid.UUID
			pct         *int64
			amount      int64
			due         time.Time
		)
		if err := irows.Scan(&n.ID, &n.ItemID, &structureID, &n.Number, &n.Name, &pct, &amount, &due); err != nil {
			return nil, err
		}
		if pct != nil {
			p := models.Percent(*pct)
			n.Percentage = &p
		}
		n.Amount, n.DueDate = models.Money(amount), due.Format(models.DateLayout)
		pos := index[n.ItemID][1]
		items := out[structureID]
		items[pos].Installments = append(items[pos].Installments, n)
	}
	return out, irows.Err()
}

func withSummaries(ctx context.Context, q attendanceQuerier, list []models.FeeStructure) error {
	ids := make([]uuid.UUID, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	items, err := readFeeItems(ctx, q, ids)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].Summary = models.Summarize(items[list[i].ID])
	}
	return nil
}

// Structures returns a filtered page of structures with their summaries.
func (r *PostgresFeeRepository) Structures(ctx context.Context, f FeeStructureFilter) ([]models.FeeStructure, int, error) {
	where, args := []string{"TRUE"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.AcademicYearID != nil {
		add("f.academic_year_id = $%d", *f.AcademicYearID)
	}
	if f.ClassID != nil {
		add("f.class_id = $%d", *f.ClassID)
	}
	if f.SectionID != nil {
		add("f.section_id = $%d", *f.SectionID)
	}
	if f.ClassWideOnly {
		where = append(where, "f.section_id IS NULL")
	}
	if f.Status != nil {
		add("f.status = $%d", string(*f.Status))
	}
	if f.CategoryID != nil {
		add("EXISTS (SELECT 1 FROM fee_structure_items i WHERE i.structure_id = f.id AND i.category_id = $%d)", *f.CategoryID)
	}
	if f.Frequency != nil {
		add("EXISTS (SELECT 1 FROM fee_structure_items i WHERE i.structure_id = f.id AND i.billing_frequency = $%d)", string(*f.Frequency))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		add("(f.name ILIKE $%[1]d OR f.code ILIKE $%[1]d OR c.name ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM fee_structures f JOIN classes c ON c.id = f.class_id`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, feeStructureSelect+cond+feeStructureOrder+fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	out := []models.FeeStructure{}
	for rows.Next() {
		s, err := scanFeeStructure(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, *s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := withSummaries(ctx, r.db, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// Year reads an academic year; Nil means the current one (nil when none).
func (r *PostgresFeeRepository) Year(ctx context.Context, id uuid.UUID) (*models.YearRef, error) {
	return (&PostgresRoutineRepository{db: r.db}).Year(ctx, id)
}

// Stats counts structures (of a year; all years when Nil and none is current) and categories.
func (r *PostgresFeeRepository) Stats(ctx context.Context, yearID uuid.UUID) (*models.FeeStats, error) {
	st := &models.FeeStats{}
	y, err := r.Year(ctx, yearID)
	if err != nil {
		return nil, err
	}
	if y == nil && yearID != uuid.Nil {
		return nil, ErrYearNotFound
	}
	st.AcademicYear = y
	var yid *uuid.UUID
	if y != nil {
		yid = &y.ID
	}
	if err := r.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE status = 'published'), count(*) FILTER (WHERE status = 'draft'), count(*) FILTER (WHERE status = 'archived')
		FROM fee_structures WHERE $1::uuid IS NULL OR academic_year_id = $1`, yid).Scan(&st.Structures, &st.Published, &st.Draft, &st.Archived); err != nil {
		return nil, err
	}
	if err := r.db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE status = 'active') FROM fee_categories`).Scan(&st.Categories, &st.ActiveCategories); err != nil {
		return nil, err
	}
	if yid == nil {
		return st, nil
	}
	// A class is covered when it has a published class-wide structure, or every
	// active section has a published section override.
	err = r.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE NOT covered) FROM (
		  SELECT c.id,
		         EXISTS (SELECT 1 FROM fee_structures f WHERE f.academic_year_id = $1 AND f.class_id = c.id AND f.section_id IS NULL AND f.status = 'published')
		         OR NOT EXISTS (SELECT 1 FROM sections s WHERE s.class_id = c.id AND s.academic_year_id = $1 AND s.status = 'active'
		                          AND NOT EXISTS (SELECT 1 FROM fee_structures f WHERE f.section_id = s.id AND f.status = 'published')) AS covered
		  FROM classes c
		  WHERE EXISTS (SELECT 1 FROM sections s WHERE s.class_id = c.id AND s.academic_year_id = $1 AND s.status = 'active')
		) x`, *yid).Scan(&st.Classes, &st.ClassesNotCovered)
	if err != nil {
		return nil, err
	}
	return st, nil
}

func loadFeeTarget(ctx context.Context, q attendanceQuerier, f FeeStructureFields, exclude *uuid.UUID) (*FeeTarget, error) {
	t := &FeeTarget{Categories: map[uuid.UUID]models.FeeCategory{}}
	var (
		yID            uuid.UUID
		yName, yStatus string
		yCurrent       bool
		yStart, yEnd   time.Time
	)
	err := q.QueryRow(ctx, `SELECT id, name, status, is_current, start_date, end_date FROM academic_years WHERE id = $1`, f.AcademicYearID).
		Scan(&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd)
	switch {
	case err == nil:
		y := yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
		t.Year = &y
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	var (
		c       models.ClassRef
		cStatus string
	)
	err = q.QueryRow(ctx, `SELECT id, name, code, display_order, status FROM classes WHERE id = $1`, f.ClassID).Scan(&c.ID, &c.Name, &c.Code, &c.DisplayOrder, &cStatus)
	switch {
	case err == nil:
		c.Status = models.Status(cStatus)
		t.Class = &c
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	if f.SectionID != nil {
		var (
			sec    models.FeeSectionRef
			status string
		)
		err = q.QueryRow(ctx, `SELECT id, name, status FROM sections WHERE id = $1 AND class_id = $2 AND academic_year_id = $3`,
			*f.SectionID, f.ClassID, f.AcademicYearID).Scan(&sec.ID, &sec.Name, &status)
		switch {
		case err == nil:
			sec.Status = models.Status(status)
			t.Section, t.SectionFound = &sec, true
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}
	rows, err := q.Query(ctx, feeCategorySelect)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		k, err := scanFeeCategory(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		t.Categories[k.ID] = *k
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if f.Code != "" {
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fee_structures WHERE code = $1 AND ($2::uuid IS NULL OR id <> $2))`, f.Code, exclude).Scan(&t.CodeTaken); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// Target reads the references of a new structure.
func (r *PostgresFeeRepository) Target(ctx context.Context, f FeeStructureFields) (*FeeTarget, error) {
	return loadFeeTarget(ctx, r.db, f, nil)
}

func fieldsOf(s *models.FeeStructure) FeeStructureFields {
	f := FeeStructureFields{Name: s.Name, Code: s.Code, AcademicYearID: s.AcademicYear.ID, ClassID: s.Class.ID, Description: s.Description}
	if s.Section != nil {
		id := s.Section.ID
		f.SectionID = &id
	}
	return f
}

func loadFeeContext(ctx context.Context, q attendanceQuerier, s *models.FeeStructure) (*FeeContext, error) {
	fc := &FeeContext{Structure: *s}
	items, err := readFeeItems(ctx, q, []uuid.UUID{s.ID})
	if err != nil {
		return nil, err
	}
	fc.Items = items[s.ID]
	if fc.Items == nil {
		fc.Items = []models.FeeItem{}
	}
	fc.Structure.Summary = models.Summarize(fc.Items)
	t, err := loadFeeTarget(ctx, q, fieldsOf(s), &s.ID)
	if err != nil {
		return nil, err
	}
	fc.Target = *t
	rows, err := q.Query(ctx, feeStructureSelect+` WHERE f.academic_year_id = $1 AND f.class_id = $2 AND f.status = 'published' AND f.id <> $3`+feeStructureOrder,
		s.AcademicYear.ID, s.Class.ID, s.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fc.Published = []models.FeeStructure{}
	for rows.Next() {
		p, err := scanFeeStructure(rows)
		if err != nil {
			return nil, err
		}
		fc.Published = append(fc.Published, *p)
	}
	return fc, rows.Err()
}

// Context reads a structure with its items and checks.
func (r *PostgresFeeRepository) Context(ctx context.Context, id uuid.UUID) (*FeeContext, error) {
	var fc *FeeContext
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		s, err := scanFeeStructure(tx.QueryRow(ctx, feeStructureSelect+` WHERE f.id = $1`, id))
		if err != nil {
			return err
		}
		fc, err = loadFeeContext(ctx, tx, s)
		return err
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return fc, nil
}

// ItemStructure returns the structure an item belongs to.
func (r *PostgresFeeRepository) ItemStructure(ctx context.Context, itemID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT structure_id FROM fee_structure_items WHERE id = $1`, itemID).Scan(&id)
	return id, mapFeeError(err)
}

// Revisions lists the structures sharing a code, oldest first.
func (r *PostgresFeeRepository) Revisions(ctx context.Context, code string) ([]models.FeeStructure, error) {
	rows, err := r.db.Query(ctx, feeStructureSelect+` WHERE f.code = $1 ORDER BY f.revision`, code)
	if err != nil {
		return nil, err
	}
	out := []models.FeeStructure{}
	for rows.Next() {
		s, err := scanFeeStructure(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, withSummaries(ctx, r.db, out)
}

// History lists the activity of structures, newest first.
func (r *PostgresFeeRepository) History(ctx context.Context, ids []uuid.UUID) ([]models.ActivityItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT l.id, l.action, l.entity_type, l.entity_id, l.summary, l.metadata, l.created_at,
		       a.first_name || ' ' || a.last_name, a.role
		FROM activity_logs l LEFT JOIN users a ON a.id = l.actor_id
		WHERE l.entity_type = 'fee_structure' AND l.entity_id = ANY($1)
		ORDER BY l.created_at DESC, l.id DESC LIMIT 300`, ids)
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

// Applicable returns the published structure for a section: its override, else its class's.
func (r *PostgresFeeRepository) Applicable(ctx context.Context, sectionID uuid.UUID) (*models.FeeStructure, error) {
	return scanFeeStructure(r.db.QueryRow(ctx, feeStructureSelect+`
		JOIN sections t ON t.id = $1
		WHERE f.status = 'published' AND f.academic_year_id = t.academic_year_id AND f.class_id = t.class_id
		  AND (f.section_id = t.id OR f.section_id IS NULL)
		ORDER BY f.section_id IS NULL LIMIT 1`, sectionID))
}

// EnrollmentSection returns the section of an enrollment.
func (r *PostgresFeeRepository) EnrollmentSection(ctx context.Context, enrollmentID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT section_id FROM student_enrollments WHERE id = $1`, enrollmentID).Scan(&id)
	return id, mapFeeError(err)
}

// ---- structures: writing ----

// lockFeeScope serialises writes to one class's structures in a year, so
// conflict checks see a stable picture.
func lockFeeScope(ctx context.Context, tx pgx.Tx, yearID, classID uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('classora:fees:' || $1 || ':' || $2, 0))`, yearID.String(), classID.String())
	return err
}

func lockFeeStructure(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*models.FeeStructure, error) {
	var yearID, classID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT academic_year_id, class_id FROM fee_structures WHERE id = $1`, id).Scan(&yearID, &classID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := lockFeeScope(ctx, tx, yearID, classID); err != nil {
		return nil, err
	}
	return scanFeeStructure(tx.QueryRow(ctx, feeStructureSelect+` WHERE f.id = $1 FOR UPDATE OF f`, id))
}

func insertFeeItem(ctx context.Context, tx pgx.Tx, structureID uuid.UUID, it FeeItemFields, order int, actorID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO fee_structure_items (structure_id, category_id, amount, billing_frequency, is_compulsory, description, display_order, created_by, updated_by)
		VALUES ($1, $2, $3`+money+`, $4, $5, $6, $7, $8, $8) RETURNING id`,
		structureID, it.CategoryID, int64(it.Amount), string(it.Frequency), it.IsCompulsory, it.Description, order, actorID).Scan(&id)
	return id, err
}

func readFeeStructure(ctx context.Context, q attendanceQuerier, id uuid.UUID) (*models.FeeStructure, error) {
	s, err := scanFeeStructure(q.QueryRow(ctx, feeStructureSelect+` WHERE f.id = $1`, id))
	if err != nil {
		return nil, err
	}
	items, err := readFeeItems(ctx, q, []uuid.UUID{id})
	if err != nil {
		return nil, err
	}
	s.Summary = models.Summarize(items[id])
	return s, nil
}

// CreateStructure inserts a draft structure with its items.
func (r *PostgresFeeRepository) CreateStructure(ctx context.Context, f FeeStructureFields, items []FeeItemFields, actorID uuid.UUID, check func(t *FeeTarget) error) (*models.FeeStructure, error) {
	var created *models.FeeStructure
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := lockFeeScope(ctx, tx, f.AcademicYearID, f.ClassID); err != nil {
			return err
		}
		t, err := loadFeeTarget(ctx, tx, f, nil)
		if err != nil {
			return err
		}
		if err := check(t); err != nil {
			return err
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO fee_structures (name, code, academic_year_id, class_id, section_id, description, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7) RETURNING id`,
			f.Name, f.Code, f.AcademicYearID, f.ClassID, f.SectionID, f.Description, actorID).Scan(&id); err != nil {
			return err
		}
		for i, it := range items {
			if _, err := insertFeeItem(ctx, tx, id, it, i+1, actorID); err != nil {
				return err
			}
		}
		created, err = readFeeStructure(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return created, nil
}

// Mutate saves plan's changes to a draft structure in one transaction.
func (r *PostgresFeeRepository) Mutate(ctx context.Context, id, actorID uuid.UUID, plan func(fc *FeeContext) (*FeeWrite, error)) (*FeeContext, error) {
	var after *FeeContext
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockFeeStructure(ctx, tx, id)
		if err != nil {
			return err
		}
		fc, err := loadFeeContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		w, err := plan(fc)
		if err != nil {
			return err
		}
		if w.Fields != nil {
			f := w.Fields
			if _, err := tx.Exec(ctx, `UPDATE fee_structures SET name = $2, code = $3, section_id = $4, description = $5 WHERE id = $1`,
				id, f.Name, f.Code, f.SectionID, f.Description); err != nil {
				return err
			}
		}
		for _, d := range w.DeleteItems {
			tag, err := tx.Exec(ctx, `DELETE FROM fee_structure_items WHERE id = $1 AND structure_id = $2`, d, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrFeeConflict
			}
		}
		for _, u := range w.UpdateItems {
			tag, err := tx.Exec(ctx, `
				UPDATE fee_structure_items SET category_id = $3, amount = $4`+money+`, billing_frequency = $5, is_compulsory = $6, description = $7,
				       version = version + 1, updated_by = $8, updated_at = now()
				WHERE id = $1 AND version = $2 AND structure_id = $9`,
				u.ID, u.Version, u.CategoryID, int64(u.Amount), string(u.Frequency), u.IsCompulsory, u.Description, actorID, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrFeeConflict
			}
		}
		var maxOrder int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(display_order), 0) FROM fee_structure_items WHERE structure_id = $1`, id).Scan(&maxOrder); err != nil {
			return err
		}
		for i, c := range w.CreateItems {
			if _, err := insertFeeItem(ctx, tx, id, c, maxOrder+i+1, actorID); err != nil {
				return err
			}
		}
		for i, itemID := range w.Order {
			if _, err := tx.Exec(ctx, `UPDATE fee_structure_items SET display_order = $3 WHERE id = $1 AND structure_id = $2`, itemID, id, i+1); err != nil {
				return err
			}
		}
		for itemID, p := range w.Plans {
			if _, err := tx.Exec(ctx, `DELETE FROM fee_installments WHERE item_id = $1`, itemID); err != nil {
				return err
			}
			var mode *string
			if p.Mode != nil {
				m := string(*p.Mode)
				mode = &m
			}
			tag, err := tx.Exec(ctx, `UPDATE fee_structure_items SET installment_mode = $3, version = version + 1, updated_by = $4, updated_at = now()
				WHERE id = $1 AND structure_id = $2`, itemID, id, mode, actorID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrFeeConflict
			}
			for _, n := range p.Installments {
				var pct *int64
				if n.Percentage != nil {
					v := int64(*n.Percentage)
					pct = &v
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO fee_installments (item_id, installment_number, name, percentage, amount, due_date)
					VALUES ($1, $2, $3, $4`+money+`, $5`+money+`, $6)`,
					itemID, n.Number, n.Name, pct, int64(n.Amount), n.DueDate); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE fee_structures SET version = version + 1, updated_by = $2, updated_at = now() WHERE id = $1`, id, actorID); err != nil {
			return err
		}
		// Check installment totals now rather than at commit.
		if _, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
			return err
		}
		saved, err := scanFeeStructure(tx.QueryRow(ctx, feeStructureSelect+` WHERE f.id = $1`, id))
		if err != nil {
			return err
		}
		after, err = loadFeeContext(ctx, tx, saved)
		return err
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return after, nil
}

// DeleteStructure removes a draft structure with its items and installments.
func (r *PostgresFeeRepository) DeleteStructure(ctx context.Context, id uuid.UUID, check func(fc *FeeContext) error) (*models.FeeStructure, error) {
	var deleted *models.FeeStructure
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockFeeStructure(ctx, tx, id)
		if err != nil {
			return err
		}
		fc, err := loadFeeContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		if err := check(fc); err != nil {
			return err
		}
		deleted = &fc.Structure
		_, err = tx.Exec(ctx, `DELETE FROM fee_structures WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return deleted, nil
}

// SetStatus saves plan's status transition (and archives a superseded structure).
func (r *PostgresFeeRepository) SetStatus(ctx context.Context, id, actorID uuid.UUID, plan func(fc *FeeContext) (*FeeStatusChange, error)) (*models.FeeStructure, error) {
	var updated *models.FeeStructure
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockFeeStructure(ctx, tx, id)
		if err != nil {
			return err
		}
		fc, err := loadFeeContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		ch, err := plan(fc)
		if err != nil {
			return err
		}
		switch ch.Status {
		case models.FeePublished:
			if ch.Supersede != nil {
				reason := fmt.Sprintf("Replaced by revision %d", cur.Revision)
				tag, err := tx.Exec(ctx, `UPDATE fee_structures SET status = 'archived', archived_at = now(), archived_by = $2, archive_reason = $3,
					updated_by = $2, updated_at = now() WHERE id = $1 AND status = 'published'`, *ch.Supersede, actorID, reason)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return ErrFeeConflict
				}
			}
			_, err = tx.Exec(ctx, `UPDATE fee_structures SET status = 'published', published_at = now(), published_by = $2,
				version = version + 1, updated_by = $2, updated_at = now() WHERE id = $1`, id, actorID)
		case models.FeeArchived:
			_, err = tx.Exec(ctx, `UPDATE fee_structures SET status = 'archived', archived_at = now(), archived_by = $2, archive_reason = $3,
				updated_by = $2, updated_at = now() WHERE id = $1`, id, actorID, ch.Reason)
		default:
			err = fmt.Errorf("unsupported fee structure status %q", ch.Status)
		}
		if err != nil {
			return err
		}
		updated, err = readFeeStructure(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return updated, nil
}

// Revise copies a published structure into a new draft revision.
func (r *PostgresFeeRepository) Revise(ctx context.Context, id, actorID uuid.UUID, check func(fc *FeeContext) error) (*models.FeeStructure, error) {
	var created *models.FeeStructure
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		cur, err := lockFeeStructure(ctx, tx, id)
		if err != nil {
			return err
		}
		fc, err := loadFeeContext(ctx, tx, cur)
		if err != nil {
			return err
		}
		if err := check(fc); err != nil {
			return err
		}
		var newID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO fee_structures (name, code, academic_year_id, class_id, section_id, description, currency, revision, previous_structure_id, created_by, updated_by)
			SELECT name, code, academic_year_id, class_id, section_id, description, currency, revision + 1, id, $2, $2
			FROM fee_structures WHERE id = $1 RETURNING id`, id, actorID).Scan(&newID); err != nil {
			return err
		}
		for _, it := range fc.Items {
			var itemID uuid.UUID
			if err := tx.QueryRow(ctx, `
				INSERT INTO fee_structure_items (structure_id, category_id, amount, billing_frequency, is_compulsory, description, display_order, installment_mode, created_by, updated_by)
				SELECT $2, category_id, amount, billing_frequency, is_compulsory, description, display_order, installment_mode, $3, $3
				FROM fee_structure_items WHERE id = $1 RETURNING id`, it.ID, newID, actorID).Scan(&itemID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO fee_installments (item_id, installment_number, name, percentage, amount, due_date)
				SELECT $2, installment_number, name, percentage, amount, due_date FROM fee_installments WHERE item_id = $1`, it.ID, itemID); err != nil {
				return err
			}
		}
		created, err = readFeeStructure(ctx, tx, newID)
		return err
	})
	if err != nil {
		return nil, mapFeeError(err)
	}
	return created, nil
}
