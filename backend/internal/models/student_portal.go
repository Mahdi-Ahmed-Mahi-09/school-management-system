package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Feature 17: Student Portal.

// StudentAccountRef summarises the login account linked to a student record.
type StudentAccountRef struct {
	ID          uuid.UUID  `json:"id"`
	FullName    string     `json:"full_name"`
	Username    string     `json:"username"`
	Email       string     `json:"email"`
	Role        Role       `json:"role"`
	Status      Status     `json:"status"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

// StudentAccountLink is a student record's link to its login account.
// Account is nil when the record has no linked account.
type StudentAccountLink struct {
	Student          StudentRef         `json:"student"`
	Account          *StudentAccountRef `json:"account"`
	LinkedAt         *time.Time         `json:"linked_at"`
	LinkedBy         *ActorRef          `json:"linked_by"`
	VerificationNote *string            `json:"verification_note"`
}

// MyPhotoURL is the student portal's own photo URL (cache-busted), or nil.
func MyPhotoURL(updated *time.Time) *string {
	if updated == nil {
		return nil
	}
	u := fmt.Sprintf("/api/v1/student/photo?v=%d", updated.UnixMilli())
	return &u
}

// Activity log actions.
const (
	ActivityStudentAccountLinked   = "student.account_linked"
	ActivityStudentAccountUnlinked = "student.account_unlinked"
	ActivityStudentContactUpdated  = "student.contact_self_updated"
	ActivityStudentPhotoSelfSet    = "student.photo_self_updated"
)
