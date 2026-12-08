package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/google/uuid"
)

type testDirectory struct {
	subject   string
	password  string
	available bool
}

func (d *testDirectory) Lookup(context.Context, string) (DirectoryUser, error) {
	if !d.available {
		return DirectoryUser{}, errors.New("unavailable")
	}
	return DirectoryUser{Subject: d.subject, DisplayName: "Directory User"}, nil
}
func (d *testDirectory) Authenticate(_ context.Context, _ string, password, subject string) error {
	if !d.available || password != d.password || subject != d.subject {
		return errors.New("invalid")
	}
	return nil
}
func TestDirectoryProvisioningNeverFallsBackOrAutoGrants(t *testing.T) {
	s, admin, _ := managementFixture(t)
	ctx := context.Background()
	departments, err := s.Departments(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	provider := &testDirectory{subject: "immutable-directory-id", password: uuid.NewString(), available: true}
	s.SetDirectory(provider)
	user, err := s.CreateDirectoryUser(ctx, admin, uuid.NewString(), DirectoryUserInput{Username: "directory-user", DepartmentID: departments[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	_, session, err := s.Login(ctx, LoginInput{Username: user.Username, Password: provider.password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	caps, err := s.authorization.Capabilities(ctx, session.User.ID)
	if err != nil || len(caps) != 0 {
		t.Fatal("directory provisioning granted implicit access", err)
	}
	provider.subject = "reused-login-name"
	if _, _, err := s.Login(ctx, LoginInput{Username: user.Username, Password: provider.password}, uuid.NewString(), uuid.NewString()); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("directory username reuse took over old identity", err)
	}
	provider.subject = "immutable-directory-id"
	provider.available = false
	if _, _, err := s.Login(ctx, LoginInput{Username: user.Username, Password: provider.password}, uuid.NewString(), uuid.NewString()); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatal("directory outage fell back to local authentication", err)
	}

	roles, err := s.Roles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Builtin {
			if _, err := s.SaveBinding(ctx, admin, uuid.NewString(), "", BindingInput{RoleID: role.ID, SubjectType: "user", SubjectID: user.ID, ScopeKind: "all"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.DeleteUser(ctx, user.ID, uuid.NewString(), admin, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("LDAP administrator removed the last local emergency administrator", err)
	}
	active := true
	if err := s.UpdateUser(ctx, admin, uuid.NewString(), user.ID, UpdateUserInput{DisplayName: "Directory User", DepartmentID: user.DepartmentID, Active: &active, Password: uuid.NewString(), Version: 1}); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("local reset changed LDAP authentication", err)
	}
}
