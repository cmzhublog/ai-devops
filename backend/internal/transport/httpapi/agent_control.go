package httpapi

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
	"github.com/cmzhublog/ai-devops/backend/internal/agents"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// NewAgentControlRouter is deliberately separate from browser session/CSRF routes.
func NewAgentControlRouter(service *agents.Service, issuer *agents.Issuer, log *slog.Logger) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	if err := r.SetTrustedProxies(nil); err != nil {
		panic("invalid proxy configuration")
	}
	h := &Handler{log: log}
	slots := make(chan struct{}, 64)
	r.Use(func(c *gin.Context) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			h.fail(c, apperror.ErrRateLimited)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Set("request_id", uuid.NewString())
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		defer func() {
			if recover() != nil {
				log.Error("agent request panic", "request_id", c.GetString("request_id"))
				c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL_ERROR", "message": "服务暂时不可用"})
			}
		}()
		if !secureRequest(c.Request) || c.GetHeader("Origin") != "" || c.GetHeader("Cookie") != "" {
			h.fail(c, apperror.ErrForbidden)
			return
		}
		if unsafeMethod(c.Request.Method) {
			media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
			if err != nil || media != "application/json" {
				h.fail(c, apperror.ErrInvalid)
				return
			}
		}
		limit := int64(32 << 10)
		if c.Request.URL.Path == "/agent/v1/metrics:push" {
			limit = 256 << 10
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	})
	r.GET("/api/v1/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.POST("/agent-enrollment/v1/enroll", func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			h.fail(c, apperror.ErrUnauthorized)
			return
		}
		var input agentproto.Enrollment
		if !h.decode(c, &input) {
			return
		}
		identity, err := service.Enroll(c.Request.Context(), issuer, token, input)
		if err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(200, identity)
	})
	authenticated := r.Group("/agent/v1", func(c *gin.Context) {
		cert, err := machineCertificate(c.Request)
		if err != nil {
			h.fail(c, apperror.ErrUnauthorized)
			return
		}
		principal, err := service.Authenticate(c.Request.Context(), issuer, cert)
		if err != nil {
			h.fail(c, err)
			return
		}
		c.Set("agent_principal", principal)
		c.Next()
	})
	principal := func(c *gin.Context) agents.Principal { return c.MustGet("agent_principal").(agents.Principal) }
	authenticated.POST("/heartbeat", func(c *gin.Context) {
		var input agentproto.Heartbeat
		if !h.decode(c, &input) {
			return
		}
		if err := service.Heartbeat(c.Request.Context(), principal(c), input); err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(200, gin.H{"status": principal(c).Agent.Status})
	})
	authenticated.POST("/metrics:push", func(c *gin.Context) {
		var input agentproto.Telemetry
		if !h.decode(c, &input) {
			return
		}
		if err := service.Telemetry(c.Request.Context(), principal(c), input); err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(200, gin.H{"persisted": true, "sequence": input.Sequence})
	})
	authenticated.POST("/certificates:renew", func(c *gin.Context) {
		var input agentproto.Renewal
		if !h.decode(c, &input) {
			return
		}
		identity, err := service.Renew(c.Request.Context(), issuer, principal(c), input)
		if err != nil {
			h.fail(c, err)
			return
		}
		c.JSON(200, identity)
	})
	return r
}
func machineCertificate(request *http.Request) (*x509.Certificate, error) {
	if request.TLS != nil {
		if len(request.TLS.PeerCertificates) == 0 {
			return nil, apperror.ErrUnauthorized
		}
		return request.TLS.PeerCertificates[0], nil
	}
	trusted, ok := request.Context().Value(gatewayConnectionKey{}).(bool)
	if !ok || !trusted || request.Header.Get("X-Agent-Verified") != "SUCCESS" {
		return nil, apperror.ErrUnauthorized
	}
	raw, err := url.QueryUnescape(request.Header.Get("X-Agent-Certificate"))
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode([]byte(raw))
	if block == nil || len(rest) != 0 || block.Type != "CERTIFICATE" {
		return nil, errors.New("invalid forwarded machine certificate")
	}
	return x509.ParseCertificate(block.Bytes)
}
