package httpapi

import (
	"strconv"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/gin-gonic/gin"
)

func (h *Handler) registerManagement(routes *gin.RouterGroup) {
	routes.POST("/directory/users", h.createDirectoryUser)
	routes.GET("/directory/status", h.directoryStatus)
	routes.GET("/users/:id", h.userDetail)
	routes.PUT("/users/:id", h.updateUser)
	routes.DELETE("/users/:id", h.deleteUser)
	routes.GET("/departments/:id", h.departmentDetail)
	routes.PUT("/departments/:id", h.updateDepartment)
	routes.DELETE("/departments/:id", h.deleteDepartment)
	routes.GET("/permissions", h.permissions)
	routes.GET("/roles/:id", h.roleDetail)
	routes.POST("/roles", h.saveRole)
	routes.PUT("/roles/:id", h.saveRole)
	routes.DELETE("/roles/:id", h.deleteRole)
	routes.GET("/groups", h.groups)
	routes.GET("/groups/:id", h.groupDetail)
	routes.POST("/groups", h.saveGroup)
	routes.PUT("/groups/:id", h.saveGroup)
	routes.DELETE("/groups/:id", h.deleteGroup)
	routes.GET("/role-bindings", h.bindings)
	routes.GET("/role-bindings/:id", h.bindingDetail)
	routes.POST("/role-bindings", h.saveBinding)
	routes.PUT("/role-bindings/:id", h.saveBinding)
	routes.DELETE("/role-bindings/:id", h.deleteBinding)
}
func (h *Handler) userDetail(c *gin.Context) {
	r, err := h.identity.UserDetail(c.Request.Context(), currentSession(c).User.ID, c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, r)
}
func (h *Handler) departmentDetail(c *gin.Context) {
	r, err := h.identity.DepartmentDetail(c.Request.Context(), currentSession(c).User.ID, c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, r)
}
func (h *Handler) roleDetail(c *gin.Context) {
	r, err := h.identity.RoleDetail(c.Request.Context(), currentSession(c).User.ID, c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, r)
}
func (h *Handler) groupDetail(c *gin.Context) {
	r, err := h.identity.GroupDetail(c.Request.Context(), currentSession(c).User.ID, c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, r)
}
func (h *Handler) bindingDetail(c *gin.Context) {
	r, err := h.identity.BindingDetail(c.Request.Context(), currentSession(c).User.ID, c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, r)
}
func (h *Handler) permissions(c *gin.Context) {
	r, err := h.identity.PermissionCatalog(c.Request.Context(), currentSession(c).User.ID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": r})
}
func (h *Handler) groups(c *gin.Context) {
	r, err := h.identity.Groups(c.Request.Context(), currentSession(c).User.ID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": r})
}
func (h *Handler) bindings(c *gin.Context) {
	r, err := h.identity.Bindings(c.Request.Context(), currentSession(c).User.ID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": r})
}
func (h *Handler) updateUser(c *gin.Context) {
	var input identity.UpdateUserInput
	if !h.decode(c, &input) {
		return
	}
	err := h.identity.UpdateUser(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), input)
	h.noContent(c, err)
}
func (h *Handler) updateDepartment(c *gin.Context) {
	var input identity.UpdateDepartmentInput
	if !h.decode(c, &input) {
		return
	}
	err := h.identity.UpdateDepartment(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), input)
	h.noContent(c, err)
}
func (h *Handler) saveRole(c *gin.Context) {
	var input identity.RoleInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.identity.SaveRole(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) saveGroup(c *gin.Context) {
	var input identity.GroupInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.identity.SaveGroup(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) saveBinding(c *gin.Context) {
	var input identity.BindingInput
	if !h.decode(c, &input) {
		return
	}
	id, err := h.identity.SaveBinding(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), input)
	h.saved(c, id, err)
}
func (h *Handler) deleteUser(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.identity.DeleteUser(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), v))
}
func (h *Handler) deleteDepartment(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.identity.DeleteDepartment(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), v))
}
func (h *Handler) deleteRole(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.identity.DeleteRole(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), v))
}
func (h *Handler) deleteGroup(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.identity.DeleteGroup(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), v))
}
func (h *Handler) deleteBinding(c *gin.Context) {
	v, ok := h.deleteVersion(c)
	if !ok {
		return
	}
	h.noContent(c, h.identity.DeleteBinding(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), c.Param("id"), v))
}
func (h *Handler) deleteVersion(c *gin.Context) (int32, bool) {
	v, err := strconv.ParseInt(strings.Trim(c.GetHeader("If-Match"), "\""), 10, 32)
	if err != nil || v < 1 {
		h.fail(c, apperror.ErrInvalid)
		return 0, false
	}
	return int32(v), true
}
func (h *Handler) noContent(c *gin.Context, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Status(204)
}
func (h *Handler) saved(c *gin.Context, id string, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	status := 200
	if c.Request.Method == "POST" {
		status = 201
	}
	c.JSON(status, gin.H{"id": id})
}

func (h *Handler) createDirectoryUser(c *gin.Context) {
	var input identity.DirectoryUserInput
	if !h.decode(c, &input) {
		return
	}
	item, err := h.identity.CreateDirectoryUser(c.Request.Context(), actor(c), requestID(c), input)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(201, item)
}
func (h *Handler) directoryStatus(c *gin.Context) {
	c.JSON(200, gin.H{"enabled": h.identity.DirectoryEnabled()})
}
