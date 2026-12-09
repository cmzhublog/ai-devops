package cloudsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/secretbox"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/extension"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/cmzhublog/ai-devops/backend/internal/projects"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type discoveryFunc func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error)

func (f discoveryFunc) Discover(ctx context.Context, scope extension.DiscoveryScope, page int32) (extension.DiscoveryPage, error) {
	return f(ctx, scope, page)
}
func TestCloudPreviewFencingMergeAndMissingSafety(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	iam, err := identity.NewService(pool, authorization.NewService(dbgen.New(pool)))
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
	actor := session.User.ID
	department := session.User.DepartmentID
	group, err := iam.SaveGroup(ctx, actor, uuid.NewString(), "", identity.GroupInput{Code: "cloud-ops", Name: "Cloud Ops", MemberIDs: []string{actor}})
	if err != nil {
		t.Fatal(err)
	}
	project, err := projects.NewService(pool).Save(ctx, actor, uuid.NewString(), "", projects.Input{Code: "cloud-project", Name: "云项目", DepartmentID: department, OwnerID: actor, SupportGroupID: group, Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(pool)
	account, err := s.SaveAccount(ctx, actor, uuid.NewString(), "", AccountInput{Code: "aliyun-test", Name: "测试账号", CredentialReference: "cloud-readonly", DepartmentID: department, ProjectID: project, Region: "cn-hangzhou", Environment: "development", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	verifyStoredCredentials(t, ctx, pool, actor, department, project, s)
	registry := extension.CloudRegistry{"ecs": discoveryFunc(func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error) {
		return extension.DiscoveryPage{Resources: []extension.DiscoveredResource{{ExternalID: "i-one", Name: "云资源", Attributes: map[string]any{"instance_id": "i-one", "cpu": float64(2)}}}}, nil
	})}
	enqueue := func() string {
		t.Helper()
		id, err := s.Enqueue(ctx, actor, uuid.NewString(), account, "ecs")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	job := enqueue()
	if _, err := s.Enqueue(ctx, actor, uuid.NewString(), account, "ecs"); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("concurrent scope job allowed", err)
	}
	if err := ProcessOne(ctx, pool, registry); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Preview(ctx, actor, job, 1)
	if err != nil || len(preview.Items) != 1 {
		t.Fatal("preview missing", err)
	}
	jobs, err := s.Jobs(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(ctx, actor, uuid.NewString(), job, jobs[0].Version, []string{preview.Items[0].ID}); err != nil {
		t.Fatal(err)
	}
	identityRow, err := s.q.FindExternalResource(ctx, dbgen.FindExternalResourceParams{AccountID: account, TypeCode: "ecs", ExternalID: "i-one"})
	if err != nil {
		t.Fatal(err)
	}
	assets := cmdb.NewService(pool)
	asset, err := assets.Asset(ctx, actor, identityRow.AssetID)
	if err != nil {
		t.Fatal(err)
	}

	if asset.CloudAccountName != "测试账号" || asset.CloudAccountCode != "aliyun-test" {
		t.Fatal("imported asset is missing its cloud account name")
	}
	if _, err := s.SaveAccount(ctx, actor, uuid.NewString(), account, AccountInput{Code: "aliyun-test", Name: "更新后的云账号", CredentialReference: "cloud-readonly", DepartmentID: department, ProjectID: project, Region: "cn-hangzhou", Environment: "development", Enabled: true, Version: 1}); err != nil {
		t.Fatal(err)
	}
	renamed, err := assets.Asset(ctx, actor, asset.ID)
	if err != nil || renamed.CloudAccountName != "更新后的云账号" || renamed.Version != asset.Version {
		t.Fatal("account rename did not update provenance without rewriting asset", err)
	}
	for _, export := range []bool{false, true} {
		page, err := assets.Assets(ctx, actor, cmdb.Filter{Page: 1, PageSize: 100, Search: asset.Code}, export)
		if err != nil || len(page.Items) != 1 || page.Items[0].CloudAccountName != "更新后的云账号" {
			t.Fatal("list/export omitted cloud account name", err)
		}
	}
	spoofID, err := assets.SaveAsset(ctx, actor, uuid.NewString(), "", cmdb.AssetInput{Code: "manual-cloud-label", Name: "手动记录", TypeVersionID: asset.TypeVersionID, DepartmentID: department, ProjectID: project, Environment: "development", Status: "registered", Attributes: map[string]any{"instance_id": "i-manual", "cloud_account": "aliyun-test"}, Reason: "来源校验"})
	if err != nil {
		t.Fatal(err)
	}
	spoof, err := assets.Asset(ctx, actor, spoofID)
	if err != nil || spoof.CloudAccountName != "" || spoof.CloudAccountCode != "" {
		t.Fatal("manual asset forged trusted cloud provenance", err)
	}
	// Simulate a pre-upgrade cloud asset using the original immutable ECS schema.
	if _, err := pool.Exec(ctx, "UPDATE assets SET type_version_id='00000000-0000-4001-8000-000000000001' WHERE id=$1", asset.ID); err != nil {
		t.Fatal(err)
	}
	asset.TypeVersionID = "00000000-0000-4001-8000-000000000001"
	asset.Metadata["business_owner"] = "人工业务负责人"
	asset.Reason = "业务信息维护"
	if _, err := assets.SaveAsset(ctx, actor, uuid.NewString(), asset.ID, asset.AssetInput); err != nil {
		t.Fatal(err)
	}
	registry["ecs"] = discoveryFunc(func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error) {
		return extension.DiscoveryPage{Resources: []extension.DiscoveredResource{{ExternalID: "i-one", Name: "云端重命名", Attributes: map[string]any{"instance_id": "i-one", "cpu": float64(4), "private_ips": []string{"10.0.0.8"}, "public_ips": []string{}, "eip_addresses": []string{"192.0.2.8"}, "ipv6_addresses": []string{}}}}}, nil
	})
	job = enqueue()
	if err := ProcessOne(ctx, pool, registry); err != nil {
		t.Fatal(err)
	}
	preview, err = s.Preview(ctx, actor, job, 1)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err = s.Jobs(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(ctx, actor, uuid.NewString(), job, jobs[0].Version, []string{preview.Items[0].ID}); err != nil {
		t.Fatal(err)
	}
	updated, err := assets.Asset(ctx, actor, asset.ID)
	if err != nil || updated.Metadata["business_owner"] != "人工业务负责人" || updated.Attributes["cpu"] != float64(4) || updated.Name != "云资源" {
		t.Fatal("cloud update overwrote business-owned fields", err)
	}
	if updated.TypeVersionID != "00000000-0000-4002-8000-000000000001" {
		t.Fatal("legacy ECS model was not upgraded during confirmed apply")
	}
	private, ok := updated.Attributes["private_ips"].([]any)
	if !ok || len(private) != 1 || private[0] != "10.0.0.8" {
		t.Fatal("confirmed cloud IP was not persisted")
	}
	// Lost leases fence old workers even when the provider eventually returns.
	registry["ecs"] = discoveryFunc(func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error) {
		_, err := pool.Exec(ctx, `UPDATE cloud_sync_jobs SET fencing_token=fencing_token+1,lease_until=now()-interval '1 second' WHERE status='RUNNING'`)
		return extension.DiscoveryPage{}, err
	})
	stale := enqueue()
	if err := ProcessOne(ctx, pool, registry); err != nil {
		t.Fatal(err)
	}
	row, err := s.q.FindCloudJob(ctx, stale)
	if err != nil || row.Status != "RUNNING" {
		t.Fatal("stale lease published completion", err)
	}
	if err := s.Cancel(ctx, actor, uuid.NewString(), stale, row.Version); err != nil {
		t.Fatal(err)
	}
	// Failed pages do not count as absence.
	registry["ecs"] = discoveryFunc(func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error) {
		return extension.DiscoveryPage{}, extension.ErrCredentialsUnavailable
	})
	failed := enqueue()
	if err := ProcessOne(ctx, pool, registry); err != nil {
		t.Fatal(err)
	}
	row, err = s.q.FindCloudJob(ctx, failed)
	if err != nil || row.Status != "FAILED" {
		t.Fatal("missing credentials not failed closed", err)
	}
	identityRow, err = s.q.FindExternalResource(ctx, dbgen.FindExternalResourceParams{AccountID: account, TypeCode: "ecs", ExternalID: "i-one"})
	if err != nil || identityRow.MissingRounds != 0 {
		t.Fatal("failed discovery marked resource missing", err)
	}
	// Three successful empty full snapshots flag quality only, never retire CMDB.
	registry["ecs"] = discoveryFunc(func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error) {
		return extension.DiscoveryPage{Resources: []extension.DiscoveredResource{}}, nil
	})
	for range 3 {
		enqueue()
		if err := ProcessOne(ctx, pool, registry); err != nil {
			t.Fatal(err)
		}
	}
	identityRow, err = s.q.FindExternalResource(ctx, dbgen.FindExternalResourceParams{AccountID: account, TypeCode: "ecs", ExternalID: "i-one"})
	if err != nil || identityRow.MissingRounds != 3 {
		t.Fatal("full-snapshot quality tracking failed", err)
	}
	updated, err = assets.Asset(ctx, actor, asset.ID)
	if err != nil || updated.DeletedAt != nil || updated.Status != "registered" {
		t.Fatal("cloud absence silently retired resource", err)
	}
	// Reconciliation preserves personal allocation and trusted cloud provenance.
	if _, err := pool.Exec(ctx, "UPDATE assets SET project_id=NULL,owner_id=$1,version=version+1 WHERE id=$2", actor, asset.ID); err != nil {
		t.Fatal(err)
	}
	personal, err := assets.Asset(ctx, actor, asset.ID)
	if err != nil || personal.CloudAccountName != "更新后的云账号" {
		t.Fatal("cloud source lost after allocation", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = assets.ApplyCloud(ctx, tx, actor, asset.ID, personal.Name, "ecs", department, project, "development", map[string]any{"instance_id": "i-one"}, personal.Version)
	if err != nil {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	personal, err = assets.Asset(ctx, actor, asset.ID)
	if err != nil || personal.OwnerID != actor || personal.ProjectID != "" || personal.CloudAccountName != "更新后的云账号" {
		t.Fatal("cloud sync overwrote personal allocation", err)
	}

}

func verifyStoredCredentials(t *testing.T, ctx context.Context, pool *pgxpool.Pool, actor, department, project string, withoutKey *Service) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "keyring.json")
	raw, err := json.Marshal(map[string]any{"active": "test", "keys": map[string]string{"test": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	vault, err := secretbox.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServiceWithCredentials(pool, vault)
	input := AccountInput{Code: "encrypted-account", Name: "加密凭据账号", AccessKeyID: "TestAccessKeyID0001", AccessKeySecret: "TestSecret0000000001", DepartmentID: department, ProjectID: project, Region: "cn-hangzhou", Environment: "development", Enabled: true}
	if _, err := withoutKey.SaveAccount(ctx, actor, uuid.NewString(), "", input); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("unconfigured key must block plaintext storage", err)
	}
	id, err := s.SaveAccount(ctx, actor, uuid.NewString(), "", input)
	if err != nil {
		t.Fatal(err)
	}
	q := dbgen.New(pool)
	row, err := q.FindCloudCredentials(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if row.SecretCiphertext == input.AccessKeySecret || strings.Contains(row.SecretCiphertext, input.AccessKeySecret) || !strings.HasPrefix(row.SecretCiphertext, "v1:test:") {
		t.Fatal("SK not encrypted")
	}
	scope := extension.DiscoveryScope{AccountID: id}
	resolved, err := s.ResolveCredentials(ctx, scope)
	if err != nil || resolved.Secret != input.AccessKeySecret || resolved.ID != input.AccessKeyID {
		t.Fatal("worker cannot decrypt credentials")
	}
	list, err := s.Accounts(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	public, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(public), "access_key_secret") || strings.Contains(string(public), row.SecretCiphertext) || strings.Contains(string(public), input.AccessKeySecret) {
		t.Fatal("list leaked secret")
	}
	input.Version = 1
	input.AccessKeySecret = ""
	input.Name = "仅修改名称"
	if _, err := s.SaveAccount(ctx, actor, uuid.NewString(), id, input); err != nil {
		t.Fatal(err)
	}
	unchanged, err := q.FindCloudCredentials(ctx, id)
	if err != nil || unchanged.SecretCiphertext != row.SecretCiphertext {
		t.Fatal("blank SK did not preserve ciphertext")
	}
	input.Version = 2
	input.AccessKeyID = "TestAccessKeyID0002"
	if _, err := s.SaveAccount(ctx, actor, uuid.NewString(), id, input); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("AK change without SK accepted")
	}
	input.AccessKeySecret = "TestSecret0000000002"
	if _, err := s.SaveAccount(ctx, actor, uuid.NewString(), id, input); err != nil {
		t.Fatal(err)
	}
	input.Version = 2
	if _, err := s.SaveAccount(ctx, actor, uuid.NewString(), id, input); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("stale credentials update accepted")
	}
	resolved, err = s.ResolveCredentials(ctx, scope)
	if err != nil || resolved.Secret != input.AccessKeySecret {
		t.Fatal("worker did not see rotated credentials")
	}
	if _, err := withoutKey.ResolveCredentials(ctx, scope); !errors.Is(err, extension.ErrCredentialsUnavailable) {
		t.Fatal("missing key did not fail closed")
	}
	job, err := s.Enqueue(ctx, actor, uuid.NewString(), id, "ecs")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot []byte
	if err := pool.QueryRow(ctx, "SELECT account_snapshot FROM cloud_sync_jobs WHERE id=$1", job).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(snapshot), "access_key_secret") || strings.Contains(string(snapshot), input.AccessKeySecret) {
		t.Fatal("job snapshot leaked SK")
	}
	if err := s.Cancel(ctx, actor, uuid.NewString(), job, 1); err != nil {
		t.Fatal(err)
	}
	// Re-encrypting a secret under a different account binding cannot authenticate here.
	bad, err := vault.Seal(input.AccessKeySecret, "aliyun:other:"+input.AccessKeyID)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.SaveCloudCredentials(ctx, dbgen.SaveCloudCredentialsParams{AccountID: id, AccessKeyID: input.AccessKeyID, SecretCiphertext: bad}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveCredentials(ctx, scope); !errors.Is(err, extension.ErrCredentialsUnavailable) {
		t.Fatal("substituted credential accepted")
	}
	input.Version = 3
	input.Enabled = false
	input.AccessKeySecret = ""
	if _, err := s.SaveAccount(ctx, actor, uuid.NewString(), id, input); err != nil {
		t.Fatal(err)
	}
}
