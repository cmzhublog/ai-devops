package identity

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

func managementFixture(t *testing.T) (*Service, string, string) {
	t.Helper()
	pool := testdb.Open(t)
	s, err := NewService(pool, authorization.NewService(dbgen.New(pool)))
	if err != nil {
		t.Fatal(err)
	}
	password := randomToken()
	if err := s.Bootstrap(context.Background(), password); err != nil {
		t.Fatal(err)
	}
	_, session, err := s.Login(context.Background(), LoginInput{Username: "admin", Password: password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	return s, session.User.ID, password
}
func mustDepartment(t *testing.T, s *Service, actor, name string) Department {
	t.Helper()
	d, err := s.CreateDepartment(context.Background(), actor, uuid.NewString(), CreateDepartmentInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func mustUser(t *testing.T, s *Service, actor, department, name, password string) User {
	t.Helper()
	u, err := s.CreateUser(context.Background(), actor, uuid.NewString(), CreateUserInput{Username: name, DisplayName: name, DepartmentID: department, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	return u
}
func mustRole(t *testing.T, s *Service, actor, code string, permissions []string) string {
	t.Helper()
	id, err := s.SaveRole(context.Background(), actor, uuid.NewString(), "", RoleInput{Code: code, Name: code, Permissions: permissions})
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func mustBinding(t *testing.T, s *Service, actor string, input BindingInput) string {
	t.Helper()
	id, err := s.SaveBinding(context.Background(), actor, uuid.NewString(), "", input)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDirectoryCRUDVersionsAndSessionRevocation(t *testing.T) {
	s, actor, password := managementFixture(t)
	ctx := context.Background()
	a := mustDepartment(t, s, actor, "开发一部")
	b := mustDepartment(t, s, actor, "开发二部")
	u := mustUser(t, s, actor, a.ID, "crud-user", password)
	token, _, err := s.Login(ctx, LoginInput{Username: u.Username, Password: password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	active := false
	input := UpdateUserInput{DisplayName: "新名称", DepartmentID: b.ID, Active: &active, Version: 1}
	if err := s.UpdateUser(ctx, actor, uuid.NewString(), u.ID, input); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("user update must revoke existing sessions")
	}
	if err := s.UpdateUser(ctx, actor, uuid.NewString(), u.ID, input); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("stale update must conflict")
	}
	detail, err := s.UserDetail(ctx, actor, u.ID)
	if err != nil || detail.Active || detail.Version != 2 || detail.DepartmentID != b.ID {
		t.Fatal("updated user not reflected")
	}
	if err := s.DeleteUser(ctx, actor, uuid.NewString(), u.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserDetail(ctx, actor, u.ID); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatal("deleted user remains visible")
	}
	if err := s.DeleteDepartment(ctx, actor, uuid.NewString(), b.ID, 1); err != nil {
		t.Fatal("retired user history should not prevent department retirement", err)
	}
	child, err := s.CreateDepartment(ctx, actor, uuid.NewString(), CreateDepartmentInput{Name: "子部门", ParentID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateDepartment(ctx, actor, uuid.NewString(), a.ID, UpdateDepartmentInput{CreateDepartmentInput: CreateDepartmentInput{Name: "cycle", ParentID: child.ID}, Version: 1}); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("department cycle must be rejected")
	}
	if err := s.DeleteDepartment(ctx, actor, uuid.NewString(), a.ID, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("parent department must retain child")
	}
	if err := s.DeleteDepartment(ctx, actor, uuid.NewString(), child.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateDepartment(ctx, actor, uuid.NewString(), a.ID, UpdateDepartmentInput{CreateDepartmentInput: CreateDepartmentInput{Name: "修改后的部门"}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteDepartment(ctx, actor, uuid.NewString(), a.ID, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, actor, uuid.NewString(), actor, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("self deletion must be rejected")
	}
}

func TestRoleGroupBindingCRUDAndBoundedDelegation(t *testing.T) {
	s, actor, password := managementFixture(t)
	ctx := context.Background()
	a := mustDepartment(t, s, actor, "授权部门")
	b := mustDepartment(t, s, actor, "隔离部门")
	u := mustUser(t, s, actor, a.ID, "group-user", password)
	limited := mustUser(t, s, actor, a.ID, "limited", password)
	reader := mustRole(t, s, actor, "reader", []string{"iam.user.read"})
	manager := mustRole(t, s, actor, "grant_manager", []string{"iam.binding.create", "iam.group.update", "iam.user.update", "iam.user.create"})
	mustBinding(t, s, actor, BindingInput{RoleID: manager, SubjectType: "user", SubjectID: limited.ID, ScopeKind: "all"})
	mustBinding(t, s, actor, BindingInput{RoleID: reader, SubjectType: "user", SubjectID: limited.ID, ScopeKind: "department", DepartmentID: a.ID})
	_, err := s.SaveBinding(ctx, limited.ID, uuid.NewString(), "", BindingInput{RoleID: reader, SubjectType: "user", SubjectID: u.ID, ScopeKind: "all"})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("delegator granted broader access than owned")
	}
	_, err = s.SaveBinding(ctx, limited.ID, uuid.NewString(), "", BindingInput{RoleID: reader, SubjectType: "user", SubjectID: u.ID, ScopeKind: "department", DepartmentID: b.ID})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("delegator granted access to another department")
	}
	direct := mustBinding(t, s, limited.ID, BindingInput{RoleID: reader, SubjectType: "user", SubjectID: u.ID, ScopeKind: "department", DepartmentID: a.ID})
	if err := s.DeleteRole(ctx, actor, uuid.NewString(), reader, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("bound role deletion must fail")
	}
	if _, err := s.SaveBinding(ctx, actor, uuid.NewString(), direct, BindingInput{RoleID: reader, SubjectType: "user", SubjectID: u.ID, ScopeKind: "department", DepartmentID: b.ID, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserDetail(ctx, u.ID, limited.ID); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("updated binding retained old department access")
	}
	if err := s.DeleteBinding(ctx, actor, uuid.NewString(), direct, 2); err != nil {
		t.Fatal(err)
	}
	group, err := s.SaveGroup(ctx, actor, uuid.NewString(), "", GroupInput{Code: "support", Name: "支持组", MemberIDs: []string{u.ID}})
	if err != nil {
		t.Fatal(err)
	}
	grant := mustBinding(t, s, actor, BindingInput{RoleID: reader, SubjectType: "group", SubjectID: group, ScopeKind: "all"})
	_, err = s.SaveGroup(ctx, limited.ID, uuid.NewString(), group, GroupInput{Code: "support", Name: "提权尝试", MemberIDs: []string{u.ID, limited.ID}, Version: 1})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("group membership change escalated authority")
	}
	if err := s.DeleteGroup(ctx, actor, uuid.NewString(), group, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("bound group deletion must fail")
	}
	if _, err := s.SaveGroup(ctx, actor, uuid.NewString(), group, GroupInput{Code: "support", Name: "新支持组", MemberIDs: []string{}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Users(ctx, u.ID, 1, 20); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("removed group member retained access")
	}
	if err := s.DeleteBinding(ctx, actor, uuid.NewString(), grant, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGroup(ctx, actor, uuid.NewString(), group, 2); err != nil {
		t.Fatal(err)
	}
	mustBinding(t, s, actor, BindingInput{RoleID: reader, SubjectType: "department", SubjectID: b.ID, ScopeKind: "all"})
	active := true
	err = s.UpdateUser(ctx, limited.ID, uuid.NewString(), limited.ID, UpdateUserInput{DisplayName: limited.DisplayName, DepartmentID: b.ID, Active: &active, Version: 1})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("department move activated privileges not owned by actor")
	}
	_, err = s.CreateUser(ctx, limited.ID, uuid.NewString(), CreateUserInput{Username: "creation-escalation", DisplayName: "提权尝试", DepartmentID: b.ID, Password: password})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("user creation activated department privileges not owned by actor")
	}
	unbound := mustRole(t, s, actor, "temporary", []string{})
	if _, err := s.SaveRole(ctx, actor, uuid.NewString(), unbound, RoleInput{Code: "temporary", Name: "修改角色", Permissions: []string{"iam.user.read"}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRole(ctx, actor, uuid.NewString(), unbound, 2); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentRemovalPreservesLastAdministrator(t *testing.T) {
	s, actor, password := managementFixture(t)
	ctx := context.Background()
	admin, err := s.UserDetail(ctx, actor, actor)
	if err != nil {
		t.Fatal(err)
	}
	other := mustUser(t, s, actor, admin.DepartmentID, "second-admin", password)
	roles, err := s.Roles(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	var roleID string
	for _, r := range roles {
		if r.Builtin {
			roleID = r.ID
		}
	}
	secondBinding := mustBinding(t, s, actor, BindingInput{RoleID: roleID, SubjectType: "user", SubjectID: other.ID, ScopeKind: "all"})
	bindings, err := s.Bindings(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	var firstBinding string
	for _, b := range bindings {
		if b.SubjectType == "user" && b.SubjectID == actor {
			firstBinding = b.ID
		}
	}
	var wait sync.WaitGroup
	results := make(chan error, 2)
	for _, pair := range [][2]string{{actor, firstBinding}, {other.ID, secondBinding}} {
		wait.Add(1)
		go func(actor, binding string) {
			defer wait.Done()
			results <- s.DeleteBinding(ctx, actor, uuid.NewString(), binding, 1)
		}(pair[0], pair[1])
	}
	wait.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, apperror.ErrProtected) && !errors.Is(err, apperror.ErrForbidden) {
			t.Fatal(err)
		}
	}
	count, err := s.queries.CountActiveAdministrators(ctx)
	if err != nil || count != 1 || success != 1 {
		t.Fatalf("last admin guard failed: count=%d successful removals=%d err=%v", count, success, err)
	}
}
