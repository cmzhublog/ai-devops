package identity

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type UpdateUserInput struct {
	DisplayName  string `json:"display_name"`
	DepartmentID string `json:"department_id"`
	Active       *bool  `json:"active"`
	Password     string `json:"password"`
	Version      int32  `json:"version"`
}
type UpdateDepartmentInput struct {
	CreateDepartmentInput
	Version int32 `json:"version"`
}
type RoleInput struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	Version     int32    `json:"version"`
}
type Group struct {
	ID        string   `json:"id"`
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	MemberIDs []string `json:"member_ids"`
	Version   int32    `json:"version"`
}
type GroupInput struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	MemberIDs []string `json:"member_ids"`
	Version   int32    `json:"version"`
}
type BindingInput struct {
	RoleID       string     `json:"role_id"`
	SubjectType  string     `json:"subject_type"`
	SubjectID    string     `json:"subject_id"`
	ScopeKind    string     `json:"scope_kind"`
	DepartmentID string     `json:"department_id"`
	ExpiresAt    *time.Time `json:"expires_at"`
	Version      int32      `json:"version"`
}
type Binding struct {
	ID string `json:"id"`
	BindingInput
	RoleName       string `json:"role_name"`
	SubjectName    string `json:"subject_name"`
	DepartmentName string `json:"department_name"`
}

// The shared transaction lock serializes governance changes, including all paths
// that can remove an administrator. Authorization is rechecked after the lock.
func (s *Service) manage(ctx context.Context, actor, requestID, action, objectID string, change func(*dbgen.Queries, *authorization.Service, authorization.Scope) error) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		auth := authorization.NewService(q)
		scope, err := requireScope(ctx, auth, actor, action)
		if err != nil {
			return err
		}
		before, err := q.CountActiveAdministrators(ctx)
		if err != nil {
			return err
		}
		if err := change(q, auth, scope); err != nil {
			return err
		}
		after, err := q.CountActiveAdministrators(ctx)
		if err != nil {
			return err
		}
		if before > 0 && after == 0 {
			return apperror.ErrProtected
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: actor, Action: action, ObjectID: objectID, RequestID: requestID})
	})
	return classifyWrite(err)
}

func requireScope(ctx context.Context, auth *authorization.Service, actor, action string) (authorization.Scope, error) {
	scope, err := auth.ScopeFor(ctx, actor, action)
	if err != nil {
		return scope, err
	}
	if (!scope.All && len(scope.DepartmentIDs) == 0) || (authorization.IsGlobalAction(action) && !scope.All) {
		return scope, apperror.ErrForbidden
	}
	return scope, nil
}
func validID(id string) bool { _, err := uuid.Parse(id); return err == nil }
func validName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 80
}
func checkVersion(current, expected int32) error {
	if expected < 1 {
		return apperror.ErrInvalid
	}
	if current != expected {
		return apperror.ErrConflict
	}
	return nil
}

func invalidateUsers(ctx context.Context, q *dbgen.Queries, ids []string) error {
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if err := q.InvalidateUser(ctx, id); err != nil {
			return err
		}
		if err := q.RevokeUserSessions(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func checkGrant(ctx context.Context, q *dbgen.Queries, auth *authorization.Service, actor string, input BindingInput) error {
	permissions, err := q.RolePermissions(ctx, input.RoleID)
	if err != nil {
		return err
	}
	target := []string{}
	switch input.ScopeKind {
	case "all":
		if input.DepartmentID != "" {
			return apperror.ErrInvalid
		}
	case "department", "department_tree":
		if !validID(input.DepartmentID) {
			return apperror.ErrInvalid
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		target = []string{input.DepartmentID}
		if input.ScopeKind == "department_tree" {
			target, err = q.ExpandDepartment(ctx, input.DepartmentID)
			if err != nil {
				return err
			}
		}
	default:
		return apperror.ErrInvalid
	}
	for _, permission := range permissions {
		scope, err := auth.ScopeFor(ctx, actor, permission)
		if err != nil {
			return err
		}
		if scope.All {
			continue
		}
		if input.ScopeKind == "all" || authorization.IsGlobalAction(permission) {
			return apperror.ErrForbidden
		}
		for _, department := range target {
			if !scope.Contains(department) {
				return apperror.ErrForbidden
			}
		}
	}
	return nil
}

func protectUser(ctx context.Context, auth *authorization.Service, actor, target string) error {
	for _, permission := range authorization.Permissions {
		granted, err := auth.ScopeFor(ctx, target, permission)
		if err != nil {
			return err
		}
		owned, err := auth.ScopeFor(ctx, actor, permission)
		if err != nil {
			return err
		}
		if granted.All && !owned.All {
			return apperror.ErrForbidden
		}
		if owned.All {
			continue
		}
		for _, department := range granted.DepartmentIDs {
			if !owned.Contains(department) {
				return apperror.ErrForbidden
			}
		}
	}
	return nil
}

// Moving or enabling a user can activate department/group grants. Check the
// prospective placement using the actor's authority before the change.
func checkUserPlacement(ctx context.Context, q *dbgen.Queries, auth *authorization.Service, actor, target, department string) error {
	bindings, err := q.ListManagementBindings(ctx)
	if err != nil {
		return err
	}
	for _, row := range bindings {
		binding := bindingFromRow(row)
		matches := (binding.SubjectType == "user" && binding.SubjectID == target) || (binding.SubjectType == "department" && binding.SubjectID == department)
		if binding.SubjectType == "group" {
			members, err := q.GroupMembers(ctx, binding.SubjectID)
			if err != nil {
				return err
			}
			matches = slices.Contains(members, target)
		}
		if matches {
			if err := checkGrant(ctx, q, auth, actor, binding.BindingInput); err != nil {
				return err
			}
		}
	}
	return nil
}

func conflictOnMissingVersion(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrConflict
	}
	return err
}
