package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

func TestDepartmentScopesAndAuditRollback(t *testing.T) {
	pool := testdb.Open(t)
	ctx := context.Background()
	auth := authorization.NewService(dbgen.New(pool))
	s, err := NewService(pool, auth)
	if err != nil {
		t.Fatal(err)
	}
	password := randomToken()
	if err = s.Bootstrap(ctx, password); err != nil {
		t.Fatal(err)
	}
	if err = s.Bootstrap(ctx, password); err == nil {
		t.Fatal("bootstrap must not reset existing users")
	}
	if err = s.BootstrapIfEmpty(ctx, randomToken()); err != nil {
		t.Fatal("repeat Compose deployment must preserve existing accounts")
	}
	token, session, err := s.Login(ctx, LoginInput{Username: "admin", Password: password}, "source-admin", uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	admin := session.User.ID
	a, err := s.CreateDepartment(ctx, admin, uuid.NewString(), CreateDepartmentInput{Name: "开发一部"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateDepartment(ctx, admin, uuid.NewString(), CreateDepartmentInput{Name: "开发二部"})
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := s.CreateUser(ctx, admin, uuid.NewString(), CreateUserInput{Username: "viewer", DisplayName: "部门查看员", DepartmentID: a.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range []struct{ permission, department string }{{"iam.user.read", a.ID}, {"iam.user.create", b.ID}} {
		role := uuid.NewString()
		if _, err = pool.Exec(ctx, "INSERT INTO roles(id,code,name) VALUES($1,$2,'test')", role, role); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, "INSERT INTO role_permissions(role_id,permission) VALUES($1,$2)", role, binding.permission); err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, "INSERT INTO role_bindings(id,user_id,role_id,scope_kind,department_id) VALUES($1,$2,$3,'department',$4)", uuid.NewString(), viewer.ID, role, binding.department); err != nil {
			t.Fatal(err)
		}
	}
	users, total, err := s.Users(ctx, viewer.ID, 1, 20)
	if err != nil || total != 1 || len(users) != 1 || users[0].ID != viewer.ID {
		t.Fatalf("department read isolation failed: total=%d err=%v", total, err)
	}
	_, err = s.CreateUser(ctx, viewer.ID, uuid.NewString(), CreateUserInput{Username: "forbidden", DisplayName: "越权", DepartmentID: a.ID, Password: password})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("read scope must not expand create scope")
	}
	_, err = s.CreateUser(ctx, viewer.ID, uuid.NewString(), CreateUserInput{Username: "permitted", DisplayName: "授权范围", DepartmentID: b.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}

	child, err := s.CreateDepartment(ctx, admin, uuid.NewString(), CreateDepartmentInput{Name: "开发一组", ParentID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	treeRole := uuid.NewString()
	if _, err = pool.Exec(ctx, "INSERT INTO roles(id,code,name) VALUES($1,$2,'tree')", treeRole, treeRole); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO role_permissions(role_id,permission) VALUES($1,'iam.department.read')", treeRole); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO role_bindings(id,user_id,role_id,scope_kind,department_id) VALUES($1,$2,$3,'department_tree',$4)", uuid.NewString(), viewer.ID, treeRole, a.ID); err != nil {
		t.Fatal(err)
	}
	departments, err := s.Departments(ctx, viewer.ID)
	if err != nil || len(departments) != 2 {
		t.Fatal("department tree scope must include its descendants")
	}
	foundChild := false
	for _, department := range departments {
		if department.ID == child.ID {
			foundChild = true
		}
	}
	if !foundChild {
		t.Fatal("descendant missing from tree scope")
	}
	if _, err = pool.Exec(ctx, "UPDATE role_bindings SET expires_at=now()-interval '1 second' WHERE user_id=$1", viewer.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Users(ctx, viewer.ID, 1, 20); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("expired bindings must stop authorizing immediately")
	}
	// The audit sink is deliberately failed inside this isolated test schema.
	if _, err = pool.Exec(ctx, "ALTER TABLE audit_events ADD CONSTRAINT fail_audit CHECK(action <> 'iam.department.create') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateDepartment(ctx, admin, uuid.NewString(), CreateDepartmentInput{Name: "必须回滚"})
	if err == nil {
		t.Fatal("audit failure must roll back business write")
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM departments WHERE name='必须回滚'").Scan(&count); err != nil || count != 0 {
		t.Fatal("business row survived audit rollback")
	}
	if _, err = s.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE users SET active=false,auth_version=auth_version+1 WHERE id=$1", admin); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(ctx, token); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("disabled users must lose existing sessions immediately")
	}
}
