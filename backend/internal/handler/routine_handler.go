package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// RoutineHandler serves class routine endpoints.
type RoutineHandler struct {
	routines *service.RoutineService
}

// NewRoutineHandler creates a RoutineHandler.
func NewRoutineHandler(routines *service.RoutineService) *RoutineHandler {
	return &RoutineHandler{routines: routines}
}

func (h *RoutineHandler) id(c *gin.Context, notFound string) (uuid.UUID, bool) {
	id, err := idParam(c, notFound)
	if err != nil {
		response.Error(c, err)
		return uuid.Nil, false
	}
	return id, true
}

func (h *RoutineHandler) routineID(c *gin.Context) (uuid.UUID, bool) {
	return h.id(c, "Class routine not found.")
}

func scheduleInput(c *gin.Context) service.RoutineScheduleInput {
	return service.RoutineScheduleInput{AcademicYearID: c.Query("academic_year_id"), Day: c.Query("day"),
		ClassID: c.Query("class_id"), SectionID: c.Query("section_id"), Status: c.Query("status")}
}

// List handles GET /routines.
func (h *RoutineHandler) List(c *gin.Context) {
	errs := validation.Errors{}
	in := service.ListRoutinesInput{
		AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"), SectionID: c.Query("section_id"),
		Status: c.Query("status"), Search: c.Query("search"),
		Page: queryInt(c, errs, "page"), PageSize: queryInt(c, errs, "page_size"),
	}
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	res, err := h.routines.List(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Routines, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Stats handles GET /routines/statistics.
func (h *RoutineHandler) Stats(c *gin.Context) {
	v, err := h.routines.Stats(c.Request.Context(), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// Daily handles GET /routines/daily.
func (h *RoutineHandler) Daily(c *gin.Context) {
	v, err := h.routines.Daily(c.Request.Context(), scheduleInput(c))
	reply(c, v, err, false)
}

// Get handles GET /routines/:id.
func (h *RoutineHandler) Get(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		v, err := h.routines.Get(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// Entries handles GET /routines/:id/entries.
func (h *RoutineHandler) Entries(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		v, err := h.routines.Entries(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// PublishCheck handles GET /routines/:id/publish-check.
func (h *RoutineHandler) PublishCheck(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		v, err := h.routines.PublishCheck(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// History handles GET /routines/:id/history.
func (h *RoutineHandler) History(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		v, err := h.routines.History(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// Create handles POST /routines.
func (h *RoutineHandler) Create(c *gin.Context) {
	var in service.RoutineInput
	if err := bindJSON(c, &in); err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.routines.Create(c.Request.Context(), middleware.CurrentUser(c), in)
	reply(c, v, err, true)
}

// Update handles PUT /routines/:id.
func (h *RoutineHandler) Update(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		var in service.RoutineInput
		if err := bindJSON(c, &in); err != nil {
			response.Error(c, err)
			return
		}
		v, err := h.routines.Update(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	}
}

// Delete handles DELETE /routines/:id.
func (h *RoutineHandler) Delete(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		v, err := h.routines.Delete(c.Request.Context(), middleware.CurrentUser(c), id)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, gin.H{"id": v.ID, "message": "Draft routine deleted."})
	}
}

// AddEntry handles POST /routines/:id/entries.
func (h *RoutineHandler) AddEntry(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		var in service.EntryInput
		if err := bindJSON(c, &in); err != nil {
			response.Error(c, err)
			return
		}
		v, err := h.routines.AddEntry(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, true)
	}
}

// AddEntries handles POST /routines/:id/entries/bulk.
func (h *RoutineHandler) AddEntries(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		var in service.BulkEntriesInput
		if err := bindJSON(c, &in); err != nil {
			response.Error(c, err)
			return
		}
		v, err := h.routines.AddEntries(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, true)
	}
}

// UpdateEntry handles PUT /routine-entries/:id.
func (h *RoutineHandler) UpdateEntry(c *gin.Context) {
	if id, ok := h.id(c, "Routine period not found."); ok {
		var in service.EntryInput
		if err := bindJSON(c, &in); err != nil {
			response.Error(c, err)
			return
		}
		v, err := h.routines.UpdateEntry(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	}
}

// DeleteEntry handles DELETE /routine-entries/:id (?reason= for published routines).
func (h *RoutineHandler) DeleteEntry(c *gin.Context) {
	if id, ok := h.id(c, "Routine period not found."); ok {
		v, err := h.routines.DeleteEntry(c.Request.Context(), middleware.CurrentUser(c), id, c.Query("reason"))
		reply(c, v, err, false)
	}
}

// Copy handles POST /routines/:id/copy.
func (h *RoutineHandler) Copy(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		var in service.CopyRoutineInput
		if err := bindJSON(c, &in); err != nil {
			response.Error(c, err)
			return
		}
		v, err := h.routines.Copy(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, !in.DryRun && err == nil)
	}
}

// Publish handles POST /routines/:id/publish.
func (h *RoutineHandler) Publish(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		v, err := h.routines.Publish(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// Archive handles PATCH /routines/:id/archive.
func (h *RoutineHandler) Archive(c *gin.Context) {
	if id, ok := h.routineID(c); ok {
		var in service.RoutineStatusInput
		if c.Request.ContentLength != 0 {
			if err := bindJSON(c, &in); err != nil {
				response.Error(c, err)
				return
			}
		}
		v, err := h.routines.Archive(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	}
}

// SectionRoutine handles GET /sections/:id/routine.
func (h *RoutineHandler) SectionRoutine(c *gin.Context) {
	if id, ok := h.id(c, "Section not found."); ok {
		v, err := h.routines.SectionRoutine(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// TeacherRoutine handles GET /teachers/:id/routine.
func (h *RoutineHandler) TeacherRoutine(c *gin.Context) {
	if id, ok := h.id(c, "Teacher not found."); ok {
		v, err := h.routines.TeacherRoutine(c.Request.Context(), id, scheduleInput(c))
		reply(c, v, err, false)
	}
}

// MyRoutine handles GET /my-routine (the signed-in teacher's published schedule).
func (h *RoutineHandler) MyRoutine(c *gin.Context) {
	v, err := h.routines.MyRoutine(c.Request.Context(), middleware.CurrentUser(c), c.Query("academic_year_id"))
	reply(c, v, err, false)
}
