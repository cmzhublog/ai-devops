package httpapi

import (
	"github.com/cmzhublog/ai-devops/backend/internal/integrations/cloudsync"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (h *Handler) registerCloud(r *gin.RouterGroup) {
	r.GET("/cloud/accounts", h.cloudAccounts)
	r.POST("/cloud/accounts", h.saveCloudAccount)
	r.PUT("/cloud/accounts/:id", h.saveCloudAccount)
	r.GET("/cloud/jobs", h.cloudJobs)
	r.POST("/cloud/jobs", h.enqueueCloudJob)
	r.GET("/cloud/jobs/:id/preview", h.cloudPreview)
	r.POST("/cloud/jobs/:id/apply", h.applyCloudDiffs)
	r.POST("/cloud/jobs/:id/cancel", h.cancelCloudJob)
}
func (h *Handler) cloudAccounts(c *gin.Context) {
	items, err := h.cloud.Accounts(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) saveCloudAccount(c *gin.Context) {
	var input cloudsync.AccountInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.cloud.SaveAccount(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) cloudJobs(c *gin.Context) {
	items, err := h.cloud.Jobs(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) enqueueCloudJob(c *gin.Context) {
	var input struct {
		AccountID string `json:"account_id"`
		TypeCode  string `json:"type_code"`
	}
	if !h.decode(c, &input) {
		return
	}
	id, err := h.cloud.Enqueue(c.Request.Context(), actor(c), requestID(c), input.AccountID, input.TypeCode)
	h.saved(c, id, err)
}
func (h *Handler) cloudPreview(c *gin.Context) {
	page, err := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
	if err != nil {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	result, err := h.cloud.Preview(c.Request.Context(), actor(c), c.Param("id"), int32(page))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) applyCloudDiffs(c *gin.Context) {
	var input struct {
		Version int32    `json:"version"`
		DiffIDs []string `json:"diff_ids"`
	}
	if !h.decode(c, &input) {
		return
	}
	h.noContent(c, h.cloud.Apply(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input.Version, input.DiffIDs))
}
func (h *Handler) cancelCloudJob(c *gin.Context) {
	var input struct {
		Version int32 `json:"version"`
	}
	if !h.decode(c, &input) {
		return
	}
	h.noContent(c, h.cloud.Cancel(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input.Version))
}
