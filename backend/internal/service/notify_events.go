package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// EventNotifier turns backend events into in-app notifications (Feature 19).
// It is called after the event's own operation has succeeded; every
// notification carries an event key, so repeating an event never notifies
// an account twice. Only in-app notifications exist — no email, SMS or push.
type EventNotifier interface {
	Notify(ctx context.Context, targets []repository.TargetSpec, n repository.EventNotification)
}

// notifierHolder lets a service send event notifications when one is set.
type notifierHolder struct{ notifier EventNotifier }

// SetNotifier connects the service to the notification service.
func (h *notifierHolder) SetNotifier(n EventNotifier) { h.notifier = n }

func (h *notifierHolder) notify(ctx context.Context, targets []repository.TargetSpec, n repository.EventNotification) {
	if h.notifier != nil && len(targets) > 0 {
		h.notifier.Notify(ctx, targets, n)
	}
}

// classAudience is everyone of a class in a year: its enrolled students
// (with accounts), their guardians and its teachers.
func classAudience(yearID uuid.UUID, classes []uuid.UUID) []repository.TargetSpec {
	out := []repository.TargetSpec{}
	for i := range classes {
		y, c := yearID, classes[i]
		out = append(out, repository.TargetSpec{Type: models.TargetClass, YearID: &y, ClassID: &c, Students: true, Guardians: true, Teachers: true})
	}
	return out
}

// studentAudience is some students (with accounts) and their guardians.
func studentAudience(ids ...uuid.UUID) []repository.TargetSpec {
	if len(ids) == 0 {
		return nil
	}
	return []repository.TargetSpec{{StudentIDs: ids, Students: true, Guardians: true}}
}

func examClassIDs(classes []models.ExamClass) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(classes))
	for _, c := range classes {
		out = append(out, c.Class.ID)
	}
	return out
}

func (s *ExaminationService) notifyExam(ctx context.Context, x *models.Examination, classes []models.ExamClass, cancelled bool, reason *string) {
	id := x.ID
	n := repository.EventNotification{Type: models.NotifyExamination, Priority: models.PriorityNormal, EntityType: "examination", EntityID: &id,
		Title:    "Examination timetable published: " + x.Name,
		Message:  fmt.Sprintf("%s – %s. The timetable is available in your portal.", humanDay(parseDate(x.StartDate)), humanDay(parseDate(x.EndDate))),
		EventKey: "exam_published:" + id.String()}
	if cancelled {
		n.Title, n.Priority, n.EventKey = "Examination cancelled: "+x.Name, models.PriorityHigh, "exam_cancelled:"+id.String()
		n.Message = "This examination has been cancelled."
		if reason != nil && *reason != "" {
			n.Message += " Reason: " + *reason
		}
	}
	s.notify(ctx, classAudience(x.AcademicYear.ID, examClassIDs(classes)), n)
}

func (s *ResultService) notifyResults(ctx context.Context, st *ResultStatus) {
	rc, err := s.repo.ExamContext(ctx, st.Examination.ID)
	if err != nil {
		return
	}
	ids := []uuid.UUID{}
	for _, r := range rc.Results {
		if r.PublishedAt != nil {
			ids = append(ids, r.Student.ID)
		}
	}
	id := st.Examination.ID
	title := "Results published: " + st.Examination.Name
	if st.Run.Publications > 1 {
		title = "Corrected results published: " + st.Examination.Name
	}
	// One notification per publication (a correction is published again).
	s.notify(ctx, studentAudience(ids...), repository.EventNotification{Type: models.NotifyExaminationResult, Priority: models.PriorityHigh,
		EntityType: "examination", EntityID: &id, Title: title, Message: "The result and report card are now available in your portal.",
		EventKey: fmt.Sprintf("results_published:%s:%d", id, st.Run.Publications)})
}

func (s *RoutineService) notifyRoutine(ctx context.Context, rt *models.ClassRoutine) {
	y, c, sec, id := rt.AcademicYear.ID, rt.Class.ID, rt.Section.ID, rt.ID
	stamp := int64(0)
	if rt.PublishedAt != nil {
		stamp = rt.PublishedAt.Unix()
	}
	s.notify(ctx, []repository.TargetSpec{{Type: models.TargetSection, YearID: &y, ClassID: &c, SectionID: &sec, Students: true, Guardians: true, Teachers: true}},
		repository.EventNotification{Type: models.NotifyClassRoutine, Priority: models.PriorityNormal, EntityType: "class_routine", EntityID: &id,
			Title:    fmt.Sprintf("Class routine published: %s – Section %s", rt.Class.Name, rt.Section.Name),
			Message:  "The weekly class routine for " + rt.AcademicYear.Name + " is now available in your portal.",
			EventKey: fmt.Sprintf("routine_published:%s:%d", id, stamp)})
}

func (s *FinanceService) notifyInvoices(ctx context.Context, res *GenerationResult) {
	if res == nil || !res.Created {
		return
	}
	for _, row := range res.Rows {
		if row.Status != "created" || row.InvoiceID == nil || row.Student == nil {
			continue
		}
		id := *row.InvoiceID
		msg := "Invoice " + row.InvoiceNumber
		if row.DueDate != "" {
			msg += " · due " + humanDay(parseDate(row.DueDate))
		}
		s.notify(ctx, studentAudience(row.Student.ID), repository.EventNotification{Type: models.NotifyFeeInvoice, Priority: models.PriorityNormal,
			EntityType: "invoice", EntityID: &id, Title: "New fee invoice: " + res.PeriodLabel, Message: msg + ". Fees are paid at the school office.",
			EventKey: "invoice_issued:" + id.String()})
	}
}

func (s *FinanceService) notifyPayment(ctx context.Context, p *models.Payment) {
	id := p.ID
	title := "Payment received: BDT " + p.Amount.String()
	if p.Status == models.PaymentPendingClearance {
		title = "Cheque received: BDT " + p.Amount.String()
	}
	s.notify(ctx, studentAudience(p.Student.ID), repository.EventNotification{Type: models.NotifyPayment, Priority: models.PriorityNormal,
		EntityType: "payment", EntityID: &id, Title: title, Message: fmt.Sprintf("Receipt %s · %s. The receipt is available in your portal.", p.ReceiptNumber, p.Method.Label()),
		EventKey: "payment_recorded:" + id.String()})
}
