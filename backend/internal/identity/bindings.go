package identity

import (
	"context"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func bindingFromRow(r dbgen.ListManagementBindingsRow) Binding {
	var expires *time.Time
	if r.ExpiresAt.Valid {
		value := r.ExpiresAt.Time
		expires = &value
	}
	return Binding{ID: r.ID, RoleName: r.RoleName, SubjectName: r.SubjectName, DepartmentName: r.DepartmentName, BindingInput: BindingInput{RoleID: r.RoleID, SubjectType: r.SubjectType, SubjectID: r.SubjectID, ScopeKind: r.ScopeKind, DepartmentID: r.DepartmentID, ExpiresAt: expires, Version: r.Version}}
}
func findBinding(ctx context.Context, q *dbgen.Queries, id string) (Binding, error) {
	rows, err := q.ListManagementBindings(ctx)
	if err != nil {
		return Binding{}, err
	}
	for _, r := range rows {
		if r.ID == id {
			return bindingFromRow(r), nil
		}
	}
	return Binding{}, apperror.ErrNotFound
}
func (s *Service) Bindings(ctx context.Context, actor string) ([]Binding, error) {
	if _, err := requireScope(ctx, s.authorization, actor, "iam.binding.read"); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListManagementBindings(ctx)
	if err != nil {
		return nil, err
	}
	items := []Binding{}
	for _, r := range rows {
		items = append(items, bindingFromRow(r))
	}
	return items, nil
}
func (s *Service) BindingDetail(ctx context.Context, actor, id string) (Binding, error) {
	if !validID(id) {
		return Binding{}, apperror.ErrInvalid
	}
	if _, err := requireScope(ctx, s.authorization, actor, "iam.binding.read"); err != nil {
		return Binding{}, err
	}
	return findBinding(ctx, s.queries, id)
}
func (s *Service) SaveBinding(ctx context.Context, actor, requestID, id string, input BindingInput) (string, error) {
	creating := id == ""
	action := "iam.binding.update"
	if creating {
		id = uuid.NewString()
		action = "iam.binding.create"
	}
	if !validID(id) || !validID(input.RoleID) || !validID(input.SubjectID) || (!creating && input.Version < 1) {
		return "", apperror.ErrInvalid
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(time.Now()) {
		return "", apperror.ErrInvalid
	}
	err := s.manage(ctx, actor, requestID, action, id, func(q *dbgen.Queries, auth *authorization.Service, _ authorization.Scope) error {
		if _, err := q.FindRole(ctx, input.RoleID); err != nil {
			return err
		}
		if err := checkGrant(ctx, q, auth, actor, input); err != nil {
			return err
		}
		switch input.SubjectType {
		case "user":
			if _, err := q.FindManagedUser(ctx, input.SubjectID); err != nil {
				return err
			}
		case "group":
			if _, err := q.FindGroup(ctx, input.SubjectID); err != nil {
				return err
			}
		case "department":
			if _, err := q.FindManagedDepartment(ctx, input.SubjectID); err != nil {
				return err
			}
		default:
			return apperror.ErrInvalid
		}
		affected, err := q.EffectiveRoleUsers(ctx, input.RoleID)
		if err != nil {
			return err
		}
		if !creating {
			old, err := findBinding(ctx, q, id)
			if err != nil {
				return err
			}
			if err := checkGrant(ctx, q, auth, actor, old.BindingInput); err != nil {
				return err
			}
			prior, err := q.EffectiveRoleUsers(ctx, old.RoleID)
			if err != nil {
				return err
			}
			affected = append(affected, prior...)
		}
		expires := pgtype.Timestamptz{}
		if input.ExpiresAt != nil {
			expires = pgtype.Timestamptz{Time: *input.ExpiresAt, Valid: true}
		}
		if creating {
			err = q.InsertManagementBinding(ctx, dbgen.InsertManagementBindingParams{ID: id, RoleID: input.RoleID, SubjectType: input.SubjectType, SubjectID: input.SubjectID, ScopeKind: input.ScopeKind, DepartmentID: input.DepartmentID, ExpiresAt: expires})
		} else {
			_, err = q.UpdateManagementBinding(ctx, dbgen.UpdateManagementBindingParams{ID: id, RoleID: input.RoleID, SubjectType: input.SubjectType, SubjectID: input.SubjectID, ScopeKind: input.ScopeKind, DepartmentID: input.DepartmentID, ExpiresAt: expires, Version: input.Version})
			err = conflictOnMissingVersion(err)
		}
		if err != nil {
			return err
		}
		current, err := q.EffectiveRoleUsers(ctx, input.RoleID)
		if err != nil {
			return err
		}
		return invalidateUsers(ctx, q, append(affected, current...))
	})
	return id, err
}
func (s *Service) DeleteBinding(ctx context.Context, actor, requestID, id string, version int32) error {
	if !validID(id) {
		return apperror.ErrInvalid
	}
	return s.manage(ctx, actor, requestID, "iam.binding.delete", id, func(q *dbgen.Queries, auth *authorization.Service, _ authorization.Scope) error {
		old, err := findBinding(ctx, q, id)
		if err != nil {
			return err
		}
		if err := checkVersion(old.Version, version); err != nil {
			return err
		}
		if err := checkGrant(ctx, q, auth, actor, old.BindingInput); err != nil {
			return err
		}
		affected, err := q.EffectiveRoleUsers(ctx, old.RoleID)
		if err != nil {
			return err
		}
		if err := q.DeleteManagementBinding(ctx, id); err != nil {
			return err
		}
		return invalidateUsers(ctx, q, affected)
	})
}
