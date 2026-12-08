package identity

import (
	"context"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
)

// Directory verifies an external identity; permissions remain local and explicit.
type Directory interface {
	Lookup(context.Context, string) (DirectoryUser, error)
	Authenticate(context.Context, string, string, string) error
}
type DirectoryUser struct {
	Subject     string
	DisplayName string
}
type DirectoryUserInput struct {
	Username     string `json:"username"`
	DepartmentID string `json:"department_id"`
}

func (s *Service) SetDirectory(provider Directory) { s.directory = provider }
func (s *Service) DirectoryEnabled() bool          { return s.directory != nil }
func (s *Service) CreateDirectoryUser(ctx context.Context, actor, requestID string, input DirectoryUserInput) (User, error) {
	if s.directory == nil {
		return User{}, apperror.ErrProtected
	}
	scope, err := s.require(ctx, actor, "iam.user.create")
	if err != nil {
		return User{}, err
	}
	if !usernamePattern.MatchString(input.Username) || !validID(input.DepartmentID) {
		return User{}, apperror.ErrInvalid
	}
	if !scope.Contains(input.DepartmentID) {
		return User{}, apperror.ErrForbidden
	}
	profile, err := s.directory.Lookup(ctx, input.Username)
	if err != nil {
		return User{}, apperror.ErrUnauthorized
	}
	profile.DisplayName = strings.TrimSpace(profile.DisplayName)
	if !validName(profile.DisplayName) || profile.Subject == "" || len(profile.Subject) > 1024 {
		return User{}, apperror.ErrInvalid
	}
	id := uuid.NewString()
	err = s.manage(ctx, actor, requestID, "iam.user.create", id, func(q *dbgen.Queries, auth *authorization.Service, scope authorization.Scope) error {
		if !scope.Contains(input.DepartmentID) {
			return apperror.ErrForbidden
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		if err := checkUserPlacement(ctx, q, auth, actor, id, input.DepartmentID); err != nil {
			return err
		}
		if err := q.InsertUser(ctx, dbgen.InsertUserParams{ID: id, Username: input.Username, DisplayName: profile.DisplayName, DepartmentID: input.DepartmentID, PasswordHash: string(s.dummyHash)}); err != nil {
			return err
		}
		return q.SetUserDirectorySource(ctx, dbgen.SetUserDirectorySourceParams{ID: id, Subject: profile.Subject})
	})
	return User{ID: id, Username: input.Username, DisplayName: profile.DisplayName, DepartmentID: input.DepartmentID}, err
}
