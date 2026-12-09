package httpapi

import (
	"github.com/cmzhublog/ai-devops/backend/internal/agents"
	"github.com/gin-gonic/gin"
)

func (h *Handler) registerAgents(r *gin.RouterGroup) {
	r.GET("/agents", func(c *gin.Context) {
		items, err := h.agents.List(c.Request.Context(), actor(c))
		h.items(c, items, err)
	})
	r.GET("/assets/:id/agent", func(c *gin.Context) {
		item, err := h.agents.AssetAgent(c.Request.Context(), actor(c), c.Param("id"))
		if err != nil {
			h.fail(c, err)
			return
		}
		items := []agents.Agent{}
		if item != nil {
			items = append(items, *item)
		}
		c.JSON(200, gin.H{"items": items})
	})
	r.GET("/assets/:id/agent/metrics", func(c *gin.Context) {
		sample, err := h.agents.Latest(c.Request.Context(), actor(c), c.Param("id"))
		if err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(200, sample)
	})
	r.POST("/assets/:id/agent-enrollments", func(c *gin.Context) {
		var input agents.EnrollmentInput
		if !h.decode(c, &input) {
			return
		}
		bundle, err := h.agents.CreateEnrollment(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
		if err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(201, bundle)
	})
	for _, operation := range []string{"confirm", "revoke"} {
		r.POST("/assets/:id/agent/"+operation, func(c *gin.Context) {
			var input agents.StatusInput
			if !h.decode(c, &input) {
				return
			}
			h.noContent(c, h.agents.SetStatus(c.Request.Context(), actor(c), requestID(c), c.Param("id"), operation, input))
		})
	}
}
