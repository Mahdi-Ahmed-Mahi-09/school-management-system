package router

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// emptyInbox is a notice repository where nobody has notifications or
// notices; only the calls the router tests reach are implemented.
type emptyInbox struct{ repository.NoticeRepository }

func (emptyInbox) DueNotices(context.Context, time.Time, int) ([]uuid.UUID, error) { return nil, nil }
func (emptyInbox) UnreadCount(context.Context, uuid.UUID) (int, error)             { return 0, nil }
func (emptyInbox) Notifications(context.Context, uuid.UUID, repository.NotificationFilter) ([]models.Notification, int, error) {
	return []models.Notification{}, 0, nil
}
func (emptyInbox) Notification(context.Context, uuid.UUID, uuid.UUID) (*models.Notification, error) {
	return nil, repository.ErrNotFound
}
func (emptyInbox) SetRead(context.Context, uuid.UUID, uuid.UUID, bool) (*models.Notification, error) {
	return nil, repository.ErrNotFound
}
func (emptyInbox) MarkAllRead(context.Context, uuid.UUID) (int, error) { return 0, nil }
func (emptyInbox) UserNotices(context.Context, uuid.UUID, time.Time, repository.UserNoticeFilter) ([]repository.UserNotice, int, error) {
	return []repository.UserNotice{}, 0, nil
}
func (emptyInbox) UserNotice(context.Context, uuid.UUID, uuid.UUID, time.Time) (*repository.UserNotice, error) {
	return nil, repository.ErrNotFound
}
func (emptyInbox) Notice(context.Context, uuid.UUID) (*models.SchoolNotice, error) {
	return nil, repository.ErrNotFound
}
func (emptyInbox) CheckTarget(context.Context, *repository.TargetSpec) error {
	return repository.ErrNoticeTargetInvalid
}
