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

// FeeHandler serves fee category and fee structure endpoints.
type FeeHandler struct {
	fees *service.FeeService
}

// NewFeeHandler creates a FeeHandler.
func NewFeeHandler(fees *service.FeeService) *FeeHandler {
	return &FeeHandler{fees: fees}
}

func (h *FeeHandler) id(c *gin.Context, notFound string) (uuid.UUID, bool) {
	id, err := idParam(c, notFound)
	if err != nil {
		response.Error(c, err)
		return uuid.Nil, false
	}
	return id, true
}

const (
	categoryNotFound  = "Fee category not found."
	structureNotFound = "Fee structure not found."
	itemNotFound      = "Fee item not found."
)

// withBody binds a JSON body then runs fn.
func withBody[T any](c *gin.Context, fn func(in T)) {
	var in T
	if err := bindJSON(c, &in); err != nil {
		response.Error(c, err)
		return
	}
	fn(in)
}

// ---- categories ----

// Categories handles GET /fee-categories.
func (h *FeeHandler) Categories(c *gin.Context) {
	errs := validation.Errors{}
	in := service.ListFeeCategoriesInput{Search: c.Query("search"), Status: c.Query("status"), Type: c.Query("category_type"),
		Page: queryInt(c, errs, "page"), PageSize: queryInt(c, errs, "page_size")}
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	items, total, page, size, err := h.fees.Categories(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, items, response.NewPagination(page, size, total))
}

// Category handles GET /fee-categories/:id.
func (h *FeeHandler) Category(c *gin.Context) {
	if id, ok := h.id(c, categoryNotFound); ok {
		v, err := h.fees.Category(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// CreateCategory handles POST /fee-categories.
func (h *FeeHandler) CreateCategory(c *gin.Context) {
	withBody(c, func(in service.FeeCategoryInput) {
		v, err := h.fees.CreateCategory(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateCategory handles PUT /fee-categories/:id.
func (h *FeeHandler) UpdateCategory(c *gin.Context) {
	if id, ok := h.id(c, categoryNotFound); ok {
		withBody(c, func(in service.FeeCategoryInput) {
			v, err := h.fees.UpdateCategory(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// SetCategoryStatus handles PATCH /fee-categories/:id/status.
func (h *FeeHandler) SetCategoryStatus(c *gin.Context) {
	if id, ok := h.id(c, categoryNotFound); ok {
		withBody(c, func(in service.FeeCategoryStatusInput) {
			v, err := h.fees.SetCategoryStatus(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// DeleteCategory handles DELETE /fee-categories/:id.
func (h *FeeHandler) DeleteCategory(c *gin.Context) {
	if id, ok := h.id(c, categoryNotFound); ok {
		v, err := h.fees.DeleteCategory(c.Request.Context(), middleware.CurrentUser(c), id)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, gin.H{"id": v.ID, "message": "Fee category deleted."})
	}
}

// ---- structures ----

// Structures handles GET /fee-structures.
func (h *FeeHandler) Structures(c *gin.Context) {
	errs := validation.Errors{}
	in := service.ListFeeStructuresInput{
		AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"), SectionID: c.Query("section_id"), Scope: c.Query("scope"),
		Status: c.Query("status"), CategoryID: c.Query("category_id"), Frequency: c.Query("billing_frequency"), Search: c.Query("search"),
		Page: queryInt(c, errs, "page"), PageSize: queryInt(c, errs, "page_size"),
	}
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	items, total, page, size, err := h.fees.Structures(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, items, response.NewPagination(page, size, total))
}

// Stats handles GET /fee-structures/statistics.
func (h *FeeHandler) Stats(c *gin.Context) {
	v, err := h.fees.Stats(c.Request.Context(), c.Query("academic_year_id"))
	reply(c, v, err, false)
}

// Applicable handles GET /fee-structures/applicable?section_id=|enrollment_id=.
func (h *FeeHandler) Applicable(c *gin.Context) {
	v, err := h.fees.Applicable(c.Request.Context(), c.Query("section_id"), c.Query("enrollment_id"))
	reply(c, v, err, false)
}

// EnrollmentFee handles GET /enrollments/:id/fee-structure.
func (h *FeeHandler) EnrollmentFee(c *gin.Context) {
	v, err := h.fees.Applicable(c.Request.Context(), "", c.Param("id"))
	reply(c, v, err, false)
}

// Structure handles GET /fee-structures/:id (also /preview).
func (h *FeeHandler) Structure(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.Structure(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// Items handles GET /fee-structures/:id/items.
func (h *FeeHandler) Items(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.Structure(c.Request.Context(), id)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, v.Items)
	}
}

// PublishCheck handles GET /fee-structures/:id/publish-check.
func (h *FeeHandler) PublishCheck(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.PublishCheck(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// History handles GET /fee-structures/:id/history.
func (h *FeeHandler) History(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.History(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// CreateStructure handles POST /fee-structures.
func (h *FeeHandler) CreateStructure(c *gin.Context) {
	withBody(c, func(in service.FeeStructureInput) {
		v, err := h.fees.CreateStructure(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateStructure handles PUT /fee-structures/:id.
func (h *FeeHandler) UpdateStructure(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		withBody(c, func(in service.FeeStructureInput) {
			v, err := h.fees.UpdateStructure(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// DeleteStructure handles DELETE /fee-structures/:id.
func (h *FeeHandler) DeleteStructure(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.DeleteStructure(c.Request.Context(), middleware.CurrentUser(c), id)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, gin.H{"id": v.ID, "message": "Draft fee structure deleted."})
	}
}

// AddItems handles POST /fee-structures/:id/items.
func (h *FeeHandler) AddItems(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		withBody(c, func(in service.FeeItemsInput) {
			v, err := h.fees.AddItems(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, true)
		})
	}
}

// ReorderItems handles PUT /fee-structures/:id/items/order.
func (h *FeeHandler) ReorderItems(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		withBody(c, func(in service.FeeOrderInput) {
			v, err := h.fees.ReorderItems(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// UpdateItem handles PUT /fee-structure-items/:id.
func (h *FeeHandler) UpdateItem(c *gin.Context) {
	if id, ok := h.id(c, itemNotFound); ok {
		withBody(c, func(in service.FeeItemInput) {
			v, err := h.fees.UpdateItem(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// DeleteItem handles DELETE /fee-structure-items/:id.
func (h *FeeHandler) DeleteItem(c *gin.Context) {
	if id, ok := h.id(c, itemNotFound); ok {
		v, err := h.fees.DeleteItem(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// Installments handles GET /fee-structure-items/:id/installments.
func (h *FeeHandler) Installments(c *gin.Context) {
	if id, ok := h.id(c, itemNotFound); ok {
		v, err := h.fees.Installments(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// SetInstallments handles PUT /fee-structure-items/:id/installments.
func (h *FeeHandler) SetInstallments(c *gin.Context) {
	if id, ok := h.id(c, itemNotFound); ok {
		withBody(c, func(in service.FeePlanInput) {
			v, err := h.fees.SetInstallments(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// ClearInstallments handles DELETE /fee-structure-items/:id/installments.
func (h *FeeHandler) ClearInstallments(c *gin.Context) {
	if id, ok := h.id(c, itemNotFound); ok {
		v, err := h.fees.ClearInstallments(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// Publish handles POST /fee-structures/:id/publish.
func (h *FeeHandler) Publish(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.Publish(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// Archive handles POST /fee-structures/:id/archive (optional {reason}).
func (h *FeeHandler) Archive(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		var in service.FeeStatusInput
		if c.Request.ContentLength != 0 {
			if err := bindJSON(c, &in); err != nil {
				response.Error(c, err)
				return
			}
		}
		v, err := h.fees.Archive(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	}
}

// Revise handles POST /fee-structures/:id/revisions.
func (h *FeeHandler) Revise(c *gin.Context) {
	if id, ok := h.id(c, structureNotFound); ok {
		v, err := h.fees.Revise(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, true)
	}
}
