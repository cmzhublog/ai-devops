package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/jackc/pgx/v5"
)

type ConfigurationNode struct {
	Index            int      `json:"index"`
	Name             string   `json:"name"`
	GroupName        string   `json:"group_name"`
	TotalMembers     int      `json:"total_members"`
	QualifiedMembers int      `json:"qualified_members"`
	Issues           []string `json:"issues"`
	Notes            []string `json:"notes"`
}
type ConfigurationReport struct {
	Valid    bool                `json:"valid"`
	Nodes    []ConfigurationNode `json:"nodes"`
	Warnings []string            `json:"warnings"`
}

var candidateReasons = map[string]string{
	"inactive":   "账号停用或已删除",
	"permission": "缺少节点操作权限",
	"scope":      "节点权限不覆盖负责部门",
	"read":       "缺少申请读取权限或读取范围不匹配",
	"self":       "申请人不能审批或执行自己的申请",
	"asset":      "缺少交付资产读取权限或资产范围不匹配",
}

// candidateReason checks actual roles and scopes, never group names or role labels.
func candidateReason(ctx context.Context, q *dbgen.Queries, user, action, department, exclude string) (string, error) {
	account, err := q.FindManagedUser(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return "inactive", nil
	}
	if err != nil {
		return "", err
	}
	if !account.Active {
		return "inactive", nil
	}
	if user == exclude {
		return "self", nil
	}
	scope, err := access.Scope(ctx, q, user, action)
	if errors.Is(err, apperror.ErrForbidden) {
		return "permission", nil
	}
	if err != nil {
		return "", err
	}
	if department != "" && !scope.Contains(department) {
		return "scope", nil
	}
	read, err := access.Scope(ctx, q, user, "request.read")
	if errors.Is(err, apperror.ErrForbidden) {
		return "read", nil
	}
	if err != nil {
		return "", err
	}
	if department != "" {
		if !read.Contains(department) {
			return "read", nil
		}
	} else if !scopesOverlap(scope, read) {
		return "read", nil
	}
	if action == "request.fulfillment.execute" {
		assets, err := access.Scope(ctx, q, user, "cmdb.asset.read")
		if errors.Is(err, apperror.ErrForbidden) {
			return "asset", nil
		}
		if err != nil {
			return "", err
		}
		if department != "" {
			if !assets.Contains(department) {
				return "asset", nil
			}
		} else if !assets.All {
			common := false
			for _, id := range assets.DepartmentIDs {
				if scope.Contains(id) && read.Contains(id) {
					common = true
					break
				}
			}
			if !common {
				return "asset", nil
			}
		}
	}
	return "", nil
}
func scopesOverlap(a, b authorization.Scope) bool {
	if a.All || b.All {
		return true
	}
	for _, id := range a.DepartmentIDs {
		if b.Contains(id) {
			return true
		}
	}
	return false
}
func (s *Service) ValidateConfiguration(ctx context.Context, actor string, input TemplateInput) (ConfigurationReport, error) {
	if _, err := access.Scope(ctx, s.q, actor, "workflow.template.manage"); err != nil {
		return ConfigurationReport{}, err
	}
	return checkConfiguration(ctx, s.q, input, "")
}
func checkConfiguration(ctx context.Context, q *dbgen.Queries, input TemplateInput, applicant string) (ConfigurationReport, error) {
	input.ApplicationScope = applicationScope(input.ApplicationScope)
	report := ConfigurationReport{Valid: true, Nodes: []ConfigurationNode{}, Warnings: []string{}}
	if !slices.Contains([]string{"project", "personal"}, input.ApplicationScope) {
		return report, apperror.InvalidFields(map[string]string{"application_scope": "申请归属须为项目申请或个人申请"})
	}
	if input.ApplicationScope == "personal" {
		if input.ProjectID != "" {
			return report, apperror.InvalidFields(map[string]string{"project_id": "个人申请模板不能限定项目"})
		}
		for _, node := range input.Definition.Nodes {
			if node.GroupID == "project_support" {
				return report, apperror.InvalidFields(map[string]string{"definition": "个人申请模板须选择固定运维组"})
			}
		}
		if applicant != "" {
			read, err := access.Scope(ctx, q, applicant, "cmdb.asset.read")
			if err != nil && !errors.Is(err, apperror.ErrForbidden) {
				return report, err
			}
			if errors.Is(err, apperror.ErrForbidden) || !read.Contains(input.DepartmentID) {
				return report, apperror.InvalidFields(map[string]string{"applicant": "个人申请人须具备申请部门内资产读取权限，以接收个人资源"})
			}
		}
	}
	if err := validateDefinition(input.Definition); err != nil {
		return report, apperror.InvalidFields(map[string]string{"definition": "流程至少包含一个审批节点、一个执行节点和申请人验收；请检查节点名称、候选组和审批规则"})
	}
	if (input.DepartmentID != "" && !access.ID(input.DepartmentID)) || (input.ProjectID != "" && !access.ID(input.ProjectID)) {
		return report, apperror.ErrInvalid
	}
	department := input.DepartmentID
	supportGroup := ""
	if department != "" {
		if _, err := q.FindManagedDepartment(ctx, department); err != nil {
			return report, access.Classify(err)
		}
	}
	if input.ProjectID != "" {
		project, err := q.FindProject(ctx, input.ProjectID)
		if err != nil {
			return report, access.Classify(err)
		}
		if project.Archived || (department != "" && department != project.DepartmentID) || (input.Environment != "*" && input.Environment != project.Environment) {
			return report, apperror.InvalidFields(map[string]string{"project_id": "项目已归档或与模板部门、环境不匹配"})
		}
		department = project.DepartmentID
		supportGroup = project.SupportGroupID
	}
	if department == "" {
		report.Warnings = append(report.Warnings, "模板未限定部门：当前仅检查是否存在有效授权，提交申请时还会核验实际部门范围。")
	}
	approvalCandidates := [][]string{}
	approvalModes := []string{}
	cached := map[string]string{}
	for index, node := range input.Definition.Nodes {
		item := ConfigurationNode{Index: index, Name: node.Name, Issues: []string{}, Notes: []string{}}
		members := []string{}
		group := node.GroupID
		if node.Kind == "acceptance" {
			item.GroupName = "申请人"
			if applicant == "" {
				item.Notes = append(item.Notes, "提交时检查申请人是否具备申请读取和交付验收权限。")
				report.Nodes = append(report.Nodes, item)
				continue
			}
			members = []string{applicant}
		} else {
			if group == "project_support" {
				group = supportGroup
				if group == "" {
					item.GroupName = "项目运维支持组"
					item.Notes = append(item.Notes, "未绑定具体项目，提交时按项目配置检查运维支持组。")
					report.Warnings = append(report.Warnings, "项目支持组为动态选人，提交时必须通过执行人资格校验。")
					report.Nodes = append(report.Nodes, item)
					continue
				}
			}
			record, err := q.FindGroup(ctx, group)
			if errors.Is(err, pgx.ErrNoRows) {
				item.Issues = append(item.Issues, "候选用户组不存在，请重新选择")
			} else if err != nil {
				return report, err
			} else {
				item.GroupName = record.Name
				members, err = q.GroupMembers(ctx, group)
				if err != nil {
					return report, err
				}
				if len(members) == 0 {
					item.Issues = append(item.Issues, "候选组没有成员，请先在用户组管理中添加实际处理人")
				}
				item.TotalMembers = len(members)
				if len(members) > 100 {
					item.Issues = append(item.Issues, "候选组超过 100 人，请缩小处理范围")
					members = []string{}
				}
			}
		}
		if item.TotalMembers == 0 {
			item.TotalMembers = len(members)
		}
		eligible := []string{}
		excluded := map[string]int{}
		exclude := applicant
		if node.Kind == "acceptance" {
			exclude = ""
		}
		for _, user := range members {
			key := user + ":" + node.Kind + ":" + exclude
			reason, found := cached[key]
			if !found {
				var err error
				reason, err = candidateReason(ctx, q, user, nodeAction(node.Kind), department, exclude)
				if err != nil {
					return report, err
				}
				cached[key] = reason
			}
			if reason == "" {
				eligible = append(eligible, user)
			} else {
				excluded[reason]++
			}
		}
		item.QualifiedMembers = len(eligible)
		for _, reason := range []string{"inactive", "self", "permission", "scope", "read", "asset"} {
			if count := excluded[reason]; count > 0 {
				item.Notes = append(item.Notes, fmt.Sprintf("%s：%d 人", candidateReasons[reason], count))
			}
		}
		if len(eligible) == 0 && len(item.Issues) == 0 {
			item.Issues = append(item.Issues, "没有合格处理人：请检查启用状态、节点操作权限、申请读取权限及负责部门范围")
		}
		if node.Kind == "approval" {
			approvalCandidates = append(approvalCandidates, eligible)
			approvalModes = append(approvalModes, node.Mode)
		}
		if len(item.Issues) > 0 {
			report.Valid = false
		}
		report.Nodes = append(report.Nodes, item)
	}

	seen := map[string]bool{}
	overlap := false
	for _, members := range approvalCandidates {
		for _, user := range members {
			if seen[user] {
				overlap = true
			}
			seen[user] = true
		}
	}
	if overlap {
		report.Warnings = append(report.Warnings, "不同审批级别存在候选人重叠：实际进入后续节点时会排除已批准人员，建议使用独立审批组，避免具体选人或人员变更后暂停。")
	}
	if report.Valid && !independentApprovers(approvalCandidates, approvalModes) {
		report.Valid = false
		report.Warnings = append(report.Warnings, "逐级审批无法分配不同处理人：请为各级配置独立审批人员；会签已使用的人员不能在后续节点重复独立审批。")
	}
	return report, nil
}
func configurationError(report ConfigurationReport) error {
	if report.Valid {
		return nil
	}
	fields := map[string]string{}
	for _, node := range report.Nodes {
		if len(node.Issues) > 0 {
			fields[fmt.Sprintf("definition.nodes.%d.group_id", node.Index)] = node.Name + "：" + strings.Join(append(slices.Clone(node.Issues), node.Notes...), "；")
		}
	}
	if len(fields) == 0 {
		fields["definition"] = strings.Join(report.Warnings, "；")
	}
	return apperror.InvalidFields(fields)
}

// A countersign node consumes all remaining members. Later nodes cannot reuse them.
// Matching with each user's first countersign as a deadline avoids exponential search.
func independentApprovers(candidates [][]string, modes []string) bool {
	firstAll := map[string]int{}
	for index, members := range candidates {
		if modes[index] == "all" {
			for _, user := range members {
				if _, found := firstAll[user]; !found {
					firstAll[user] = index
				}
			}
		}
	}
	eligible := make([][]string, len(candidates))
	for index, members := range candidates {
		for _, user := range members {
			deadline, has := firstAll[user]
			if !has || index <= deadline {
				eligible[index] = append(eligible[index], user)
			}
		}
	}
	assigned := map[string]int{}
	var match func(int, map[string]bool) bool
	match = func(index int, visited map[string]bool) bool {
		for _, user := range eligible[index] {
			if visited[user] {
				continue
			}
			visited[user] = true
			previous, used := assigned[user]
			if !used || match(previous, visited) {
				assigned[user] = index
				return true
			}
		}
		return false
	}
	for index := range eligible {
		if !match(index, map[string]bool{}) {
			return false
		}
	}
	return true
}
