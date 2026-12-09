package httpapi

import (
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/gin-gonic/gin"
)

func (h *Handler) registerResourceAccess(r *gin.RouterGroup) {
	r.POST("/assets/:id/release-personal", func(c *gin.Context) {
		var input cmdb.ReleaseInput
		if !h.decode(c, &input) {
			return
		}
		h.noContent(c, h.assets.ReleasePersonalAsset(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input))
	})

	for _, target := range []struct{ path, kind string }{{"projects", "project"}, {"assets", "asset"}} {
		kind := target.kind
		r.GET("/"+target.path+"/:id/grants", func(c *gin.Context) {
			items, err := h.assets.ResourceGrants(c.Request.Context(), actor(c), kind, c.Param("id"))
			h.items(c, items, err)
		})
		r.POST("/"+target.path+"/:id/grants", func(c *gin.Context) {
			var input cmdb.GrantInput
			if !h.decode(c, &input) {
				return
			}
			id, err := h.assets.GrantResource(c.Request.Context(), actor(c), requestID(c), kind, c.Param("id"), input)
			h.saved(c, id, err)
		})
		r.DELETE("/"+target.path+"/:id/grants/:grant", func(c *gin.Context) {
			h.noContent(c, h.assets.RevokeResource(c.Request.Context(), actor(c), requestID(c), kind, c.Param("id"), c.Param("grant")))
		})
	}
}
