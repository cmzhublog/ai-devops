package cloudsync

import (
	"context"
	"errors"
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
	account, err := s.SaveAccount(ctx, actor, uuid.NewString(), "", AccountInput{Code: "aliyun-test", Name: "测试账号", CredentialReference: "cloud-readonly", DepartmentID: department, ProjectID: project, Region: "cn-hangzhou", Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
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
	asset.Metadata["business_owner"] = "人工业务负责人"
	asset.Reason = "业务信息维护"
	if _, err := assets.SaveAsset(ctx, actor, uuid.NewString(), asset.ID, asset.AssetInput); err != nil {
		t.Fatal(err)
	}
	registry["ecs"] = discoveryFunc(func(context.Context, extension.DiscoveryScope, int32) (extension.DiscoveryPage, error) {
		return extension.DiscoveryPage{Resources: []extension.DiscoveredResource{{ExternalID: "i-one", Name: "云端重命名", Attributes: map[string]any{"instance_id": "i-one", "cpu": float64(4)}}}}, nil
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
}
