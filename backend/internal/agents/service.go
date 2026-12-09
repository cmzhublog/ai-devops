// Package agents manages asset-scoped machine enrollment and monitoring.
package agents

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PublicConfig struct {
	EnrollmentOrigin string
	AgentOrigin      string
	ServerCA         string
}

func ValidOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}

type Service struct {
	pool   *pgxpool.Pool
	q      *dbgen.Queries
	public PublicConfig
}

func NewService(pool *pgxpool.Pool, public PublicConfig) *Service {
	return &Service{pool: pool, q: dbgen.New(pool), public: public}
}

type EnrollmentInput struct {
	Version     int32  `json:"version"`
	Reason      string `json:"reason"`
	AllowRebind bool   `json:"allow_rebind"`
}
type StatusInput struct {
	Version int32  `json:"version"`
	Reason  string `json:"reason"`
}
type Agent struct {
	ID             string     `json:"id"`
	AssetID        string     `json:"asset_id"`
	AgentID        string     `json:"agent_id"`
	InstallationID string     `json:"installation_id"`
	IdentityEpoch  int32      `json:"identity_epoch"`
	SourceKind     string     `json:"source_kind"`
	SourceDigest   string     `json:"source_digest"`
	Status         string     `json:"status"`
	Hostname       string     `json:"hostname"`
	Platform       string     `json:"platform"`
	Architecture   string     `json:"architecture"`
	AgentVersion   string     `json:"agent_version"`
	Version        int32      `json:"version"`
	LastSeen       *time.Time `json:"last_seen"`
	Online         bool       `json:"online"`
}

func fromRow(row dbgen.FindAssetAgentRow) Agent {
	out := Agent{ID: row.ID, AssetID: row.AssetID, AgentID: row.AgentID, InstallationID: row.InstallationID, IdentityEpoch: row.IdentityEpoch, SourceKind: row.SourceKind, SourceDigest: row.SourceDigest, Status: row.Status, Hostname: row.Hostname, Platform: row.Platform, Architecture: row.Architecture, AgentVersion: row.AgentVersion, Version: row.Version}
	if row.LastSeen.Valid {
		out.LastSeen = &row.LastSeen.Time
		out.Online = row.Status == "ACTIVE" && time.Since(row.LastSeen.Time) < 90*time.Second
	}
	return out
}
func assetFor(ctx context.Context, q *dbgen.Queries, actor, action, id string) (dbgen.AgentAssetRow, error) {
	if !access.ID(id) {
		return dbgen.AgentAssetRow{}, apperror.ErrInvalid
	}
	scope, err := access.Scope(ctx, q, actor, action)
	if err != nil {
		return dbgen.AgentAssetRow{}, err
	}
	read, err := access.Scope(ctx, q, actor, "cmdb.asset.read")
	if err != nil {
		return dbgen.AgentAssetRow{}, err
	}
	row, err := q.AgentAsset(ctx, id)
	if err != nil {
		return row, access.Classify(err)
	}
	if !scope.Contains(row.DepartmentID) || !read.Contains(row.DepartmentID) {
		return row, apperror.ErrForbidden
	}
	if err := access.Asset(ctx, q, actor, id); err != nil {
		return row, err
	}
	if row.DeletedAt.Valid {
		return row, apperror.ErrProtected
	}
	if row.TypeCode != "ecs" && row.TypeCode != "server" {
		return row, apperror.InvalidFields(map[string]string{"asset_id": "仅服务器或 ECS 资产可绑定主机 Agent"})
	}
	return row, nil
}
func (s *Service) AssetAgent(ctx context.Context, actor, id string) (*Agent, error) {
	if _, err := assetFor(ctx, s.q, actor, "agent.read", id); err != nil {
		return nil, err
	}
	row, err := s.q.FindAssetAgent(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := fromRow(row)
	return &out, nil
}
func (s *Service) List(ctx context.Context, actor string) ([]Agent, error) {
	scope, err := access.Scope(ctx, s.q, actor, "agent.read")
	if err != nil {
		return nil, err
	}
	read, err := access.Scope(ctx, s.q, actor, "cmdb.asset.read")
	if err != nil {
		return nil, err
	}
	// Intersect action scopes before querying; global read never widens a scoped Agent action.
	departments := scope.DepartmentIDs
	if scope.All {
		departments = read.DepartmentIDs
	} else if !read.All {
		departments = []string{}
		for _, id := range scope.DepartmentIDs {
			if read.Contains(id) {
				departments = append(departments, id)
			}
		}
	}
	rows, err := s.q.ListAgents(ctx, dbgen.ListAgentsParams{Actor: actor, AllScope: scope.All && read.All, Departments: departments})
	if err != nil {
		return nil, err
	}
	out := []Agent{}
	for _, row := range rows {
		out = append(out, fromRow(dbgen.FindAssetAgentRow(row)))
	}
	return out, nil
}
func (s *Service) CreateEnrollment(ctx context.Context, actor, requestID, id string, input EnrollmentInput) (agentproto.Bundle, error) {
	if !ValidOrigin(s.public.EnrollmentOrigin) || !ValidOrigin(s.public.AgentOrigin) {
		return agentproto.Bundle{}, apperror.ProtectedFields(map[string]string{"agent": "Agent 注册入口未配置"})
	}
	if input.Version < 1 || strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 500 {
		return agentproto.Bundle{}, apperror.InvalidFields(map[string]string{"reason": "请填写 1–500 字节注册原因，并刷新资产版本"})
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return agentproto.Bundle{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	out := agentproto.Bundle{AssetID: id, Protocol: agentproto.Version, EnrollmentOrigin: s.public.EnrollmentOrigin, AgentOrigin: s.public.AgentOrigin, Token: token, ServerCA: s.public.ServerCA, ExpiresAt: time.Now().UTC().Add(10 * time.Minute)}
	err := access.Write(ctx, s.pool, actor, requestID, "agent.enroll", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		asset, err := assetFor(ctx, q, actor, "agent.enroll", id)
		if err != nil {
			return err
		}
		if err := access.Version(asset.Version, input.Version); err != nil {
			return err
		}
		old, err := q.FindAssetAgent(ctx, id)
		if err == nil {
			if old.Status != "REVOKED" || !input.AllowRebind {
				return apperror.ProtectedFields(map[string]string{"agent": "已有 Agent；重装须先吊销旧身份，再明确勾选重新绑定"})
			}
			if _, err := assetFor(ctx, q, actor, "agent.rebind", id); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		count, err := q.PendingAssetEnrollmentCount(ctx, id)
		if err != nil {
			return err
		}
		if count >= 3 {
			return apperror.ErrRateLimited
		}
		out.Namespace, err = q.AgentNamespace(ctx)
		if err != nil {
			return err
		}
		if asset.CloudAccountID != "" {
			out.CloudAccountID = asset.CloudAccountID
			out.Region = asset.Region
		}
		if err := q.PruneExpiredAgentEnrollments(ctx); err != nil {
			return err
		}
		return q.CreateAgentEnrollment(ctx, dbgen.CreateAgentEnrollmentParams{ID: uuid.NewString(), AssetID: id, AssetVersion: asset.Version, TokenHash: agentproto.Digest([]byte(token)), AllowRebind: input.AllowRebind, ActorID: actor, Reason: strings.TrimSpace(input.Reason), ExpiresAt: pgtype.Timestamptz{Time: out.ExpiresAt, Valid: true}})
	})
	return out, err
}
func (s *Service) SetStatus(ctx context.Context, actor, requestID, id, operation string, input StatusInput) error {
	action, target := "agent.confirm", "ACTIVE"
	if operation == "revoke" {
		action, target = "agent.revoke", "REVOKED"
	} else if operation != "confirm" {
		return apperror.ErrInvalid
	}
	if strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 500 {
		return apperror.InvalidFields(map[string]string{"reason": "请填写 1–500 字节操作原因"})
	}
	return access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, _ authorization.Scope) error {
		if _, err := assetFor(ctx, q, actor, action, id); err != nil {
			return err
		}
		row, err := q.FindAssetAgent(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Version(row.Version, input.Version); err != nil {
			return err
		}
		if (operation == "confirm" && row.Status != "PENDING") || row.Status == "REVOKED" {
			return apperror.ErrConflict
		}
		if err := q.SetAgentStatus(ctx, dbgen.SetAgentStatusParams{ID: row.ID, Status: target}); err != nil {
			return err
		}
		return q.InsertAgentEvent(ctx, dbgen.InsertAgentEventParams{ID: uuid.NewString(), AgentPk: row.ID, ActorID: actor, EventType: operation, Reason: strings.TrimSpace(input.Reason)})
	})
}

type Latest struct {
	Sample *agentproto.Telemetry `json:"sample,omitempty"`
	Stale  bool                  `json:"stale"`
}

func (s *Service) Latest(ctx context.Context, actor, id string) (Latest, error) {
	if _, err := assetFor(ctx, s.q, actor, "agent.metrics.read", id); err != nil {
		return Latest{}, err
	}
	row, err := s.q.FindAssetAgent(ctx, id)
	if err != nil {
		return Latest{}, access.Classify(err)
	}
	out := Latest{Stale: true}
	if len(row.LatestSample) > 0 {
		var sample agentproto.Telemetry
		if err := json.Unmarshal(row.LatestSample, &sample); err != nil {
			return out, err
		}
		out.Sample = &sample
		out.Stale = row.Status != "ACTIVE" || !row.LastSeen.Valid || time.Since(row.LastSeen.Time) > 90*time.Second || time.Since(sample.CollectedAt) > 90*time.Second
	}
	return out, nil
}
