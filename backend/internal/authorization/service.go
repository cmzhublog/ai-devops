package authorization

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
)

const policyModel = `[request_definition]
r = role, action
[policy_definition]
p = role, action
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = r.role == p.role && r.action == p.action`

var Permissions = []string{
	"agent.read", "agent.enroll", "agent.confirm", "agent.rebind", "agent.revoke", "agent.metrics.read",
	"resource.access.manage",
	"cloud.schedule.manage", "cloud.account.read", "cloud.account.manage", "cloud.sync.read", "cloud.sync.run", "cloud.sync.apply",
	"workflow.template.read", "workflow.template.manage", "request.read", "request.create", "request.update", "request.submit", "workflow.task.approve", "request.fulfillment.execute", "request.delivery.accept", "workflow.manage", "notification.read",
	"project.read", "project.create", "project.update", "project.delete",
	"cmdb.type.read", "cmdb.type.manage", "cmdb.asset.read", "cmdb.asset.create", "cmdb.asset.update", "cmdb.asset.delete", "cmdb.asset.restore", "cmdb.asset.export", "cmdb.asset.import",
	"cmdb.group.read", "cmdb.group.manage", "cmdb.relation.read", "cmdb.relation.manage", "cmdb.ip.read", "cmdb.ip.manage", "audit.read",
	"iam.user.read", "iam.user.create", "iam.user.update", "iam.user.delete",
	"iam.department.read", "iam.department.create", "iam.department.update", "iam.department.delete",
	"iam.role.read", "iam.role.create", "iam.role.update", "iam.role.delete", "iam.permission.read",
	"iam.binding.read", "iam.binding.create", "iam.binding.update", "iam.binding.delete",
	"iam.group.read", "iam.group.create", "iam.group.update", "iam.group.delete",
}

func IsGlobalAction(action string) bool {
	return action == "cloud.account.manage" || strings.HasPrefix(action, "workflow.template.") || action == "workflow.manage" || action == "cmdb.type.manage" || action == "audit.read" || strings.HasPrefix(action, "iam.role.") || strings.HasPrefix(action, "iam.binding.") || strings.HasPrefix(action, "iam.group.") || action == "iam.permission.read"
}

type Scope struct {
	ActorID       string
	All           bool
	DepartmentIDs []string
}

func (s Scope) Contains(departmentID string) bool {
	return s.All || slices.Contains(s.DepartmentIDs, departmentID)
}

type Service struct{ queries *dbgen.Queries }

func NewService(queries *dbgen.Queries) *Service { return &Service{queries: queries} }

// ScopeFor evaluates each role together with its own scope. Read access from one
// binding must never widen write access granted by a different binding.
func (s *Service) ScopeFor(ctx context.Context, userID, action string) (Scope, error) {
	bindings, err := s.queries.ListBindings(ctx, userID)
	if err != nil {
		return Scope{}, fmt.Errorf("load role bindings: %w", err)
	}
	m, err := model.NewModelFromString(policyModel)
	if err != nil {
		return Scope{}, fmt.Errorf("parse authorization model: %w", err)
	}
	e, err := casbin.NewEnforcer(m)
	if err != nil {
		return Scope{}, fmt.Errorf("create authorization evaluator: %w", err)
	}
	for _, binding := range bindings {
		if _, err := e.AddPolicy(binding.Code, binding.Permission); err != nil {
			return Scope{}, fmt.Errorf("load permission: %w", err)
		}
	}
	scope := Scope{ActorID: userID, DepartmentIDs: []string{}}
	for _, binding := range bindings {
		// Only bindings that contain this action contribute a data range.
		if binding.Permission != action {
			continue
		}
		allowed, err := e.Enforce(binding.Code, action)
		if err != nil {
			return Scope{}, fmt.Errorf("evaluate permission: %w", err)
		}
		if !allowed {
			continue
		}
		switch binding.ScopeKind {
		case "all":
			scope.All = true
		case "department":
			scope.DepartmentIDs = append(scope.DepartmentIDs, binding.DepartmentID)
		case "department_tree":
			ids, err := s.queries.ExpandDepartment(ctx, binding.DepartmentID)
			if err != nil {
				return Scope{}, fmt.Errorf("expand department scope: %w", err)
			}
			scope.DepartmentIDs = append(scope.DepartmentIDs, ids...)
		}
	}
	slices.Sort(scope.DepartmentIDs)
	scope.DepartmentIDs = slices.Compact(scope.DepartmentIDs)
	return scope, nil
}

func (s *Service) Capabilities(ctx context.Context, userID string) ([]string, error) {
	permissions := []string{}
	for _, action := range Permissions {
		scope, err := s.ScopeFor(ctx, userID, action)
		if err != nil {
			return nil, err
		}
		if IsGlobalAction(action) && !scope.All {
			continue
		}
		if scope.All || len(scope.DepartmentIDs) > 0 {
			permissions = append(permissions, action)
		}
	}
	return permissions, nil
}
