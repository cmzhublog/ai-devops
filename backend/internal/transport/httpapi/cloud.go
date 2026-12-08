package httpapi

import (
	"github.com/cmzhublog/ai-devops/backend/internal/integrations/cloudsync"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (h *Handler) registerCloud(r *gin.RouterGroup) {
	r.GET("/cloud/schedules", h.cloudSchedules)
	r.POST("/cloud/schedules", h.saveCloudSchedule)
	r.PUT("/cloud/schedules/:id", h.saveCloudSchedule)
	r.DELETE("/cloud/schedules/:id", h.deleteCloudSchedule)
	r.GET("/cloud/schedules/:id/runs", h.cloudScheduleRuns)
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

func (h *Handler) cloudSchedules(c *gin.Context) {
	items, err := h.cloud.Schedules(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) saveCloudSchedule(c *gin.Context) {
	var input cloudsync.ScheduleInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.cloud.SaveSchedule(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) deleteCloudSchedule(c *gin.Context) {
	version, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.cloud.DeleteSchedule(c.Request.Context(), actor(c), requestID(c), c.Param("id"), version))
}
func (h *Handler) cloudScheduleRuns(c *gin.Context) {
	items, err := h.cloud.ScheduleRuns(c.Request.Context(), actor(c), c.Param("id"))
	h.items(c, items, err)
}
