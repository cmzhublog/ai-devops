package agents

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var hostnamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,253}$`)
var versionPattern = regexp.MustCompile(`^[a-zA-Z0-9._+-]{1,40}$`)

func (s *Service) Enroll(ctx context.Context, issuer *Issuer, token string, input agentproto.Enrollment) (agentproto.Identity, error) {
	if len(token) != 43 || input.Protocol != agentproto.Version || !access.ID(input.RequestID) || !access.ID(input.InstallationID) || !agentproto.ValidSource(input.Source) || len(input.CSR) > 8192 || !hostnamePattern.MatchString(input.Hostname) || !versionPattern.MatchString(input.AgentVersion) || input.Platform != "linux" || (input.Architecture != "amd64" && input.Architecture != "arm64") {
		return agentproto.Identity{}, apperror.ErrInvalid
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return agentproto.Identity{}, err
	}
	digest := agentproto.Digest(raw)
	var result agentproto.Identity
	err = access.Classify(pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		enrollment, err := q.AgentEnrollmentByToken(ctx, agentproto.Digest([]byte(token)))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if enrollment.ConsumedAt.Valid {
			if enrollment.RequestID != input.RequestID || enrollment.CsrDigest != digest {
				return apperror.ErrConflict
			}
			if err := json.Unmarshal(enrollment.Response, &result); err != nil {
				return err
			}
			current, err := q.FindAssetAgent(ctx, enrollment.AssetID)
			if err != nil {
				return err
			}
			if current.Status == "REVOKED" || current.IdentityEpoch != result.IdentityEpoch || !time.Now().Before(result.ExpiresAt) {
				return apperror.ErrUnauthorized
			}
			return nil
		}
		if !time.Now().Before(enrollment.ExpiresAt.Time) {
			return apperror.ErrUnauthorized
		}
		asset, err := assetFor(ctx, q, enrollment.ActorID, "agent.enroll", enrollment.AssetID)
		if err != nil {
			return err
		}
		if err := access.Version(asset.Version, enrollment.AssetVersion); err != nil {
			return err
		}
		if asset.ExternalID != "" && asset.CloudAccountID == "" {
			return apperror.ErrProtected
		}
		if asset.CloudAccountID != "" {
			if input.Source.Kind != "ecs" || input.Source.Digest != agentproto.Digest([]byte(asset.ExternalID)) {
				return apperror.InvalidFields(map[string]string{"source": "实例来源与目标 ECS 不一致"})
			}
		} else if input.Source.Kind == "ecs" {
			return apperror.ErrInvalid
		}
		namespace, err := q.AgentNamespace(ctx)
		if err != nil {
			return err
		}
		if agentproto.Fingerprint(namespace, input.Source, asset.CloudAccountID, asset.Region) != input.AgentID {
			return apperror.ErrInvalid
		}
		csr, err := ParseCSR(input.CSR)
		if err != nil {
			return apperror.ErrInvalid
		}
		pk, epoch := uuid.NewString(), int32(1)
		old, err := q.FindAssetAgent(ctx, enrollment.AssetID)
		if err == nil {
			if old.Status != "REVOKED" || !enrollment.AllowRebind {
				return apperror.ErrConflict
			}
			if _, err := assetFor(ctx, q, enrollment.ActorID, "agent.rebind", enrollment.AssetID); err != nil {
				return err
			}
			pk, epoch = old.ID, old.IdentityEpoch+1
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		certificate, cert, err := issuer.Sign(csr, input.AgentID)
		if err != nil {
			return err
		}
		if err := q.SaveRegisteredAgent(ctx, dbgen.SaveRegisteredAgentParams{ID: pk, AssetID: asset.ID, AgentID: input.AgentID, InstallationID: input.InstallationID, IdentityEpoch: epoch, SourceKind: input.Source.Kind, SourceDigest: input.Source.Digest, Hostname: input.Hostname, Platform: input.Platform, Architecture: input.Architecture, AgentVersion: input.AgentVersion}); err != nil {
			return err
		}
		if err := q.ClearAgentTelemetrySessions(ctx, pk); err != nil {
			return err
		}
		if err := saveCredential(ctx, q, pk, epoch, input.RequestID, certificate, cert); err != nil {
			return err
		}
		result = agentproto.Identity{AgentID: input.AgentID, AssetID: asset.ID, IdentityEpoch: epoch, Certificate: certificate, ExpiresAt: cert.NotAfter}
		response, err := json.Marshal(result)
		if err != nil {
			return err
		}
		if err := q.ConsumeAgentEnrollment(ctx, dbgen.ConsumeAgentEnrollmentParams{ID: enrollment.ID, RequestID: input.RequestID, CsrDigest: pgtype.Text{String: digest, Valid: true}, Response: response}); err != nil {
			return err
		}
		if err := q.InsertAgentEvent(ctx, dbgen.InsertAgentEventParams{ID: uuid.NewString(), AgentPk: pk, ActorID: enrollment.ActorID, EventType: "registered", Reason: "服务器注册，等待管理员核验绑定"}); err != nil {
			return err
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: enrollment.ActorID, RequestID: input.RequestID, Action: "agent.register", ObjectID: asset.ID})
	}))
	return result, err
}
func saveCredential(ctx context.Context, q *dbgen.Queries, pk string, epoch int32, request, certificate string, cert *x509.Certificate) error {
	return q.InsertAgentCredential(ctx, dbgen.InsertAgentCredentialParams{Serial: cert.SerialNumber.Text(16), AgentPk: pk, IdentityEpoch: epoch, Fingerprint: agentproto.Digest(cert.Raw), Certificate: certificate, RequestID: request, ExpiresAt: pgtype.Timestamptz{Time: cert.NotAfter, Valid: true}})
}

type Principal struct {
	Certificate *x509.Certificate
	Agent       dbgen.FindAgentCredentialRow
}

func (s *Service) Authenticate(ctx context.Context, issuer *Issuer, cert *x509.Certificate) (Principal, error) {
	if cert == nil || issuer.Verify(cert) != nil {
		return Principal{}, apperror.ErrUnauthorized
	}
	row, err := s.q.FindAgentCredential(ctx, cert.SerialNumber.Text(16))
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, apperror.ErrUnauthorized
	}
	if err != nil {
		return Principal{}, err
	}
	if row.Fingerprint != agentproto.Digest(cert.Raw) || row.Status == "REVOKED" || row.IdentityEpoch != row.CurrentEpoch || row.DeletedAt.Valid || !time.Now().Before(row.ExpiresAt.Time) {
		return Principal{}, apperror.ErrUnauthorized
	}
	attempts, err := s.q.TakeRateLimit(ctx, agentproto.Digest([]byte("agent:"+row.AgentPk)))
	if err != nil {
		return Principal{}, err
	}
	if attempts > 120 {
		return Principal{}, apperror.ErrRateLimited
	}
	return Principal{Certificate: cert, Agent: row}, nil
}
func (s *Service) Renew(ctx context.Context, issuer *Issuer, principal Principal, input agentproto.Renewal) (agentproto.Identity, error) {
	if input.Protocol != agentproto.Version || !access.ID(input.RequestID) || len(input.CSR) > 8192 {
		return agentproto.Identity{}, apperror.ErrInvalid
	}
	csr, err := ParseCSR(input.CSR)
	if err != nil {
		return agentproto.Identity{}, apperror.ErrInvalid
	}
	oldKey, err := x509.MarshalPKIXPublicKey(principal.Certificate.PublicKey)
	if err != nil {
		return agentproto.Identity{}, err
	}
	newKey, err := x509.MarshalPKIXPublicKey(csr.PublicKey)
	if err != nil {
		return agentproto.Identity{}, err
	}
	if agentproto.Digest(oldKey) != agentproto.Digest(newKey) {
		return agentproto.Identity{}, apperror.ErrForbidden
	}
	result := agentproto.Identity{AgentID: principal.Agent.AgentID, AssetID: principal.Agent.AssetID, IdentityEpoch: principal.Agent.CurrentEpoch}
	err = access.Classify(pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		current, err := q.FindAgentCredential(ctx, principal.Agent.Serial)
		if err != nil {
			return err
		}
		if current.Status == "REVOKED" || current.CurrentEpoch != principal.Agent.CurrentEpoch || current.DeletedAt.Valid {
			return apperror.ErrUnauthorized
		}
		old, err := q.FindAgentRenewal(ctx, dbgen.FindAgentRenewalParams{AgentPk: current.AgentPk, RequestID: input.RequestID, IdentityEpoch: current.CurrentEpoch})
		if err == nil {
			result.Certificate = old.Certificate
			result.ExpiresAt = old.ExpiresAt.Time
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if time.Until(principal.Certificate.NotAfter) > 8*time.Hour {
			return apperror.ErrConflict
		}
		certificate, cert, err := issuer.Sign(csr, current.AgentID)
		if err != nil {
			return err
		}
		if err := saveCredential(ctx, q, current.AgentPk, current.CurrentEpoch, input.RequestID, certificate, cert); err != nil {
			return err
		}
		result.Certificate = certificate
		result.ExpiresAt = cert.NotAfter
		return nil
	}))
	return result, err
}
func (s *Service) Heartbeat(ctx context.Context, p Principal, input agentproto.Heartbeat) error {
	if input.Protocol != agentproto.Version || !hostnamePattern.MatchString(input.Hostname) || !versionPattern.MatchString(input.AgentVersion) {
		return apperror.ErrInvalid
	}
	return s.machineWrite(ctx, p, func(q *dbgen.Queries) error {
		return q.AgentHeartbeat(ctx, dbgen.AgentHeartbeatParams{ID: p.Agent.AgentPk, Hostname: input.Hostname, AgentVersion: input.AgentVersion})
	})
}
func (s *Service) machineWrite(ctx context.Context, p Principal, write func(*dbgen.Queries) error) error {
	return access.Classify(pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		current, err := q.FindAgentCredential(ctx, p.Agent.Serial)
		if err != nil {
			return err
		}
		if current.Status == "REVOKED" || current.CurrentEpoch != p.Agent.CurrentEpoch || current.DeletedAt.Valid {
			return apperror.ErrUnauthorized
		}
		return write(q)
	}))
}
func (s *Service) Telemetry(ctx context.Context, p Principal, input agentproto.Telemetry) error {
	if !access.ID(input.BootID) || agentproto.ValidateTelemetry(input, time.Now()) != nil {
		return apperror.ErrInvalid
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	digest := agentproto.Digest(raw)
	return s.machineWrite(ctx, p, func(q *dbgen.Queries) error {
		current, err := q.FindAgentCredential(ctx, p.Agent.Serial)
		if err != nil {
			return err
		}
		if current.Status != "ACTIVE" {
			return apperror.ProtectedFields(map[string]string{"agent": "等待管理员确认绑定，暂不接收监控"})
		}
		session, err := q.FindAgentTelemetrySession(ctx, dbgen.FindAgentTelemetrySessionParams{AgentPk: p.Agent.AgentPk, BootID: input.BootID})
		if err == nil {
			if input.Sequence < session.LastSequence {
				return nil
			}
			if input.Sequence == session.LastSequence {
				if session.LastDigest != digest {
					return apperror.ErrConflict
				}
				return nil
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := q.SaveAgentTelemetrySession(ctx, dbgen.SaveAgentTelemetrySessionParams{AgentPk: p.Agent.AgentPk, BootID: input.BootID, Sequence: input.Sequence, Digest: digest}); err != nil {
			return err
		}
		if err := q.SetAgentLatestSample(ctx, dbgen.SetAgentLatestSampleParams{ID: p.Agent.AgentPk, LatestSample: raw, LatestCollectedAt: pgtype.Timestamptz{Time: input.CollectedAt, Valid: true}}); err != nil {
			return err
		}
		return q.PruneAgentTelemetrySessions(ctx, p.Agent.AgentPk)
	})
}
