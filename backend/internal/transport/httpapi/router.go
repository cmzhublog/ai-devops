package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agents"
	"github.com/cmzhublog/ai-devops/backend/internal/audit"
	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/integrations/cloudsync"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/projects"
	"github.com/cmzhublog/ai-devops/backend/internal/workflow"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const cookieName = "__Host-ai_devops"

type sessionKey struct{}

type Handler struct {
	agents        *agents.Service
	cloud         *cloudsync.Service
	workflow      *workflow.Service
	assets        *cmdb.Service
	projects      *projects.Service
	audits        *audit.Service
	identity      *identity.Service
	authorization *authorization.Service
	log           *slog.Logger
	origins       map[string]bool
	loginSlots    chan struct{}
}

func NewRouter(service *identity.Service, auth *authorization.Service, origins []string, log *slog.Logger, pool *pgxpool.Pool) *gin.Engine {
	return NewRouterWithCloudService(service, auth, origins, log, pool, cloudsync.NewService(pool))
}

func NewRouterWithCloudService(service *identity.Service, auth *authorization.Service, origins []string, log *slog.Logger, pool *pgxpool.Pool, cloud *cloudsync.Service) *gin.Engine {
	return NewRouterWithServices(service, auth, origins, log, pool, cloud, agents.NewService(pool, agents.PublicConfig{}))
}
func NewRouterWithServices(service *identity.Service, auth *authorization.Service, origins []string, log *slog.Logger, pool *pgxpool.Pool, cloud *cloudsync.Service, machineAgents *agents.Service) *gin.Engine {
	return newRouter(&Handler{agents: machineAgents, cloud: cloud, workflow: workflow.NewService(pool), assets: cmdb.NewService(pool), projects: projects.NewService(pool), audits: audit.NewService(pool), identity: service, authorization: auth, log: log, origins: originSet(origins)})
}

func newRouter(h *Handler) *gin.Engine {
	h.loginSlots = make(chan struct{}, 8)
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		panic("invalid proxy configuration")
	}
	r.Use(h.security)
	r.NoRoute(func(c *gin.Context) {
		c.JSON(404, gin.H{"code": "NOT_FOUND", "message": "接口不存在", "request_id": c.GetString("request_id")})
	})
	r.GET("/api/v1/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.POST("/api/v1/auth/login", h.login)
	secured := r.Group("/api/v1", h.authenticate)
	secured.GET("/me", h.me)
	secured.GET("/me/capabilities", h.capabilities)
	secured.POST("/auth/logout", h.logout)
	secured.GET("/departments", h.departments)
	secured.POST("/departments", h.createDepartment)
	secured.GET("/users", h.users)
	secured.POST("/users", h.createUser)
	secured.GET("/roles", h.roles)
	h.registerManagement(secured)
	if h.assets != nil {
		h.registerAgents(secured)
		h.registerAssets(secured)
		h.registerWorkflow(secured)
		h.registerCloud(secured)
	}
	return r
}

func (h *Handler) security(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	id := uuid.NewString()
	c.Set("request_id", id)
	c.Header("X-Request-ID", id)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	defer func() {
		if recover() != nil {
			h.log.Error("request panic", "request_id", id)
			c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL_ERROR", "message": "服务暂时不可用", "request_id": id})
		}
	}()
	// Forwarded HTTPS is accepted only over the gateway's Unix socket transport.
	if !secureRequest(c.Request) {
		h.fail(c, apperror.ErrForbidden)
		return
	}
	origin := c.GetHeader("Origin")
	if origin != "" && !h.origins[origin] {
		h.fail(c, apperror.ErrForbidden)
		return
	}
	if h.origins[origin] {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Vary", "Origin")
	}
	if c.Request.Method == http.MethodOptions {
		if !h.origins[origin] {
			h.fail(c, apperror.ErrForbidden)
			return
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token, X-Requested-With, If-Match")
		c.AbortWithStatus(204)
		return
	}
	if unsafeMethod(c.Request.Method) {
		if !h.origins[origin] || c.GetHeader("X-Requested-With") != "ai-devops" {
			h.fail(c, apperror.ErrForbidden)
			return
		}
		media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || media != "application/json" {
			h.fail(c, apperror.ErrInvalid)
			return
		}
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	c.Next()
	h.log.Info("http request", "request_id", id, "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status())
}

func (h *Handler) authenticate(c *gin.Context) {
	token, err := c.Cookie(cookieName)
	if err != nil {
		h.fail(c, apperror.ErrUnauthorized)
		return
	}
	session, err := h.identity.Authenticate(c.Request.Context(), token)
	if err != nil {
		h.fail(c, err)
		return
	}
	if err := h.identity.CheckRequestLimit(c.Request.Context(), session.User.ID); err != nil {
		h.fail(c, err)
		return
	}
	if unsafeMethod(c.Request.Method) && subtle.ConstantTimeCompare([]byte(c.GetHeader("X-CSRF-Token")), []byte(session.CSRFToken)) != 1 {
		h.fail(c, apperror.ErrForbidden)
		return
	}
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), sessionKey{}, session))
	c.Next()
}

func (h *Handler) login(c *gin.Context) {
	select {
	case h.loginSlots <- struct{}{}:
		defer func() { <-h.loginSlots }()
	default:
		h.fail(c, apperror.ErrRateLimited)
		return
	}
	var input identity.LoginInput
	if !h.decode(c, &input) {
		return
	}
	ip, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		ip = c.Request.RemoteAddr
	}
	token, session, err := h.identity.Login(c.Request.Context(), input, ip, c.GetString("request_id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: int(identity.SessionLifetime.Seconds()), Expires: time.Now().Add(identity.SessionLifetime)})
	c.JSON(200, gin.H{"user": session.User, "csrf_token": session.CSRFToken})
}
func (h *Handler) logout(c *gin.Context) {
	token, err := c.Cookie(cookieName)
	if err != nil {
		h.fail(c, apperror.ErrUnauthorized)
		return
	}
	if err := h.identity.Logout(c.Request.Context(), token, c.GetString("request_id")); err != nil {
		h.fail(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	c.Status(204)
}
func (h *Handler) me(c *gin.Context) {
	session := currentSession(c)
	c.JSON(200, gin.H{"user": session.User, "csrf_token": session.CSRFToken})
}
func (h *Handler) capabilities(c *gin.Context) {
	items, err := h.authorization.Capabilities(c.Request.Context(), currentSession(c).User.ID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": items})
}
func (h *Handler) departments(c *gin.Context) {
	items, err := h.identity.Departments(c.Request.Context(), currentSession(c).User.ID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": items, "total": len(items)})
}
func (h *Handler) users(c *gin.Context) {
	page, err := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
	if err != nil || page < 1 || page > 100000 {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	pageSize, err := strconv.ParseInt(c.DefaultQuery("page_size", "20"), 10, 32)
	if err != nil || pageSize < 1 || pageSize > 100 {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	activeOnly, err := strconv.ParseBool(c.DefaultQuery("active_only", "false"))
	if err != nil {
		h.fail(c, apperror.ErrInvalid)
		return
	}
	items, total, err := h.identity.SearchUsersFiltered(c.Request.Context(), currentSession(c).User.ID, int32(page), int32(pageSize), c.Query("q"), identity.UserFilter{DepartmentID: c.Query("department_id"), ActiveOnly: activeOnly})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": items, "total": total, "page": page, "page_size": pageSize})
}
func (h *Handler) roles(c *gin.Context) {
	items, err := h.identity.Roles(c.Request.Context(), currentSession(c).User.ID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, gin.H{"items": items})
}
func (h *Handler) createDepartment(c *gin.Context) {
	var input identity.CreateDepartmentInput
	if !h.decode(c, &input) {
		return
	}
	item, err := h.identity.CreateDepartment(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), input)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(201, item)
}
func (h *Handler) createUser(c *gin.Context) {
	var input identity.CreateUserInput
	if !h.decode(c, &input) {
		return
	}
	item, err := h.identity.CreateUser(c.Request.Context(), currentSession(c).User.ID, c.GetString("request_id"), input)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(201, item)
}
func (h *Handler) decode(c *gin.Context, value any) bool {
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			h.fail(c, apperror.ErrTooLarge)
		} else {
			h.fail(c, apperror.ErrInvalid)
		}
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			h.fail(c, apperror.ErrTooLarge)
		} else {
			h.fail(c, apperror.ErrInvalid)
		}
		return false
	}
	return true
}
func (h *Handler) fail(c *gin.Context, err error) {
	status, code, message := 500, "INTERNAL_ERROR", "服务暂时不可用"
	switch {
	case errors.Is(err, apperror.ErrNotFound):
		status, code, message = 404, "NOT_FOUND", "记录不存在或已被删除"
	case errors.Is(err, apperror.ErrProtected):
		status, code, message = 409, "PROTECTED_RESOURCE", "记录仍被引用、涉及管理员保护或当前操作不允许，请先处理关联后重试"
	case errors.Is(err, apperror.ErrTooLarge):
		status, code, message = 413, "PAYLOAD_TOO_LARGE", "请求内容超过允许大小"
	case errors.Is(err, apperror.ErrUnauthorized):
		status, code, message = 401, "UNAUTHORIZED", "请检查账号密码或重新登录"
	case errors.Is(err, apperror.ErrForbidden):
		status, code, message = 403, "FORBIDDEN", "当前操作未获授权"
	case errors.Is(err, apperror.ErrInvalid):
		status, code, message = 400, "INVALID_INPUT", "请检查输入字段与格式"
	case errors.Is(err, apperror.ErrConflict):
		status, code, message = 409, "CONFLICT", "记录已存在或状态已改变"
	case errors.Is(err, apperror.ErrRateLimited):
		status, code, message = 429, "RATE_LIMITED", "请求过于频繁，请稍后重试"
		c.Header("Retry-After", "60")
	}
	if status == 500 {
		h.log.Error("request failed", "request_id", c.GetString("request_id"))
	}
	response := gin.H{"code": code, "message": message, "request_id": c.GetString("request_id")}
	var validation *apperror.ValidationError
	if errors.As(err, &validation) && (status == 400 || status == 409) {
		response["field_errors"] = validation.Fields
		keys := make([]string, 0, len(validation.Fields))
		for key := range validation.Fields {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		messages := make([]string, 0, len(keys))
		for _, key := range keys {
			messages = append(messages, validation.Fields[key])
		}
		if len(messages) > 0 {
			response["message"] = strings.Join(messages, "；")
		}
	}
	c.AbortWithStatusJSON(status, response)
}
func currentSession(c *gin.Context) identity.Session {
	session, ok := c.Request.Context().Value(sessionKey{}).(identity.Session)
	if !ok {
		panic("authenticated session missing")
	}
	return session
}
func originSet(origins []string) map[string]bool {
	result := make(map[string]bool, len(origins))
	for _, origin := range origins {
		result[origin] = true
	}
	return result
}

func unsafeMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}
