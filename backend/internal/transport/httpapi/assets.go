package httpapi

import (
	"strconv"

	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/projects"
	"github.com/gin-gonic/gin"
)

func (h *Handler) registerAssets(r *gin.RouterGroup) {
	h.registerResourceAccess(r)
	r.GET("/asset-types", h.assetTypes)
	r.POST("/asset-types", h.publishAssetType)
	r.POST("/asset-types/:id/versions", h.publishAssetType)
	r.DELETE("/asset-types/:id", h.retireAssetType)
	r.GET("/assets", h.assetList)
	r.POST("/assets", h.saveAsset)
	r.GET("/assets/export", h.assetList)
	r.POST("/assets/import", h.importAssets)
	r.GET("/assets/:id", h.assetDetail)
	r.PUT("/assets/:id", h.saveAsset)
	r.DELETE("/assets/:id", h.deleteAsset)
	r.POST("/assets/:id/restore", h.restoreAsset)
	r.GET("/assets/:id/history", h.assetHistory)
	r.GET("/asset-groups", h.assetGroups)
	r.POST("/asset-groups", h.saveAssetGroup)
	r.PUT("/asset-groups/:id", h.saveAssetGroup)
	r.DELETE("/asset-groups/:id", h.deleteAssetGroup)
	r.GET("/asset-relation-types", h.relationTypes)
	r.POST("/asset-relation-types", h.createRelationType)
	r.GET("/assets/:id/relations", h.assetRelations)
	r.POST("/asset-relations", h.createAssetRelation)
	r.DELETE("/asset-relations/:id", h.deleteAssetRelation)
	r.GET("/ip-addresses", h.ipAddresses)
	r.POST("/ip-addresses", h.saveIPAddress)
	r.PUT("/ip-addresses/:id", h.saveIPAddress)
	r.DELETE("/ip-addresses/:id", h.deleteIPAddress)
	r.GET("/projects", h.projectList)
	r.POST("/projects", h.saveProject)
	r.PUT("/projects/:id", h.saveProject)
	r.DELETE("/projects/:id", h.deleteProject)
	r.GET("/audit-events", h.auditEvents)
}
func actor(c *gin.Context) string     { return currentSession(c).User.ID }
func requestID(c *gin.Context) string { return c.GetString("request_id") }
func (h *Handler) items(c *gin.Context, value any, err error) {
	if err != nil {
		h.fail(c, access.Classify(err))
		return
	}
	c.JSON(200, gin.H{"items": value})
}
func (h *Handler) assetTypes(c *gin.Context) {
	items, err := h.assets.Types(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) publishAssetType(c *gin.Context) {
	var input cmdb.TypeInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.assets.PublishType(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) retireAssetType(c *gin.Context) {
	h.noContent(c, h.assets.RetireType(c.Request.Context(), actor(c), requestID(c), c.Param("id")))
}
func pageValues(c *gin.Context) (int32, int32, error) {
	page, err := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
	if err != nil || page < 1 || page > 100000 {
		return 0, 0, apperror.ErrInvalid
	}
	size, err := strconv.ParseInt(c.DefaultQuery("page_size", "20"), 10, 32)
	if err != nil || size < 1 || size > 100 {
		return 0, 0, apperror.ErrInvalid
	}
	return int32(page), int32(size), nil
}
func (h *Handler) assetList(c *gin.Context) {
	page, size, err := pageValues(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	deleted, err := strconv.ParseBool(c.DefaultQuery("deleted", "false"))
	if err != nil {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	delivery, err := strconv.ParseBool(c.DefaultQuery("delivery", "false"))
	if err != nil {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	result, err := h.assets.Assets(c.Request.Context(), actor(c), cmdb.Filter{ProjectID: c.Query("project_id"), DepartmentID: c.Query("department_id"), Environment: c.Query("environment"), Delivery: delivery, Page: page, PageSize: size, Search: c.Query("q"), TypeID: c.Query("type_id"), Deleted: deleted}, c.FullPath() == "/api/v1/assets/export")
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) assetDetail(c *gin.Context) {
	result, err := h.assets.Asset(c.Request.Context(), actor(c), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) saveAsset(c *gin.Context) {
	var input cmdb.AssetInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.assets.SaveAsset(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}

type reasonVersion struct {
	Reason  string `json:"reason"`
	Version int32  `json:"version"`
}

func (h *Handler) deleteAsset(c *gin.Context) {
	var input reasonVersion
	if !h.decode(c, &input) {
		return
	}
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	if v != input.Version {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	h.noContent(c, h.assets.SetDeleted(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input.Reason, input.Version, true))
}
func (h *Handler) restoreAsset(c *gin.Context) {
	var input reasonVersion
	if !h.decode(c, &input) {
		return
	}
	h.noContent(c, h.assets.SetDeleted(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input.Reason, input.Version, false))
}
func (h *Handler) assetHistory(c *gin.Context) {
	items, err := h.assets.History(c.Request.Context(), actor(c), c.Param("id"))
	h.items(c, items, err)
}
func (h *Handler) importAssets(c *gin.Context) {
	var input struct {
		Items []cmdb.AssetInput `json:"items"`
	}
	if !h.decode(c, &input) {
		return
	}
	items, err := h.assets.Import(c.Request.Context(), actor(c), requestID(c), input.Items)
	h.items(c, items, err)
}
func (h *Handler) assetGroups(c *gin.Context) {
	items, err := h.assets.Groups(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) saveAssetGroup(c *gin.Context) {
	var input cmdb.GroupInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.assets.SaveGroup(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) deleteAssetGroup(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.assets.DeleteGroup(c.Request.Context(), actor(c), requestID(c), c.Param("id"), v))
}
func (h *Handler) relationTypes(c *gin.Context) {
	items, err := h.assets.RelationTypes(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) createRelationType(c *gin.Context) {
	var input cmdb.RelationType
	if !h.decode(c, &input) {
		return
	}
	id, err := h.assets.CreateRelationType(c.Request.Context(), actor(c), requestID(c), input)
	h.saved(c, id, err)
}
func (h *Handler) assetRelations(c *gin.Context) {
	items, err := h.assets.Relations(c.Request.Context(), actor(c), c.Param("id"))
	h.items(c, items, err)
}
func (h *Handler) createAssetRelation(c *gin.Context) {
	var input cmdb.RelationInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.assets.CreateRelation(c.Request.Context(), actor(c), requestID(c), input)
	h.saved(c, id, err)
}
func (h *Handler) deleteAssetRelation(c *gin.Context) {
	h.noContent(c, h.assets.DeleteRelation(c.Request.Context(), actor(c), requestID(c), c.Param("id")))
}
func (h *Handler) ipAddresses(c *gin.Context) {
	items, err := h.assets.IPs(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) saveIPAddress(c *gin.Context) {
	var input cmdb.IPInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.assets.SaveIP(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) deleteIPAddress(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.assets.DeleteIP(c.Request.Context(), actor(c), requestID(c), c.Param("id"), v))
}
func (h *Handler) projectList(c *gin.Context) {
	items, err := h.projects.List(c.Request.Context(), actor(c))
	h.items(c, items, err)
}
func (h *Handler) saveProject(c *gin.Context) {
	var input projects.Input
	if !h.decode(c, &input) {
		return
	}
	id, err := h.projects.Save(c.Request.Context(), actor(c), requestID(c), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) deleteProject(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.projects.Delete(c.Request.Context(), actor(c), requestID(c), c.Param("id"), v))
}
func (h *Handler) auditEvents(c *gin.Context) {
	page, size, err := pageValues(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	result, err := h.audits.List(c.Request.Context(), actor(c), page, size)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
