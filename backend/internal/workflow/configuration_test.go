package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/google/uuid"
)

func TestIndependentApproversMatching(t *testing.T) {
	cases := []struct {
		name   string
		people [][]string
		modes  []string
		valid  bool
	}{
		{"one person cannot approve twice", [][]string{{"a"}, {"a"}}, []string{"any", "any"}, false},
		{"shared group with distinct people", [][]string{{"a", "b"}, {"a", "b"}}, []string{"any", "any"}, true},
		{"countersign consumes later approver", [][]string{{"a", "b"}, {"b"}}, []string{"all", "any"}, false},
		{"matching reserves countersign seat", [][]string{{"a", "b"}, {"a"}}, []string{"any", "all"}, true},
		{"later node has independent member", [][]string{{"a", "b"}, {"b", "c"}}, []string{"all", "any"}, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := independentApprovers(test.people, test.modes); got != test.valid {
				t.Fatalf("got %v", got)
			}
		})
	}
}
func verifyConfigurationChecks(t *testing.T, ctx context.Context, s *Service, iam *identity.Service, admin, department, otherDepartment string, input TemplateInput, applicant, a, b string) {
	t.Helper()
	clone := func() TemplateInput {
		copy := input
		copy.Code = "invalid-config"
		copy.Name = "校验测试"
		copy.Definition.Nodes = append([]Node{}, input.Definition.Nodes...)
		return copy
	}
	group := func(code string, members []string) string {
		t.Helper()
		id, err := iam.SaveGroup(ctx, admin, uuid.NewString(), "", identity.GroupInput{Code: code, Name: code, MemberIDs: members})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	check := func(candidate TemplateInput, expected bool) ConfigurationReport {
		t.Helper()
		report, err := s.ValidateConfiguration(ctx, admin, candidate)
		if err != nil || report.Valid != expected {
			t.Fatal("unexpected configuration result", report, err)
		}
		return report
	}
	invalid := clone()
	invalid.Definition.Nodes[0].GroupID = group("empty-config", []string{})
	check(invalid, false)
	if _, err := s.PublishTemplate(ctx, admin, uuid.NewString(), "", invalid); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("empty group template published", err)
	}
	user, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "config-no-permissions", DisplayName: "配置测试", DepartmentID: department, Password: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	invalid.Definition.Nodes[0].GroupID = group("no-rights", []string{user.ID})
	report := check(invalid, false)
	if !strings.Contains(strings.Join(report.Nodes[0].Notes, ""), "节点操作权限") {
		t.Fatal("missing operation permission not diagnosed")
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "approve-only", Name: "仅审批", Permissions: []string{"workflow.task.approve"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: user.ID, ScopeKind: "department", DepartmentID: department}); err != nil {
		t.Fatal(err)
	}
	report = check(invalid, false)
	if !strings.Contains(strings.Join(report.Nodes[0].Notes, ""), "申请读取") {
		t.Fatal("missing read permission not diagnosed")
	}
	readRole, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "config-read", Name: "读取申请", Permissions: []string{"request.read"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: readRole, SubjectType: "user", SubjectID: user.ID, ScopeKind: "department", DepartmentID: otherDepartment}); err != nil {
		t.Fatal(err)
	}
	check(invalid, false)
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: readRole, SubjectType: "user", SubjectID: user.ID, ScopeKind: "department", DepartmentID: department}); err != nil {
		t.Fatal(err)
	}
	check(invalid, true)
	executionRole, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "config-execute", Name: "执行权限", Permissions: []string{"request.fulfillment.execute"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: executionRole, SubjectType: "user", SubjectID: user.ID, ScopeKind: "department", DepartmentID: department}); err != nil {
		t.Fatal(err)
	}
	execution := clone()
	execution.Definition.Nodes[len(execution.Definition.Nodes)-2].GroupID = invalid.Definition.Nodes[0].GroupID
	report = check(execution, false)
	if !strings.Contains(strings.Join(report.Nodes[len(report.Nodes)-2].Notes, ""), "资产读取") {
		t.Fatal("delivery asset read prerequisite not diagnosed")
	}
	self := clone()
	self.Definition.Nodes[0].GroupID = group("applicant-only", []string{applicant})
	check(self, true)
	actual, err := checkConfiguration(ctx, s.q, self, applicant)
	if err != nil || actual.Valid {
		t.Fatal("self-only application would be submitted", err)
	}
	same := clone()
	same.Definition.Nodes[0].GroupID = group("same-approver", []string{a})
	same.Definition.Nodes[1].GroupID = same.Definition.Nodes[0].GroupID
	check(same, false)
	same.Definition.Nodes[0].Mode = "any"
	same.Definition.Nodes[1].Mode = "any"
	same.Definition.Nodes[0].GroupID = group("shared-approvers", []string{a, b})
	same.Definition.Nodes[1].GroupID = same.Definition.Nodes[0].GroupID
	check(same, true)
	global := clone()
	global.DepartmentID = ""
	global.ProjectID = ""
	global.Environment = "*"
	report = check(global, true)
	if len(report.Warnings) == 0 {
		t.Fatal("dynamic project selection was not disclosed")
	}
	if _, err := s.ValidateConfiguration(ctx, applicant, input); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("non-manager obtained configuration diagnostics", err)
	}
}
