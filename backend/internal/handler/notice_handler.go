package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
)

// NoticeHandler serves notice management (administrators), every user's
// notice board and their personal in-app notification inbox. Users are
// always the signed-in account; no route takes a recipient id.
type NoticeHandler struct {
	s *service.NoticeService
}

// NewNoticeHandler creates a NoticeHandler.
func NewNoticeHandler(s *service.NoticeService) *NoticeHandler {
	return &NoticeHandler{s: s}
}

// userNoticesInput reads ?history=true&category_id=&search=&page=&page_size=.
func userNoticesInput(c *gin.Context) (service.UserNoticesInput, bool) {
	page, size, ok := pagedQuery(c)
	return service.UserNoticesInput{History: c.Query("history") == "true", CategoryID: c.Query("category_id"), Search: c.Query("search"), Page: page, PageSize: size}, ok
}

func replyNoticeList(c *gin.Context, res *service.UserNoticeList, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Notices, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// ---- categories ----

// Categories handles GET /notice-categories (status, search).
func (h *NoticeHandler) Categories(c *gin.Context) {
	v, err := h.s.Categories(c.Request.Context(), c.Query("status"), c.Query("search"))
	reply(c, v, err, false)
}

// Category handles GET /notice-categories/:id.
func (h *NoticeHandler) Category(c *gin.Context) {
	id, err := idParam(c, "Notice category not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.Category(c.Request.Context(), id)
	reply(c, v, err, false)
}

// CreateCategory handles POST /notice-categories.
func (h *NoticeHandler) CreateCategory(c *gin.Context) {
	withBody(c, func(in service.NoticeCategoryInput) {
		v, err := h.s.CreateCategory(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateCategory handles PUT /notice-categories/:id.
func (h *NoticeHandler) UpdateCategory(c *gin.Context) {
	id, err := idParam(c, "Notice category not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.NoticeCategoryInput) {
		v, err := h.s.UpdateCategory(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// SetCategoryStatus handles PATCH /notice-categories/:id/status.
func (h *NoticeHandler) SetCategoryStatus(c *gin.Context) {
	id, err := idParam(c, "Notice category not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in statusInput) {
		v, err := h.s.SetCategoryStatus(c.Request.Context(), middleware.CurrentUser(c), id, in.Status)
		reply(c, v, err, false)
	})
}

// ---- notice management ----

// Notices handles GET /notices.
func (h *NoticeHandler) Notices(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Notices(c.Request.Context(), service.ListNoticesInput{Status: c.Query("status"), Priority: c.Query("priority"), CategoryID: c.Query("category_id"),
		Role: c.Query("role"), AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"), SectionID: c.Query("section_id"),
		PublishFrom: c.Query("publish_from"), PublishTo: c.Query("publish_to"), ExpiresFrom: c.Query("expires_from"), ExpiresTo: c.Query("expires_to"),
		Search: c.Query("search"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Notices, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Stats handles GET /notices/statistics.
func (h *NoticeHandler) Stats(c *gin.Context) {
	v, err := h.s.Stats(c.Request.Context())
	reply(c, v, err, false)
}

// Summary handles GET /admin/notices/summary.
func (h *NoticeHandler) Summary(c *gin.Context) {
	v, err := h.s.Summary(c.Request.Context())
	reply(c, v, err, false)
}

// Notice handles GET /notices/:id.
func (h *NoticeHandler) Notice(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.Notice(c.Request.Context(), id)
	reply(c, v, err, false)
}

// CreateNotice handles POST /notices (a draft).
func (h *NoticeHandler) CreateNotice(c *gin.Context) {
	withBody(c, func(in service.NoticeInput) {
		v, err := h.s.CreateNotice(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateNotice handles PUT /notices/:id (drafts only).
func (h *NoticeHandler) UpdateNotice(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.NoticeInput) {
		v, err := h.s.UpdateNotice(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// DeleteNotice handles DELETE /notices/:id (drafts only).
func (h *NoticeHandler) DeleteNotice(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.DeleteNotice(c.Request.Context(), middleware.CurrentUser(c), id)
	reply(c, v, err, false)
}

// PreviewAudience handles POST /notices/:id/preview-audience.
func (h *NoticeHandler) PreviewAudience(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.PreviewAudience(c.Request.Context(), id)
	reply(c, v, err, false)
}

// Publish handles POST /notices/:id/publish (now, or scheduled for publish_at).
func (h *NoticeHandler) Publish(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.PublishNoticeInput) {
		v, err := h.s.Publish(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// Cancel handles POST /notices/:id/cancel (scheduled only, with a reason).
func (h *NoticeHandler) Cancel(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	withBody(c, func(in service.NoticeReasonInput) {
		v, err := h.s.Cancel(c.Request.Context(), middleware.CurrentUser(c), id, in)
		reply(c, v, err, false)
	})
}

// Archive handles POST /notices/:id/archive.
func (h *NoticeHandler) Archive(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.Archive(c.Request.Context(), middleware.CurrentUser(c), id)
	reply(c, v, err, false)
}

// Recipients handles GET /notices/:id/recipients (read, role, search, paging).
func (h *NoticeHandler) Recipients(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Recipients(c.Request.Context(), id, c.Query("read"), c.Query("role"), c.Query("search"), page, size)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Recipients, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Delivery handles GET /notices/:id/delivery-summary.
func (h *NoticeHandler) Delivery(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.Delivery(c.Request.Context(), id)
	reply(c, v, err, false)
}

// History handles GET /notices/:id/history.
func (h *NoticeHandler) History(c *gin.Context) {
	id, err := idParam(c, "Notice not found.")
	if err != nil {
		response.Error(c, err)
		return
	}
	v, err := h.s.History(c.Request.Context(), id)
	reply(c, v, err, false)
}

// ---- the signed-in user's notices ----

// UserNotices handles GET /user/notices.
func (h *NoticeHandler) UserNotices(c *gin.Context) {
	in, ok := userNoticesInput(c)
	if !ok {
		return
	}
	res, err := h.s.UserNotices(c.Request.Context(), middleware.CurrentUser(c), in)
	replyNoticeList(c, res, err)
}

// UserNotice handles GET /user/notices/:id.
func (h *NoticeHandler) UserNotice(c *gin.Context) {
	v, err := h.s.UserNotice(c.Request.Context(), middleware.CurrentUser(c), c.Param("id"))
	reply(c, v, err, false)
}

// ---- the signed-in user's inbox ----

// Notifications handles GET /notifications (status=all|read|unread, type, from, to, paging).
func (h *NoticeHandler) Notifications(c *gin.Context) {
	page, size, ok := pagedQuery(c)
	if !ok {
		return
	}
	res, err := h.s.Notifications(c.Request.Context(), middleware.CurrentUser(c), service.ListNotificationsInput{
		Status: c.Query("status"), Type: c.Query("type"), From: c.Query("from"), To: c.Query("to"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": res.Notifications, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "unread": res.Unread})
}

// UnreadCount handles GET /notifications/unread-count.
func (h *NoticeHandler) UnreadCount(c *gin.Context) {
	n, err := h.s.UnreadCount(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, gin.H{"unread": n}, err, false)
}

// Notification handles GET /notifications/:id.
func (h *NoticeHandler) Notification(c *gin.Context) {
	v, err := h.s.Notification(c.Request.Context(), middleware.CurrentUser(c), c.Param("id"))
	reply(c, v, err, false)
}

// MarkRead handles PATCH /notifications/:id/read.
func (h *NoticeHandler) MarkRead(c *gin.Context) {
	v, err := h.s.SetRead(c.Request.Context(), middleware.CurrentUser(c), c.Param("id"), true)
	reply(c, v, err, false)
}

// MarkUnread handles PATCH /notifications/:id/unread.
func (h *NoticeHandler) MarkUnread(c *gin.Context) {
	v, err := h.s.SetRead(c.Request.Context(), middleware.CurrentUser(c), c.Param("id"), false)
	reply(c, v, err, false)
}

// MarkAllRead handles POST /notifications/mark-all-read.
func (h *NoticeHandler) MarkAllRead(c *gin.Context) {
	n, err := h.s.MarkAllRead(c.Request.Context(), middleware.CurrentUser(c))
	reply(c, gin.H{"marked": n}, err, false)
}
