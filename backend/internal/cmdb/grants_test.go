package cmdb

import (
	"context"
	"errors"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/cmzhublog/ai-devops/backend/internal/projects"
	"github.com/google/uuid"
)

func TestResourceGrantsIntersectDepartmentAndFilterEveryRead(t *testing.T) {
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
	admin := session.User.ID
	department, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "授权部门"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "其他部门"})
	if err != nil {
		t.Fatal(err)
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "resource-reader", Name: "资源读取", Permissions: []string{"project.read", "cmdb.asset.read", "cmdb.asset.export", "cmdb.ip.read", "cmdb.group.read"}})
	if err != nil {
		t.Fatal(err)
	}
	user, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "resource-user", DisplayName: "读取人", DepartmentID: department.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	peer, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "resource-peer", DisplayName: "同部门其他人", DepartmentID: department.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{user.ID, peer.ID} {
		if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: id, ScopeKind: "department", DepartmentID: department.ID}); err != nil {
			t.Fatal(err)
		}
	}
	group, err := iam.SaveGroup(ctx, admin, uuid.NewString(), "", identity.GroupInput{Code: "resource-team", Name: "项目组", MemberIDs: []string{user.ID}})
	if err != nil {
		t.Fatal(err)
	}
	support, err := iam.SaveGroup(ctx, admin, uuid.NewString(), "", identity.GroupInput{Code: "resource-ops", Name: "运维", MemberIDs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	projectService := projects.NewService(pool)
	project, err := projectService.Save(ctx, admin, uuid.NewString(), "", projects.Input{Code: "granted-project", Name: "受控项目", DepartmentID: department.ID, OwnerID: user.ID, SupportGroupID: support, Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	assets := NewService(pool)
	create := func(code, dept, project string) string {
		t.Helper()
		id, err := assets.SaveAsset(ctx, admin, uuid.NewString(), "", AssetInput{Code: code, Name: code, DepartmentID: dept, ProjectID: project, TypeVersionID: "00000000-0000-4001-8000-000000000003", Environment: "development", Status: "registered", Attributes: map[string]any{}, Reason: "授权测试"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	assigned := create("granted-server", department.ID, project)
	hidden := create("hidden-pool", department.ID, "")
	outside := create("outside-server", other.ID, "")
	assertVisible := func(actor string, total int64) {
		t.Helper()
		for _, export := range []bool{false, true} {
			page, err := assets.Assets(ctx, actor, Filter{Page: 1, PageSize: 100}, export)
			if err != nil || page.Total != total || int64(len(page.Items)) != total {
				t.Fatalf("visibility count=%d want=%d err=%v", page.Total, total, err)
			}
		}
	}
	assertVisible(user.ID, 0)
	if _, err := assets.Asset(ctx, user.ID, assigned); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("department or owner label granted implicit access", err)
	}
	grant, err := assets.GrantResource(ctx, admin, uuid.NewString(), "project", project, GrantInput{GroupID: group})
	if err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 1)
	assertVisible(peer.ID, 0)
	visibleProjects, err := projectService.List(ctx, user.ID)
	if err != nil || len(visibleProjects) != 1 {
		t.Fatal("project grant missing", err)
	}
	if _, err := assets.Asset(ctx, user.ID, hidden); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("pool leaked", err)
	}
	if _, err := assets.History(ctx, user.ID, hidden); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("hidden history leaked", err)
	}
	if _, err := assets.GrantResource(ctx, user.ID, uuid.NewString(), "asset", hidden, GrantInput{UserID: user.ID}); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("self grant allowed", err)
	}
	if _, err := assets.GrantResource(ctx, admin, uuid.NewString(), "asset", outside, GrantInput{UserID: user.ID}); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("cross-department grant accepted", err)
	}
	if _, err := assets.GrantResource(ctx, admin, uuid.NewString(), "asset", outside, GrantInput{GroupID: group}); err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 1)
	if _, err := assets.Asset(ctx, user.ID, outside); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("object grant widened department", err)
	}
	for index, asset := range []string{assigned, hidden} {
		if _, err := assets.SaveIP(ctx, admin, uuid.NewString(), "", IPInput{NetworkSpace: "default", Address: []string{"10.0.0.1", "10.0.0.2"}[index], DepartmentID: department.ID, AssetID: asset}); err != nil {
			t.Fatal(err)
		}
	}
	ips, err := assets.IPs(ctx, user.ID)
	if err != nil || len(ips) != 1 || ips[0].AssetID != assigned {
		t.Fatal("IP list leaked hidden asset", err)
	}
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), group, identity.GroupInput{Code: "resource-team", Name: "项目组", MemberIDs: []string{}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 0)
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), group, identity.GroupInput{Code: "resource-team", Name: "项目组", MemberIDs: []string{user.ID}, Version: 2}); err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 1)
	if err := assets.RevokeResource(ctx, admin, uuid.NewString(), "project", project, grant); err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 0)
	direct, err := assets.GrantResource(ctx, admin, uuid.NewString(), "asset", hidden, GrantInput{UserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 1)
	if _, err := pool.Exec(ctx, "UPDATE resource_grants SET expires_at=now()-interval '1 second' WHERE id=$1", direct); err != nil {
		t.Fatal(err)
	}
	assertVisible(user.ID, 0)
}
