package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// Errors returned by the notice repository (Feature 19).
var (
	ErrNoticeCategoryTaken    = errors.New("notice category name or code already in use")
	ErrNoticeCategoryInactive = errors.New("notice category is inactive")
	ErrNoticeNotEditable      = errors.New("notice can no longer be edited")
	ErrNoticeConflict         = errors.New("notice was changed by someone else")
	ErrNoticeWrongStatus      = errors.New("notice is not in the required status")
	ErrNoticeNotDue           = errors.New("scheduled notice is not due yet")
	ErrNoticeTargetInvalid    = errors.New("notice target references a missing record")
	ErrNoticeDuplicateTarget  = errors.New("notice has the same audience rule twice")
)

// NoticeCategoryFilter filters categories.
type NoticeCategoryFilter struct {
	Status *models.Status
	Search string
}

// NoticeCategoryWrite is a category to save.
type NoticeCategoryWrite struct {
	Name        string
	Code        string
	Description *string
}

// TargetSpec is an audience rule, stored (notice targets) or used
// internally for system events (StudentIDs).
type TargetSpec struct {
	Type                               models.NoticeTargetType
	Role                               *models.Role
	YearID, ClassID, SectionID, UserID *uuid.UUID
	Students, Guardians, Teachers      bool
	StudentIDs                         []uuid.UUID // internal: these students (+ guardians when Guardians)
}

// NoticeWrite is the editable content of a notice.
type NoticeWrite struct {
	Title      string
	Body       string
	CategoryID uuid.UUID
	Priority   models.NoticePriority
	PublishAt  *time.Time
	ExpiresAt  *time.Time
	Targets    []TargetSpec
}

// NoticeFilter filters the management list.
type NoticeFilter struct {
	Status                     *models.NoticeStatus
	Priority                   *models.NoticePriority
	CategoryID                 *uuid.UUID
	Role                       *models.Role
	YearID, ClassID, SectionID *uuid.UUID
	PublishFrom, PublishTo     *time.Time
	ExpiresFrom, ExpiresTo     *time.Time
	Search                     string
	Page, PageSize             int
}

// AudienceCount is a recipient preview: how many active accounts the rules
// reach, by role. Nobody's personal details.
type AudienceCount struct {
	Total  int                 `json:"total"`
	ByRole map[models.Role]int `json:"by_role"`
}

// RecipientFilter filters a notice's recipients.
type RecipientFilter struct {
	Read           *bool
	Role           *models.Role
	Search         string
	Page, PageSize int
}

// DeliverySummary counts a notice's in-app deliveries.
type DeliverySummary struct {
	Eligible int                 `json:"eligible"` // resolved at publication
	Created  int                 `json:"notifications_created"`
	Read     int                 `json:"read"`
	Unread   int                 `json:"unread"`
	ByRole   map[models.Role]int `json:"by_role"`
}

// UserNoticeFilter filters a user's notices.
type UserNoticeFilter struct {
	// History includes archived and expired notices (default: active only).
	History        bool
	CategoryID     *uuid.UUID
	Search         string
	Page, PageSize int
}

// UserNotice is a notice as its recipient sees it.
type UserNotice struct {
	ID             uuid.UUID                `json:"id"`
	Title          string                   `json:"title"`
	Body           string                   `json:"body"`
	Category       models.NoticeCategoryRef `json:"category"`
	Priority       models.NoticePriority    `json:"priority"`
	Status         models.NoticeStatus      `json:"status"`
	PublishedAt    time.Time                `json:"published_at"`
	ExpiresAt      *time.Time               `json:"expires_at"`
	Expired        bool                     `json:"expired"`
	IsRead         bool                     `json:"is_read"`
	NotificationID uuid.UUID                `json:"notification_id"`
}

// NotificationFilter filters a user's inbox.
type NotificationFilter struct {
	Read           *bool
	Type           *models.NotificationType
	From, To       *time.Time
	Page, PageSize int
}

// EventNotification is a system event notification to create once per
// account (EventKey makes it idempotent).
type EventNotification struct {
	Type       models.NotificationType
	Title      string
	Message    string
	Priority   models.NoticePriority
	EntityType string
	EntityID   *uuid.UUID
	Link       string
	EventKey   string
}

// NoticeRepository stores notices, their audiences and in-app notifications.
type NoticeRepository interface {
	Categories(ctx context.Context, f NoticeCategoryFilter) ([]models.NoticeCategory, error)
	Category(ctx context.Context, id uuid.UUID) (*models.NoticeCategory, error)
	CreateCategory(ctx context.Context, c NoticeCategoryWrite, actorID uuid.UUID) (uuid.UUID, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, c NoticeCategoryWrite, actorID uuid.UUID) error
	SetCategoryStatus(ctx context.Context, id uuid.UUID, st models.Status, actorID uuid.UUID) error

	// CheckTarget verifies a rule's references exist and fills a section
	// rule's class and year from the section (ErrNoticeTargetInvalid otherwise).
	CheckTarget(ctx context.Context, t *TargetSpec) error
	Notices(ctx context.Context, f NoticeFilter) ([]models.SchoolNotice, int, error)
	Notice(ctx context.Context, id uuid.UUID) (*models.SchoolNotice, error)
	CreateNotice(ctx context.Context, w NoticeWrite, actorID uuid.UUID) (uuid.UUID, error)
	// UpdateNotice replaces a DRAFT's content and audience (version check).
	UpdateNotice(ctx context.Context, id uuid.UUID, version int, w NoticeWrite, actorID uuid.UUID) error
	// DeleteNotice removes a DRAFT (nothing was ever delivered).
	DeleteNotice(ctx context.Context, id uuid.UUID) (*models.SchoolNotice, error)
	// Audience resolves the rules to active accounts now (preview).
	Audience(ctx context.Context, targets []TargetSpec) (*AudienceCount, error)
	// Schedule moves a draft to scheduled for publishAt (in the future).
	Schedule(ctx context.Context, id uuid.UUID, version int, publishAt time.Time, actorID uuid.UUID) error
	// Publish delivers a draft (now) or a DUE scheduled notice in one
	// transaction: one notification per resolved account, then published.
	// It returns how many accounts were notified. Repeating it is a no-op
	// error (ErrNoticeWrongStatus), never a second delivery.
	Publish(ctx context.Context, id uuid.UUID, fromStatus models.NoticeStatus, now time.Time, actorID *uuid.UUID) (int, error)
	Cancel(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error
	Archive(ctx context.Context, id uuid.UUID, actorID uuid.UUID) error
	// DueNotices lists scheduled notices whose time has come.
	DueNotices(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	Stats(ctx context.Context) (*models.NoticeStats, error)
	Recipients(ctx context.Context, noticeID uuid.UUID, f RecipientFilter) ([]models.NoticeRecipient, int, error)
	Delivery(ctx context.Context, noticeID uuid.UUID) (*DeliverySummary, error)
	History(ctx context.Context, noticeID uuid.UUID) ([]models.ActivityItem, error)
	RecentPublished(ctx context.Context, now time.Time, limit int) ([]models.SchoolNotice, error)

	UserNotices(ctx context.Context, userID uuid.UUID, now time.Time, f UserNoticeFilter) ([]UserNotice, int, error)
	UserNotice(ctx context.Context, userID, noticeID uuid.UUID, now time.Time) (*UserNotice, error)

	Notifications(ctx context.Context, userID uuid.UUID, f NotificationFilter) ([]models.Notification, int, error)
	Notification(ctx context.Context, userID, id uuid.UUID) (*models.Notification, error)
	UnreadCount(ctx context.Context, userID uuid.UUID) (int, error)
	// SetRead marks one of the user's own notifications (ErrNotFound otherwise).
	SetRead(ctx context.Context, userID, id uuid.UUID, read bool) (*models.Notification, error)
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int, error)
	// MarkNoticeRead marks the user's notification of a notice read (if any).
	MarkNoticeRead(ctx context.Context, userID, noticeID uuid.UUID) error
	// NotifyEvent creates an event notification for every account the
	// targets resolve to, at most once per account and event key.
	NotifyEvent(ctx context.Context, targets []TargetSpec, n EventNotification) (int, error)
}
