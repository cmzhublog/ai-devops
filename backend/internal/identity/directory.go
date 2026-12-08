package identity

import (
	"context"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"golang.org/x/crypto/bcrypt"
)

func (s *Service) UserDetail(ctx context.Context, actor, id string) (UserRecord, error) {
	if !validID(id) {
		return UserRecord{}, apperror.ErrInvalid
	}
	scope, err := s.require(ctx, actor, "iam.user.read")
	if err != nil {
		return UserRecord{}, err
	}
	r, err := s.queries.FindManagedUser(ctx, id)
	if err != nil {
		return UserRecord{}, classifyWrite(err)
	}
	if !scope.Contains(r.DepartmentID) {
		return UserRecord{}, apperror.ErrForbidden
	}
	return UserRecord{User: User{ID: r.ID, Username: r.Username, DisplayName: r.DisplayName, DepartmentID: r.DepartmentID}, DepartmentName: r.DepartmentName, IdentitySource: r.IdentitySource, Active: r.Active, Version: r.Version}, nil
}
func (s *Service) UpdateUser(ctx context.Context, actor, requestID, id string, input UpdateUserInput) error {
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if !validID(id) || !validID(input.DepartmentID) || !validName(input.DisplayName) || input.Active == nil || input.Version < 1 {
		return apperror.ErrInvalid
	}
	passwordHash := ""
	if input.Password != "" {
		if len(input.Password) < 12 || len(input.Password) > 72 {
			return apperror.ErrInvalid
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), 12)
		if err != nil {
			return err
		}
		passwordHash = string(hash)
	}
	return s.manage(ctx, actor, requestID, "iam.user.update", id, func(q *dbgen.Queries, auth *authorization.Service, scope authorization.Scope) error {
		u, err := q.FindManagedUser(ctx, id)
		if err != nil {
			return err
		}
		sourceInfo, err := q.FindUserSource(ctx, id)
		if err != nil {
			return err
		}
		if sourceInfo.IdentitySource == "ldap" && input.Password != "" {
			return apperror.ErrProtected
		}
		if !scope.Contains(u.DepartmentID) || !scope.Contains(input.DepartmentID) {
			return apperror.ErrForbidden
		}
		if actor == id && !*input.Active {
			return apperror.ErrProtected
		}
		if err := protectUser(ctx, auth, actor, id); err != nil {
			return err
		}
		if err := checkUserPlacement(ctx, q, auth, actor, id, input.DepartmentID); err != nil {
			return err
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		_, err = q.UpdateManagedUser(ctx, dbgen.UpdateManagedUserParams{ID: id, DisplayName: input.DisplayName, DepartmentID: input.DepartmentID, Active: *input.Active, PasswordHash: passwordHash, Version: input.Version})
		if err != nil {
			return conflictOnMissingVersion(err)
		}
		return q.RevokeUserSessions(ctx, id)
	})
}
func (s *Service) DeleteUser(ctx context.Context, actor, requestID, id string, version int32) error {
	if !validID(id) || version < 1 {
		return apperror.ErrInvalid
	}
	return s.manage(ctx, actor, requestID, "iam.user.delete", id, func(q *dbgen.Queries, auth *authorization.Service, scope authorization.Scope) error {
		u, err := q.FindManagedUser(ctx, id)
		if err != nil {
			return err
		}
		if !scope.Contains(u.DepartmentID) {
			return apperror.ErrForbidden
		}
		if actor == id {
			return apperror.ErrProtected
		}
		if err := protectUser(ctx, auth, actor, id); err != nil {
			return err
		}
		if _, err := q.SoftDeleteUser(ctx, dbgen.SoftDeleteUserParams{ID: id, Version: version}); err != nil {
			return conflictOnMissingVersion(err)
		}
		return q.RevokeUserSessions(ctx, id)
	})
}

func (s *Service) DepartmentDetail(ctx context.Context, actor, id string) (Department, error) {
	if !validID(id) {
		return Department{}, apperror.ErrInvalid
	}
	scope, err := s.require(ctx, actor, "iam.department.read")
	if err != nil {
		return Department{}, err
	}
	if !scope.Contains(id) {
		return Department{}, apperror.ErrForbidden
	}
	r, err := s.queries.FindManagedDepartment(ctx, id)
	if err != nil {
		return Department{}, classifyWrite(err)
	}
	return Department{ID: r.ID, Name: r.Name, ParentID: r.ParentID, Version: r.Version}, nil
}
func (s *Service) UpdateDepartment(ctx context.Context, actor, requestID, id string, input UpdateDepartmentInput) error {
	input.Name = strings.TrimSpace(input.Name)
	if !validID(id) || !validName(input.Name) || input.Version < 1 || (input.ParentID != "" && !validID(input.ParentID)) {
		return apperror.ErrInvalid
	}
	return s.manage(ctx, actor, requestID, "iam.department.update", id, func(q *dbgen.Queries, auth *authorization.Service, scope authorization.Scope) error {
		old, err := q.FindManagedDepartment(ctx, id)
		if err != nil {
			return err
		}
		if !scope.Contains(id) {
			return apperror.ErrForbidden
		}
		// Moving a subtree changes inherited grants; only a global manager can do it.
		if old.ParentID != input.ParentID && !scope.All {
			return apperror.ErrForbidden
		}
		if old.ParentID != input.ParentID {
			for _, permission := range authorization.Permissions {
				owned, err := auth.ScopeFor(ctx, actor, permission)
				if err != nil {
					return err
				}
				if !owned.All {
					return apperror.ErrForbidden
				}
			}
		}
		if input.ParentID != "" {
			if _, err := q.FindManagedDepartment(ctx, input.ParentID); err != nil {
				return err
			}
			descendants, err := q.ExpandDepartment(ctx, id)
			if err != nil {
				return err
			}
			for _, child := range descendants {
				if child == input.ParentID {
					return apperror.ErrInvalid
				}
			}
		}
		if _, err := q.UpdateManagedDepartment(ctx, dbgen.UpdateManagedDepartmentParams{ID: id, Name: input.Name, ParentID: input.ParentID, Version: input.Version}); err != nil {
			return conflictOnMissingVersion(err)
		}
		if old.ParentID != input.ParentID {
			if err := q.ResetDepartmentClosure(ctx); err != nil {
				return err
			}
			if err := q.RebuildDepartmentClosure(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Service) DeleteDepartment(ctx context.Context, actor, requestID, id string, version int32) error {
	if !validID(id) || version < 1 {
		return apperror.ErrInvalid
	}
	return s.manage(ctx, actor, requestID, "iam.department.delete", id, func(q *dbgen.Queries, _ *authorization.Service, scope authorization.Scope) error {
		if !scope.Contains(id) {
			return apperror.ErrForbidden
		}
		if _, err := q.FindManagedDepartment(ctx, id); err != nil {
			return err
		}
		count, err := q.DepartmentReferenceCount(ctx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return apperror.ErrProtected
		}
		_, err = q.SoftDeleteDepartment(ctx, dbgen.SoftDeleteDepartmentParams{ID: id, Version: version})
		return conflictOnMissingVersion(err)
	})
}
