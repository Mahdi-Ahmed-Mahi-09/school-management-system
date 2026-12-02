package models

import (
	"time"

	"github.com/google/uuid"
)

// Feature 19: Notice & Notification Management (in-app only).

// NoticePriority orders notices and notifications.
type NoticePriority string

const (
	PriorityLow    NoticePriority = "low"
	PriorityNormal NoticePriority = "normal"
	PriorityHigh   NoticePriority = "high"
	PriorityUrgent NoticePriority = "urgent"
)

// NoticePriorities lists the priorities, lowest first.
var NoticePriorities = []NoticePriority{PriorityLow, PriorityNormal, PriorityHigh, PriorityUrgent}

// IsValid reports whether p is a known priority.
func (p NoticePriority) IsValid() bool {
	for _, v := range NoticePriorities {
		if p == v {
			return true
		}
	}
	return false
}

// NoticeStatus is where a notice is in its lifecycle:
// draft → scheduled → published → archived, and scheduled → cancelled.
type NoticeStatus string

const (
	NoticeDraft     NoticeStatus = "draft"
	NoticeScheduled NoticeStatus = "scheduled"
	NoticePublished NoticeStatus = "published"
	NoticeArchived  NoticeStatus = "archived"
	NoticeCancelled NoticeStatus = "cancelled"
)

// NoticeStatuses lists the statuses in lifecycle order.
var NoticeStatuses = []NoticeStatus{NoticeDraft, NoticeScheduled, NoticePublished, NoticeArchived, NoticeCancelled}

// IsValid reports whether s is a known status.
func (s NoticeStatus) IsValid() bool {
	for _, v := range NoticeStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// NoticeCategory groups notices.
type NoticeCategory struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Description *string   `json:"description"`
	Status      Status    `json:"status"`
	Notices     int       `json:"notice_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// NoticeCategoryRef summarises a category.
type NoticeCategoryRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Code string    `json:"code"`
}

// NoticeTargetType is the kind of an audience rule.
type NoticeTargetType string

const (
	TargetAllUsers     NoticeTargetType = "all_users"
	TargetRole         NoticeTargetType = "role"
	TargetAcademicYear NoticeTargetType = "academic_year"
	TargetClass        NoticeTargetType = "class"
	TargetSection      NoticeTargetType = "section"
	TargetUser         NoticeTargetType = "user"
)

// NoticeTarget is one audience rule. Academic year, class and section rules
// say which members of the group: students (with a linked account), their
// guardians (active guardian links) and/or the teachers assigned there.
type NoticeTarget struct {
	ID               uuid.UUID        `json:"id"`
	Type             NoticeTargetType `json:"target_type"`
	Role             *Role            `json:"role,omitempty"`
	AcademicYear     *NamedRef        `json:"academic_year,omitempty"`
	Class            *NamedRef        `json:"class,omitempty"`
	Section          *NamedRef        `json:"section,omitempty"`
	User             *NoticeUserRef   `json:"user,omitempty"`
	IncludeStudents  bool             `json:"include_students"`
	IncludeGuardians bool             `json:"include_guardians"`
	IncludeTeachers  bool             `json:"include_teachers"`
}

// NoticeUserRef is an individually targeted account (no contact details).
type NoticeUserRef struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
	Username string    `json:"username"`
	Role     Role      `json:"role"`
}

// SchoolNotice is an official school notice (the dashboard's Notice is its summary).
type SchoolNotice struct {
	ID             uuid.UUID         `json:"id"`
	Title          string            `json:"title"`
	Body           string            `json:"body"`
	Category       NoticeCategoryRef `json:"category"`
	Priority       NoticePriority    `json:"priority"`
	Status         NoticeStatus      `json:"status"`
	PublishAt      *time.Time        `json:"publish_at"`
	ExpiresAt      *time.Time        `json:"expires_at"`
	PublishedAt    *time.Time        `json:"published_at"`
	PublishedBy    *ActorRef         `json:"published_by"`
	ArchivedAt     *time.Time        `json:"archived_at"`
	CancelledAt    *time.Time        `json:"cancelled_at"`
	CancelReason   *string           `json:"cancel_reason"`
	RecipientCount int               `json:"recipient_count"`
	ReadCount      int               `json:"read_count"`
	Targets        []NoticeTarget    `json:"targets"`
	Version        int               `json:"version"`
	CreatedBy      *ActorRef         `json:"created_by"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// NoticeStats counts notices and deliveries for the management dashboard.
type NoticeStats struct {
	Total         int `json:"total"`
	Draft         int `json:"draft"`
	Scheduled     int `json:"scheduled"`
	Published     int `json:"published"`
	Archived      int `json:"archived"`
	Cancelled     int `json:"cancelled"`
	Urgent        int `json:"urgent_active"`
	Recipients    int `json:"recipients"`     // notice notifications created
	UnreadNotices int `json:"unread_notices"` // of those, unread
	Unread        int `json:"unread"`         // every unread notification
}

// NotificationType is what a notification is about.
type NotificationType string

const (
	NotifyNotice            NotificationType = "notice"
	NotifyExamination       NotificationType = "examination"
	NotifyExaminationResult NotificationType = "examination_result"
	NotifyClassRoutine      NotificationType = "class_routine"
	NotifyAttendance        NotificationType = "attendance"
	NotifyFeeInvoice        NotificationType = "fee_invoice"
	NotifyPayment           NotificationType = "payment"
	NotifyGeneral           NotificationType = "general"
)

// NotificationTypes lists the notification types.
var NotificationTypes = []NotificationType{NotifyNotice, NotifyExamination, NotifyExaminationResult, NotifyClassRoutine, NotifyAttendance,
	NotifyFeeInvoice, NotifyPayment, NotifyGeneral}

// IsValid reports whether t is a known type.
func (t NotificationType) IsValid() bool {
	for _, v := range NotificationTypes {
		if t == v {
			return true
		}
	}
	return false
}

// Notification is one item of a user's in-app inbox.
type Notification struct {
	ID         uuid.UUID        `json:"id"`
	UserID     uuid.UUID        `json:"-"`
	NoticeID   *uuid.UUID       `json:"notice_id"`
	Type       NotificationType `json:"type"`
	Title      string           `json:"title"`
	Message    string           `json:"message"`
	Priority   NoticePriority   `json:"priority"`
	EntityType *string          `json:"entity_type"`
	EntityID   *uuid.UUID       `json:"entity_id"`
	Link       *string          `json:"link"`
	IsRead     bool             `json:"is_read"`
	ReadAt     *time.Time       `json:"read_at"`
	CreatedAt  time.Time        `json:"created_at"`
}

// NoticeRecipient is one account a notice was delivered to (in-app),
// without contact details.
type NoticeRecipient struct {
	UserID      uuid.UUID  `json:"user_id"`
	FullName    string     `json:"full_name"`
	Username    string     `json:"username"`
	Role        Role       `json:"role"`
	IsRead      bool       `json:"is_read"`
	ReadAt      *time.Time `json:"read_at"`
	DeliveredAt time.Time  `json:"delivered_at"`
}

// Activity log actions.
const (
	ActivityNoticeCategoryCreated = "notice_category.created"
	ActivityNoticeCategoryUpdated = "notice_category.updated"
	ActivityNoticeCreated         = "notice.created"
	ActivityNoticeUpdated         = "notice.updated"
	ActivityNoticeDeleted         = "notice.deleted"
	ActivityNoticeScheduled       = "notice.scheduled"
	ActivityNoticePublished       = "notice.published"
	ActivityNoticeCancelled       = "notice.cancelled"
	ActivityNoticeArchived        = "notice.archived"
)
