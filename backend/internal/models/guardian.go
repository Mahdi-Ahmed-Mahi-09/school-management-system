package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Feature 16: Guardian Portal.

// GuardianRelationship is how a guardian is related to a student.
type GuardianRelationship string

const (
	RelationFather        GuardianRelationship = "father"
	RelationMother        GuardianRelationship = "mother"
	RelationLegalGuardian GuardianRelationship = "legal_guardian"
	RelationOther         GuardianRelationship = "other"
)

// GuardianRelationships lists the relationships in display order.
var GuardianRelationships = []GuardianRelationship{RelationFather, RelationMother, RelationLegalGuardian, RelationOther}

// ParseGuardianRelationship parses a relationship case-insensitively.
func ParseGuardianRelationship(s string) (GuardianRelationship, bool) {
	r := GuardianRelationship(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range GuardianRelationships {
		if v == r {
			return r, true
		}
	}
	return "", false
}

// Label is the human-readable relationship.
func (r GuardianRelationship) Label() string {
	switch r {
	case RelationFather:
		return "Father"
	case RelationMother:
		return "Mother"
	case RelationLegalGuardian:
		return "Legal guardian"
	}
	return "Other"
}

// GuardianAccountRef summarises a guardian user account.
type GuardianAccountRef struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
	Phone    *string   `json:"phone"`
	Status   Status    `json:"status"`
}

// GuardianLink is a guardian account's verified link to a student.
type GuardianLink struct {
	ID                 uuid.UUID            `json:"id"`
	Guardian           GuardianAccountRef   `json:"guardian"`
	Student            StudentRef           `json:"student"`
	Relationship       GuardianRelationship `json:"relationship"`
	RelationshipNote   *string              `json:"relationship_note"`
	IsPrimary          bool                 `json:"is_primary"`
	Status             Status               `json:"status"`
	VerificationNote   string               `json:"verification_note"`
	LinkedBy           *ActorRef            `json:"linked_by"`
	LinkedAt           time.Time            `json:"linked_at"`
	DeactivatedBy      *ActorRef            `json:"deactivated_by"`
	DeactivatedAt      *time.Time           `json:"deactivated_at"`
	DeactivationReason *string              `json:"deactivation_reason"`
	Version            int                  `json:"version"`
	UpdatedAt          time.Time            `json:"updated_at"`
}

// ChildEnrollment is a child's enrollment as a guardian sees it.
type ChildEnrollment struct {
	ID           uuid.UUID        `json:"id"`
	AcademicYear YearRef          `json:"academic_year"`
	Class        ClassRef         `json:"class"`
	Section      SectionRef       `json:"section"`
	RollNumber   int              `json:"roll_number"`
	Status       EnrollmentStatus `json:"status"`
	Date         string           `json:"enrollment_date"`
	IsCurrent    bool             `json:"is_current_year"`
}

// Child is a student linked to the signed-in guardian, with only what the
// guardian needs (no other guardian's or emergency contact's details).
type Child struct {
	ID              uuid.UUID            `json:"id"`
	AdmissionNumber string               `json:"admission_number"`
	FullName        string               `json:"full_name"`
	Status          Status               `json:"status"`
	PhotoURL        *string              `json:"photo_url"` // the guardian-scoped photo endpoint
	Relationship    GuardianRelationship `json:"relationship"`
	IsPrimary       bool                 `json:"is_primary"`
	Enrollment      *ChildEnrollment     `json:"enrollment"` // latest (current year when enrolled in it)
}

// ChildPhotoURL is the guardian-scoped photo URL (cache-busted), or nil.
func ChildPhotoURL(studentID uuid.UUID, updated *time.Time) *string {
	if updated == nil {
		return nil
	}
	u := fmt.Sprintf("/api/v1/guardian/children/%s/photo?v=%d", studentID, updated.UnixMilli())
	return &u
}

// ChildProfile is a child's read-only profile.
type ChildProfile struct {
	Child
	DateOfBirth   string            `json:"date_of_birth"`
	Gender        Gender            `json:"gender"`
	BloodGroup    *string           `json:"blood_group"`
	Phone         *string           `json:"phone"`
	Email         *string           `json:"email"`
	Address       string            `json:"address"`
	AdmissionDate string            `json:"admission_date"`
	LinkedAt      time.Time         `json:"linked_at"`
	Enrollments   []ChildEnrollment `json:"enrollments"`
}

// Activity log actions.
const (
	ActivityGuardianLinked       = "guardian.linked"
	ActivityGuardianLinkUpdated  = "guardian.link_updated"
	ActivityGuardianUnlinked     = "guardian.unlinked"
	ActivityGuardianProfileSaved = "guardian.profile_updated"
)
