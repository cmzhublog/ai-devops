package identity

import (
	"context"
	"slices"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
)

func (s *Service) PermissionCatalog(ctx context.Context, actor string) ([]string, error) {
	if _, err := requireScope(ctx, s.authorization, actor, "iam.permission.read"); err != nil {
		return nil, err
	}
	return slices.Clone(authorization.Permissions), nil
}
func (s *Service) RoleDetail(ctx context.Context, actor, id string) (Role, error) {
	if !validID(id) {
		return Role{}, apperror.ErrInvalid
	}
	if _, err := requireScope(ctx, s.authorization, actor, "iam.role.read"); err != nil {
		return Role{}, err
	}
	r, err := s.queries.FindRole(ctx, id)
	if err != nil {
		return Role{}, classifyWrite(err)
	}
	permissions, err := s.queries.RolePermissions(ctx, id)
	if err != nil {
		return Role{}, err
	}
	return Role{ID: r.ID, Code: r.Code, Name: r.Name, Permissions: permissions, Version: r.Version, Builtin: r.Builtin}, nil
}
func (s *Service) SaveRole(ctx context.Context, actor, requestID, id string, input RoleInput) (string, error) {
	creating := id == ""
	action := "iam.role.update"
	if creating {
		id = uuid.NewString()
		action = "iam.role.create"
	}
	input.Name = strings.TrimSpace(input.Name)
	if !validID(id) || !usernamePattern.MatchString(input.Code) || !validName(input.Name) || len(input.Permissions) > len(authorization.Permissions) || (!creating && input.Version < 1) {
		return "", apperror.ErrInvalid
	}
	err := s.manage(ctx, actor, requestID, action, id, func(q *dbgen.Queries, auth *authorization.Service, _ authorization.Scope) error {
		for _, permission := range input.Permissions {
			if !slices.Contains(authorization.Permissions, permission) {
				return apperror.ErrInvalid
			}
			owned, err := auth.ScopeFor(ctx, actor, permission)
			if err != nil {
				return err
			}
			if !owned.All {
				return apperror.ErrForbidden
			}
		}
		affected := []string{}
		if creating {
			if input.Code == "platform_admin" {
				return apperror.ErrProtected
			}
			if err := q.InsertRole(ctx, dbgen.InsertRoleParams{ID: id, Code: input.Code, Name: input.Name}); err != nil {
				return err
			}
		} else {
			r, err := q.FindRole(ctx, id)
			if err != nil {
				return err
			}
			if r.Builtin {
				return apperror.ErrProtected
			}
			if r.Code != input.Code {
				return apperror.ErrInvalid
			}
			// Removing permissions also requires ownership of the old definition.
			old, err := q.RolePermissions(ctx, id)
			if err != nil {
				return err
			}
			for _, permission := range old {
				scope, err := auth.ScopeFor(ctx, actor, permission)
				if err != nil {
					return err
				}
				if !scope.All {
					return apperror.ErrForbidden
				}
			}
			affected, err = q.EffectiveRoleUsers(ctx, id)
			if err != nil {
				return err
			}
			if _, err := q.UpdateRole(ctx, dbgen.UpdateRoleParams{ID: id, Name: input.Name, Version: input.Version}); err != nil {
				return conflictOnMissingVersion(err)
			}
			if err := q.ClearRolePermissions(ctx, id); err != nil {
				return err
			}
		}
		slices.Sort(input.Permissions)
		for _, permission := range slices.Compact(input.Permissions) {
			if err := q.AddRolePermission(ctx, dbgen.AddRolePermissionParams{ID: id, Permission: permission}); err != nil {
				return err
			}
		}
		return invalidateUsers(ctx, q, affected)
	})
	return id, err
}
func (s *Service) DeleteRole(ctx context.Context, actor, requestID, id string, version int32) error {
	if !validID(id) {
		return apperror.ErrInvalid
	}
	return s.manage(ctx, actor, requestID, "iam.role.delete", id, func(q *dbgen.Queries, _ *authorization.Service, _ authorization.Scope) error {
		r, err := q.FindRole(ctx, id)
		if err != nil {
			return err
		}
		if r.Builtin {
			return apperror.ErrProtected
		}
		if err := checkVersion(r.Version, version); err != nil {
			return err
		}
		count, err := q.RoleBindingCount(ctx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return apperror.ErrProtected
		}
		if err := q.ClearRolePermissions(ctx, id); err != nil {
			return err
		}
		return q.DeleteRole(ctx, id)
	})
}

func (s *Service) Groups(ctx context.Context, actor string) ([]Group, error) {
	if _, err := requireScope(ctx, s.authorization, actor, "iam.group.read"); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	items := []Group{}
	for _, r := range rows {
		items = append(items, Group{ID: r.ID, Code: r.Code, Name: r.Name, Version: r.Version, MemberIDs: r.MemberIds})
	}
	return items, nil
}
func (s *Service) GroupDetail(ctx context.Context, actor, id string) (Group, error) {
	if !validID(id) {
		return Group{}, apperror.ErrInvalid
	}
	items, err := s.Groups(ctx, actor)
	if err != nil {
		return Group{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return Group{}, apperror.ErrNotFound
}
func (s *Service) SaveGroup(ctx context.Context, actor, requestID, id string, input GroupInput) (string, error) {
	creating := id == ""
	action := "iam.group.update"
	if creating {
		id = uuid.NewString()
		action = "iam.group.create"
	}
	input.Name = strings.TrimSpace(input.Name)
	if !validID(id) || !usernamePattern.MatchString(input.Code) || !validName(input.Name) || len(input.MemberIDs) > 500 || (!creating && input.Version < 1) {
		return "", apperror.ErrInvalid
	}
	err := s.manage(ctx, actor, requestID, action, id, func(q *dbgen.Queries, auth *authorization.Service, _ authorization.Scope) error {
		affected := slices.Clone(input.MemberIDs)
		if creating {
			if err := q.InsertGroup(ctx, dbgen.InsertGroupParams{ID: id, Code: input.Code, Name: input.Name}); err != nil {
				return err
			}
		} else {
			group, err := q.FindGroup(ctx, id)
			if err != nil {
				return err
			}
			if group.Code != input.Code {
				return apperror.ErrInvalid
			}
			bindings, err := q.ListManagementBindings(ctx)
			if err != nil {
				return err
			}
			for _, b := range bindings {
				if b.SubjectType == "group" && b.SubjectID == id {
					if err := checkGrant(ctx, q, auth, actor, bindingFromRow(b).BindingInput); err != nil {
						return err
					}
				}
			}
			old, err := q.GroupMembers(ctx, id)
			if err != nil {
				return err
			}
			affected = append(affected, old...)
			if _, err := q.UpdateGroup(ctx, dbgen.UpdateGroupParams{ID: id, Name: input.Name, Version: input.Version}); err != nil {
				return conflictOnMissingVersion(err)
			}
			if err := q.ClearGroupMembers(ctx, id); err != nil {
				return err
			}
		}
		slices.Sort(input.MemberIDs)
		for _, member := range slices.Compact(input.MemberIDs) {
			if !validID(member) {
				return apperror.ErrInvalid
			}
			if _, err := q.FindManagedUser(ctx, member); err != nil {
				return err
			}
			if err := q.AddGroupMember(ctx, dbgen.AddGroupMemberParams{ID: id, UserID: member}); err != nil {
				return err
			}
		}
		return invalidateUsers(ctx, q, affected)
	})
	return id, err
}
func (s *Service) DeleteGroup(ctx context.Context, actor, requestID, id string, version int32) error {
	if !validID(id) {
		return apperror.ErrInvalid
	}
	return s.manage(ctx, actor, requestID, "iam.group.delete", id, func(q *dbgen.Queries, _ *authorization.Service, _ authorization.Scope) error {
		group, err := q.FindGroup(ctx, id)
		if err != nil {
			return err
		}
		if err := checkVersion(group.Version, version); err != nil {
			return err
		}
		count, err := q.GroupBindingCount(ctx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return apperror.ErrProtected
		}
		if err := q.ClearGroupMembers(ctx, id); err != nil {
			return err
		}
		return q.DeleteGroup(ctx, id)
	})
}
