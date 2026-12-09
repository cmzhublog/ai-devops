package httpapi

import (
	"strconv"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/workflow"
	"github.com/gin-gonic/gin"
)

func (h *Handler) registerWorkflow(r *gin.RouterGroup) {
	r.POST("/workflow-templates/validate", h.validateWorkflowConfiguration)
	r.GET("/workflow-templates", h.workflowTemplates)
	r.POST("/workflow-templates", h.publishWorkflowTemplate)
	r.POST("/workflow-templates/:id/versions", h.publishWorkflowTemplate)
	r.PUT("/workflow-templates/:id/enabled", h.enableWorkflowTemplate)
	r.GET("/requests", h.requests)
	r.POST("/requests", h.saveRequest)
	r.GET("/requests/:id", h.requestDetail)
	r.PUT("/requests/:id", h.saveRequest)
	r.POST("/requests/:id/commands/:operation", h.workflowCommand)
	r.GET("/notifications", h.notifications)
	r.POST("/notifications/:id/read", h.readNotification)
}
func (h *Handler) workflowTemplates(c *gin.Context) {
	items, err := h.workflow.Templates(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) publishWorkflowTemplate(c *gin.Context) {
	var input workflow.TemplateInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.workflow.PublishTemplate(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) enableWorkflowTemplate(c *gin.Context) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !h.decode(c, &input) {
		return
	}
	if input.Enabled == nil {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	h.noContent(c, h.workflow.SetTemplateEnabled(c.Request.Context(), actor(c), requestID(c), c.Param("id"), *input.Enabled))
}
func (h *Handler) requests(c *gin.Context) {
	page, size, err := pageValues(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	mine, err := strconv.ParseBool(c.DefaultQuery("mine", "false"))
	if err != nil {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	result, err := h.workflow.List(c.Request.Context(), actor(c), page, size, mine)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) saveRequest(c *gin.Context) {
	var input workflow.Draft
	if !h.decode(c, &input) {
		return
	}
	id, err := h.workflow.SaveDraft(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) requestDetail(c *gin.Context) {
	result, err := h.workflow.Detail(c.Request.Context(), actor(c), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) workflowCommand(c *gin.Context) {
	var input workflow.Command
	if !h.decode(c, &input) {
		return
	}
	result, err := h.workflow.Command(c.Request.Context(), actor(c), requestID(c), c.Param("id"), c.Param("operation"), input)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) notifications(c *gin.Context) {
	items, err := h.workflow.Notifications(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) readNotification(c *gin.Context) {
	h.noContent(c, h.workflow.ReadNotification(c.Request.Context(), actor(c), c.Param("id")))
}

func (h *Handler) validateWorkflowConfiguration(c *gin.Context) {
	var input workflow.TemplateInput
	if !h.decode(c, &input) {
		return
	}
	report, err := h.workflow.ValidateConfiguration(c.Request.Context(), actor(c), input)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, report)
}
