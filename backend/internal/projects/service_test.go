package projects

import (
	"context"
	"errors"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

func TestProjectFieldErrorsAndEligibleOwnerFiltering(t *testing.T) {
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
	originalDepartment := session.User.DepartmentID
	department, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "项目部门"})
	if err != nil {
		t.Fatal(err)
	}
	group, err := iam.SaveGroup(ctx, admin, uuid.NewString(), "", identity.GroupInput{Code: "project-support", Name: "支持组", MemberIDs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(pool)
	input := Input{Code: "th_project", Name: " 泰国项目 ", DepartmentID: department.ID, OwnerID: admin, SupportGroupID: group, Environment: "development"}
	assertField := func(err error, field string) {
		t.Helper()
		var validation *apperror.ValidationError
		if !errors.As(err, &validation) || validation.Fields[field] == "" {
			t.Fatalf("expected field %s, got %v", field, err)
		}
	}
	_, err = s.Save(ctx, admin, uuid.NewString(), "", input)
	if !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("department mismatch must fail", err)
	}
	assertField(err, "owner_id")
	var validation *apperror.ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 1 {
		t.Fatal("valid code must not be blamed for owner mismatch")
	}
	rows, err := s.List(ctx, admin)
	if err != nil || len(rows) != 0 {
		t.Fatal("invalid owner created a project", err)
	}
	input.DepartmentID = originalDepartment
	id, err := s.Save(ctx, admin, uuid.NewString(), "", input)
	if err != nil {
		t.Fatal("valid underscore code and matching owner must create project", err)
	}
	rows, err = s.List(ctx, admin)
	if err != nil || rows[0].Name != "泰国项目" {
		t.Fatal("project name not normalized", err)
	}
	_, err = s.Save(ctx, admin, uuid.NewString(), "", input)
	if !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("duplicate code must conflict", err)
	}
	assertField(err, "code")
	malformed := Input{Code: "泰国 项目", Name: " ", Environment: "unknown", Archived: true}
	_, err = s.Save(ctx, admin, uuid.NewString(), "", malformed)
	assertField(err, "code")
	assertField(err, "name")
	assertField(err, "department_id")
	assertField(err, "owner_id")
	assertField(err, "support_group_id")
	assertField(err, "environment")
	assertField(err, "archived")
	input.Version = 1
	input.Name = "修改后项目"
	if _, err := s.Save(ctx, admin, uuid.NewString(), id, input); err != nil {
		t.Fatal(err)
	}
	_, err = s.Save(ctx, admin, uuid.NewString(), id, input)
	if !errors.Is(err, apperror.ErrConflict) {
		t.Fatal(err)
	}
	assertField(err, "version")

	if _, err := cmdb.NewService(pool).SaveAsset(ctx, admin, uuid.NewString(), "", cmdb.AssetInput{Code: "project-dependent", Name: "项目关联资产", TypeVersionID: "00000000-0000-4001-8000-000000000003", DepartmentID: originalDepartment, ProjectID: id, Environment: "development", Status: "registered", Attributes: map[string]any{}, Reason: "引用保护验证"}); err != nil {
		t.Fatal(err)
	}
	locked := input
	locked.Version = 2
	locked.Environment = "production"
	_, err = s.Save(ctx, admin, uuid.NewString(), id, locked)
	if !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("referenced environment must remain protected", err)
	}
	assertField(err, "environment")
	createUser := func(name string) identity.User {
		t.Helper()
		user, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: name, DisplayName: name, DepartmentID: department.ID, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	eligible := createUser("eligible-owner")
	inactive := createUser("inactive-owner")
	active := false
	if err := iam.UpdateUser(ctx, admin, uuid.NewString(), inactive.ID, identity.UpdateUserInput{DisplayName: inactive.DisplayName, DepartmentID: department.ID, Active: &active, Version: 1}); err != nil {
		t.Fatal(err)
	}
	input.Code = "another-project"
	input.DepartmentID = department.ID
	input.OwnerID = inactive.ID
	_, err = s.Save(ctx, admin, uuid.NewString(), "", input)
	assertField(err, "owner_id")
	users, total, err := iam.SearchUsersFiltered(ctx, admin, 1, 100, "", identity.UserFilter{DepartmentID: department.ID, ActiveOnly: true})
	if err != nil || total != 1 || len(users) != 1 || users[0].ID != eligible.ID {
		t.Fatal("owner selector did not filter active users in department", err)
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "project-reader", Name: "读取用户", Permissions: []string{"iam.user.read"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: eligible.ID, ScopeKind: "department", DepartmentID: department.ID}); err != nil {
		t.Fatal(err)
	}
	users, total, err = iam.SearchUsersFiltered(ctx, eligible.ID, 1, 100, "", identity.UserFilter{DepartmentID: originalDepartment, ActiveOnly: true})
	if err != nil || total != 0 || len(users) != 0 {
		t.Fatal("department filter bypassed caller scope", err)
	}
}
