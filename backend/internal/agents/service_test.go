package agents

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/agentproto"
	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

func testIssuer(t *testing.T) *Issuer {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test machine CA"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(365 * 24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := NewIssuer(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}))
	if err != nil {
		t.Fatal(err)
	}
	return issuer
}
func testRequest(t *testing.T, bundle agentproto.Bundle) agentproto.Enrollment {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		t.Fatal(err)
	}
	source := agentproto.Source{Kind: "machine_id", Digest: agentproto.Digest([]byte(uuid.NewString()))}
	return agentproto.Enrollment{Protocol: 1, RequestID: uuid.NewString(), InstallationID: uuid.NewString(), AgentID: agentproto.Fingerprint(bundle.Namespace, source, bundle.CloudAccountID, bundle.Region), Source: source, CSR: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: raw})), Hostname: "server-one", Platform: "linux", Architecture: "amd64", AgentVersion: "0.1.0"}
}
func certificate(t *testing.T, identity agentproto.Identity) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode([]byte(identity.Certificate))
	if block == nil {
		t.Fatal("missing certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}
func TestEnrollmentConfirmationTelemetryRevocationAndRebind(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	q := dbgen.New(pool)
	iam, err := identity.NewService(pool, authorization.NewService(q))
	if err != nil {
		t.Fatal(err)
	}
	password := uuid.NewString()
	if err := iam.Bootstrap(ctx, password); err != nil {
		t.Fatal(err)
	}
	_, session, err := iam.Login(ctx, identity.LoginInput{Username: "admin", Password: password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	admin, department := session.User.ID, session.User.DepartmentID
	assets := cmdb.NewService(pool)
	asset, err := assets.SaveAsset(ctx, admin, uuid.NewString(), "", cmdb.AssetInput{Code: "agent-host", Name: "Agent 主机", TypeVersionID: "00000000-0000-4001-8000-000000000003", DepartmentID: department, Environment: "development", Status: "registered", Attributes: map[string]any{}, Reason: "Agent 测试"})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(pool, PublicConfig{EnrollmentOrigin: "https://enroll.example", AgentOrigin: "https://agent.example"})
	issuer := testIssuer(t)
	bundle, err := service.CreateEnrollment(ctx, admin, uuid.NewString(), asset, EnrollmentInput{Version: 1, Reason: "受控安装"})
	if err != nil {
		t.Fatal(err)
	}
	input := testRequest(t, bundle)
	wrongIdentity := input
	wrongIdentity.AgentID = agentproto.Fingerprint(uuid.NewString(), input.Source, "", "")
	if _, err := service.Enroll(ctx, issuer, bundle.Token, wrongIdentity); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("mismatched machine fingerprint accepted", err)
	}
	registered, err := service.Enroll(ctx, issuer, bundle.Token, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := service.Enroll(ctx, issuer, bundle.Token, input)
	if err != nil || replay.Certificate != registered.Certificate {
		t.Fatal("registration replay changed identity", err)
	}
	changed := input
	changed.RequestID = uuid.NewString()
	if _, err := service.Enroll(ctx, issuer, bundle.Token, changed); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("one-use token changed identity", err)
	}
	if err := assets.SetDeleted(ctx, admin, uuid.NewString(), asset, "尝试删除已注册主机", 1, true); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("live machine identity did not protect asset deletion", err)
	}
	principal, err := service.Authenticate(ctx, issuer, certificate(t, registered))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(ctx, testIssuer(t), certificate(t, registered)); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("foreign CA authenticated a machine", err)
	}
	if _, err := service.Renew(ctx, issuer, principal, agentproto.Renewal{Protocol: 1, RequestID: uuid.NewString(), CSR: input.CSR}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("premature certificate renewal accepted", err)
	}
	otherKey := testRequest(t, bundle)
	if _, err := service.Renew(ctx, issuer, principal, agentproto.Renewal{Protocol: 1, RequestID: uuid.NewString(), CSR: otherKey.CSR}); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("renewal silently replaced machine key", err)
	}
	sample := agentproto.Telemetry{Protocol: 1, BootID: uuid.NewString(), Sequence: 1, CollectedAt: time.Now().UTC(), Samples: []agentproto.Sample{{Name: "host_memory_total_bytes", Value: 1024}}, Errors: []string{}}
	if err := service.Telemetry(ctx, principal, sample); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("unconfirmed machine submitted metrics", err)
	}
	if err := service.Heartbeat(ctx, principal, agentproto.Heartbeat{Protocol: 1, Hostname: "host-one", AgentVersion: "0.1.0"}); err != nil {
		t.Fatal(err)
	}
	pending, err := service.AssetAgent(ctx, admin, asset)
	if err != nil || pending.Status != "PENDING" {
		t.Fatal("missing pending binding", err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT reject_agent_confirm CHECK(action<>'agent.confirm') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	if err := service.SetStatus(ctx, admin, uuid.NewString(), asset, "confirm", StatusInput{Version: pending.Version, Reason: "核验"}); err == nil {
		t.Fatal("confirmation escaped audit failure")
	}
	pending, err = service.AssetAgent(ctx, admin, asset)
	if err != nil || pending.Status != "PENDING" {
		t.Fatal("confirmation not rolled back", err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_events DROP CONSTRAINT reject_agent_confirm`); err != nil {
		t.Fatal(err)
	}
	if err := service.SetStatus(ctx, admin, uuid.NewString(), asset, "confirm", StatusInput{Version: pending.Version, Reason: "已现场核对"}); err != nil {
		t.Fatal(err)
	}
	if err := service.Telemetry(ctx, principal, sample); err != nil {
		t.Fatal(err)
	}
	if err := service.Telemetry(ctx, principal, sample); err != nil {
		t.Fatal("sample replay failed", err)
	}
	corrupt := sample
	corrupt.Samples = []agentproto.Sample{{Name: "host_memory_total_bytes", Value: 2048}}
	if err := service.Telemetry(ctx, principal, corrupt); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("same sequence changed sample", err)
	}
	latest, err := service.Latest(ctx, admin, asset)
	if err != nil || latest.Sample == nil || latest.Stale || latest.Sample.Samples[0].Value != 1024 {
		t.Fatal("latest snapshot invalid", err)
	}
	peer, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "agent-peer", DisplayName: "同部门无对象授权", DepartmentID: department, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "agent-reader", Name: "监控读取", Permissions: []string{"agent.read", "agent.metrics.read", "agent.enroll", "cmdb.asset.read"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: peer.ID, ScopeKind: "department", DepartmentID: department}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AssetAgent(ctx, peer.ID, asset); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("Agent metadata leaked without object grant", err)
	}
	if _, err := service.Latest(ctx, peer.ID, asset); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("metrics leaked without object grant", err)
	}
	list, err := service.List(ctx, peer.ID)
	if err != nil || len(list) != 0 {
		t.Fatal("Agent list leaked", err)
	}
	if _, err := assets.GrantResource(ctx, admin, uuid.NewString(), "asset", asset, cmdb.GrantInput{UserID: peer.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Latest(ctx, peer.ID, asset); err != nil {
		t.Fatal("granted reader denied", err)
	}
	active, err := service.AssetAgent(ctx, admin, asset)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetStatus(ctx, admin, uuid.NewString(), asset, "revoke", StatusInput{Version: active.Version, Reason: "服务器重装"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(ctx, issuer, certificate(t, registered)); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("revoked credential authenticated", err)
	}
	if err := service.Telemetry(ctx, principal, sample); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("in-flight principal bypassed revocation", err)
	}
	bundle, err = service.CreateEnrollment(ctx, admin, uuid.NewString(), asset, EnrollmentInput{Version: 1, Reason: "明确重新安装", AllowRebind: true})
	if err != nil {
		t.Fatal(err)
	}
	replacement := testRequest(t, bundle)
	replacement.Source = input.Source
	replacement.AgentID = input.AgentID
	next, err := service.Enroll(ctx, issuer, bundle.Token, replacement)
	if err != nil || next.IdentityEpoch != registered.IdentityEpoch+1 {
		t.Fatal("identity epoch did not advance", err)
	}
	if _, err := service.Authenticate(ctx, issuer, certificate(t, registered)); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("old epoch recovered access", err)
	}
	replacementAgent, err := service.AssetAgent(ctx, admin, asset)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetStatus(ctx, admin, uuid.NewString(), asset, "confirm", StatusInput{Version: replacementAgent.Version, Reason: "核对重装身份"}); err != nil {
		t.Fatal(err)
	}
	nextPrincipal, err := service.Authenticate(ctx, issuer, certificate(t, next))
	if err != nil {
		t.Fatal(err)
	}
	sample.CollectedAt = time.Now().UTC()
	if err := service.Telemetry(ctx, nextPrincipal, sample); err != nil {
		t.Fatal("reinstall reused kernel boot ID but lost monitoring", err)
	}
	latest, err = service.Latest(ctx, admin, asset)
	if err != nil || latest.Sample == nil {
		t.Fatal("old epoch cursor hid reinstall metrics", err)
	}

}
