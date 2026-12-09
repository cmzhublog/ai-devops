package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var actions = map[string]string{"submit": "request.submit", "decide": "workflow.task.approve", "claim": "request.fulfillment.execute", "deliver": "request.fulfillment.execute", "accept": "request.delivery.accept", "cancel": "request.submit", "confirm-termination": "request.fulfillment.execute", "reassign": "workflow.manage"}

const noTask = "00000000-0000-0000-0000-000000000000"

func notify(ctx context.Context, q *dbgen.Queries, user, object, kind, message string) error {
	return q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: uuid.NewString(), UserID: user, ObjectID: object, EventType: kind, Message: message})
}
func (s *Service) Command(ctx context.Context, actor, requestID, id, operation string, input Command) (CommandResult, error) {
	action, ok := actions[operation]
	if !ok || !access.ID(id) || !access.ID(input.Key) || input.Version < 1 || !validCommandShape(operation, input) {
		return CommandResult{}, apperror.ErrInvalid
	}
	if len(input.Comment) > 3000 {
		return CommandResult{}, apperror.InvalidFields(map[string]string{"comment": "意见 / 操作原因不能超过 3000 UTF-8 字节"})
	}
	body, err := json.Marshal(struct {
		Operation string
		Input     Command
	}{operation, input})
	if err != nil {
		return CommandResult{}, err
	}
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	result := CommandResult{}
	err = access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if err := q.LockRequest(ctx, id); err != nil {
			return err
		}
		r, err := requestFor(ctx, q, scope, id)
		if err != nil {
			return err
		}
		receipt, err := q.FindWorkflowCommand(ctx, dbgen.FindWorkflowCommandParams{ActorID: actor, RequestID: id, Key: input.Key})
		if err == nil {
			if receipt.Digest != digest {
				return apperror.ErrConflict
			}
			result = CommandResult{Version: receipt.ResultVersion, Replayed: true}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := access.Version(r.Version, input.Version); err != nil {
			return err
		}
		previousAssignee := ""
		if access.ID(input.TaskID) {
			task, findErr := q.FindWorkflowTask(ctx, input.TaskID)
			if findErr != nil {
				return findErr
			}
			previousAssignee = task.AssigneeID
		}
		switch operation {
		case "submit":
			err = s.submit(ctx, q, actor, r)
		case "cancel":
			err = cancel(ctx, q, actor, r, input.Comment)
		default:
			err = s.act(ctx, q, actor, r, operation, input)
		}
		if err != nil {
			return err
		}
		if err := q.InsertWorkflowEvent(ctx, dbgen.InsertWorkflowEventParams{ID: uuid.NewString(), RequestID: id, ActorID: actor, Operation: operation, Comment: input.Comment, Decision: input.Decision, TaskID: input.TaskID, PreviousAssigneeID: previousAssignee, NewAssigneeID: input.AssigneeID}); err != nil {
			return err
		}
		result.Version = r.Version + 1
		return q.InsertWorkflowCommand(ctx, dbgen.InsertWorkflowCommandParams{ActorID: actor, RequestID: id, Key: input.Key, Digest: digest, ResultVersion: result.Version})
	})
	return result, err
}

// Shared transport fields are still constrained by the command. In particular,
// callers cannot attach a foreign task or a fictitious reassignment to an audit event.
func validCommandShape(operation string, input Command) bool {
	manifestEmpty := len(input.Manifest.AssetIDs) == 0 && input.Manifest.Summary == "" && input.Manifest.Runbook == "" && input.Manifest.Monitoring == "" && input.Manifest.Backup == "" && input.Manifest.KnownIssues == "" && input.Manifest.Responsibility == ""
	if operation != "deliver" && !manifestEmpty {
		return false
	}
	if operation != "reassign" && input.AssigneeID != "" {
		return false
	}
	if operation != "decide" && operation != "accept" && input.Decision != "" {
		return false
	}
	switch operation {
	case "submit", "cancel", "confirm-termination":
		return input.TaskID == "" && input.TaskVersion == 0
	case "reassign":
		return (input.TaskID == "" && input.TaskVersion == 0) || (access.ID(input.TaskID) && input.TaskVersion > 0)
	default:
		return access.ID(input.TaskID) && input.TaskVersion > 0
	}
}
func setRequest(ctx context.Context, q *dbgen.Queries, r Request, status, instance string, revision int32) error {
	return q.SetRequestState(ctx, dbgen.SetRequestStateParams{ID: r.ID, Status: status, InstanceID: instance, Revision: revision})
}
func (s *Service) submit(ctx context.Context, q *dbgen.Queries, actor string, r Request) error {
	if r.ApplicantID != actor {
		return apperror.ErrForbidden
	}
	if r.Status != "DRAFT" && r.Status != "RETURNED" {
		return apperror.ErrConflict
	}
	if r.ApplicationScope == "project" {
		project, err := q.FindProject(ctx, r.ProjectID)
		if err != nil {
			return err
		}
		if project.Archived || project.DepartmentID != r.DepartmentID || project.Environment != r.Environment {
			return apperror.ErrProtected
		}
		if err := access.Project(ctx, q, actor, r.ProjectID); err != nil {
			return err
		}
	}
	if !validForm(r.Form, r.Environment == "production", r.Kind) {
		return apperror.ErrInvalid
	}
	templates, err := q.MatchWorkflowTemplates(ctx, dbgen.MatchWorkflowTemplatesParams{ApplicationScope: r.ApplicationScope, Kind: r.Kind, DepartmentID: r.DepartmentID, ProjectID: r.ProjectID, Environment: r.Environment})
	if err != nil {
		return err
	}
	if len(templates) == 0 {
		return apperror.InvalidFields(map[string]string{"template": "未找到匹配的启用审批模板，请管理员配置对应申请归属、部门、环境和业务类型的模板"})
	}
	if len(templates) > 1 && templates[0].Priority == templates[1].Priority {
		return apperror.ErrConflict
	}
	definition, err := decode[Definition](templates[0].Definition)
	if err != nil {
		return err
	}
	if err := validateDefinition(definition); err != nil {
		return err
	}
	report, err := checkConfiguration(ctx, q, TemplateInput{ApplicationScope: r.ApplicationScope, DepartmentID: r.DepartmentID, ProjectID: r.ProjectID, Environment: r.Environment, Definition: definition}, r.ApplicantID)
	if err != nil {
		return err
	}
	if err := configurationError(report); err != nil {
		return err
	}
	if r.Revision >= 50 {
		return apperror.ErrProtected
	}
	revision := r.Revision
	if r.Status == "RETURNED" {
		revision++
	}
	snapshot, err := json.Marshal(instanceSnapshot{ApplicationScope: r.ApplicationScope, Definition: definition, Form: r.Form, Title: r.Title, DepartmentID: r.DepartmentID, ProjectID: r.ProjectID, Environment: r.Environment})
	if err != nil {
		return err
	}
	instance := uuid.NewString()
	if err := q.InsertWorkflowInstance(ctx, dbgen.InsertWorkflowInstanceParams{ID: instance, RequestID: r.ID, TemplateVersionID: templates[0].ID, Revision: revision, Snapshot: snapshot}); err != nil {
		return err
	}
	r.InstanceID = instance
	r.Revision = revision
	status, err := activate(ctx, q, r, definition, 0, 1)
	if err != nil {
		return err
	}
	return setRequest(ctx, q, r, status, instance, revision)
}
func nodeAction(kind string) string {
	switch kind {
	case "approval":
		return "workflow.task.approve"
	case "execution":
		return "request.fulfillment.execute"
	case "acceptance":
		return "request.delivery.accept"
	}
	return ""
}
func qualified(ctx context.Context, q *dbgen.Queries, r Request, node dbgen.FindActiveWorkflowNodeRow, user string, override bool) (bool, error) {
	exclude := r.ApplicantID
	if node.Kind == "acceptance" {
		exclude = ""
	}
	reason, err := candidateReason(ctx, q, user, nodeAction(node.Kind), r.DepartmentID, exclude)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return false, nil
	}
	if node.Kind == "acceptance" {
		if user != r.ApplicantID {
			return false, nil
		}
		executors, err := q.InstanceExecutors(ctx, r.InstanceID)
		return !slices.Contains(executors, user), err
	}
	if user == r.ApplicantID {
		return false, nil
	}
	if node.Kind == "approval" {
		prior, err := q.PriorApprovers(ctx, r.InstanceID)
		if err != nil {
			return false, err
		}
		if slices.Contains(prior, user) {
			return false, nil
		}
	}
	if !override {
		if node.GroupID == "" {
			return false, nil
		}
		members, err := q.GroupMembers(ctx, node.GroupID)
		if err != nil {
			return false, err
		}
		if !slices.Contains(members, user) {
			return false, nil
		}
	}
	return true, nil
}
func activate(ctx context.Context, q *dbgen.Queries, r Request, definition Definition, index, activation int32) (string, error) {
	if activation > 100 {
		return "", apperror.ErrProtected
	}
	if index < 0 || int(index) >= len(definition.Nodes) {
		return "", apperror.ErrConflict
	}
	definitionNode := definition.Nodes[index]
	group := definitionNode.GroupID
	if group == "project_support" {
		if r.ProjectID == "" {
			return "", apperror.InvalidFields(map[string]string{"template": "个人申请流程必须指定固定运维组"})
		}
		project, err := q.FindProject(ctx, r.ProjectID)
		if err != nil {
			return "", err
		}
		group = project.SupportGroupID
	}
	candidates := []string{}
	if group == "applicant" {
		group = ""
		candidates = []string{r.ApplicantID}
	} else {
		if _, err := q.FindGroup(ctx, group); errors.Is(err, pgx.ErrNoRows) {
			group = ""
		} else if err != nil {
			return "", err
		}
		if group != "" {
			members, err := q.GroupMembers(ctx, group)
			if err != nil {
				return "", err
			}
			if len(members) > 100 {
				return "", apperror.ErrProtected
			}
			candidates = members
		}
	}
	node := dbgen.FindActiveWorkflowNodeRow{ID: uuid.NewString(), InstanceID: r.InstanceID, Name: definitionNode.Name, Kind: definitionNode.Kind, Mode: definitionNode.Mode, GroupID: group, NodeIndex: index, Activation: activation}
	eligible := []string{}
	for _, user := range candidates {
		ok, err := qualified(ctx, q, r, node, user, false)
		if err != nil {
			return "", err
		}
		if ok {
			eligible = append(eligible, user)
		}
	}
	state := "ACTIVE"
	if len(eligible) == 0 {
		state = "BLOCKED"
	}
	due := pgtype.Timestamptz{Time: time.Now().Add(time.Duration(definitionNode.TimeoutHours) * time.Hour), Valid: true}
	if err := q.InsertWorkflowNode(ctx, dbgen.InsertWorkflowNodeParams{ID: node.ID, InstanceID: r.InstanceID, NodeIndex: index, Activation: activation, Name: node.Name, Kind: node.Kind, Mode: node.Mode, GroupID: group, State: state, DueAt: due}); err != nil {
		return "", err
	}
	for _, user := range eligible {
		if err := q.InsertWorkflowTask(ctx, dbgen.InsertWorkflowTaskParams{ID: uuid.NewString(), NodeID: node.ID, AssigneeID: user}); err != nil {
			return "", err
		}
		if err := notify(ctx, q, user, r.ID, "task", "有新的审批或交付待办，请登录核验当前权限后处理"); err != nil {
			return "", err
		}
	}
	if state == "BLOCKED" {
		if err := notify(ctx, q, r.ApplicantID, r.ID, "blocked", "流程未找到符合权限和职责分离要求的处理人，已暂停，请联系流程管理员重新分配"); err != nil {
			return "", err
		}
	}
	if err := q.SetWorkflowInstanceState(ctx, dbgen.SetWorkflowInstanceStateParams{ID: r.InstanceID, State: "ACTIVE", NodeIndex: index, Activation: activation}); err != nil {
		return "", err
	}
	status := "IN_APPROVAL"
	if node.Kind == "execution" {
		status = "APPROVED"
	}
	if node.Kind == "acceptance" {
		status = "WAITING_ACCEPTANCE"
	}
	return status, nil
}
func closeNode(ctx context.Context, q *dbgen.Queries, node dbgen.FindActiveWorkflowNodeRow, state, except string) error {
	if err := q.SetWorkflowNodeState(ctx, dbgen.SetWorkflowNodeStateParams{ID: node.ID, State: state}); err != nil {
		return err
	}
	return q.CancelWorkflowTasks(ctx, dbgen.CancelWorkflowTasksParams{NodeID: node.ID, ExceptID: except})
}
func finish(ctx context.Context, q *dbgen.Queries, r Request, node dbgen.FindActiveWorkflowNodeRow, state string) error {
	if err := closeNode(ctx, q, node, state, noTask); err != nil {
		return err
	}
	if err := q.SetWorkflowInstanceState(ctx, dbgen.SetWorkflowInstanceStateParams{ID: r.InstanceID, State: state, NodeIndex: node.NodeIndex, Activation: node.Activation}); err != nil {
		return err
	}
	if err := notify(ctx, q, r.ApplicantID, r.ID, "state", "申请状态已更新为 "+state); err != nil {
		return err
	}
	return setRequest(ctx, q, r, state, r.InstanceID, r.Revision)
}
func (s *Service) act(ctx context.Context, q *dbgen.Queries, actor string, r Request, operation string, input Command) error {
	if r.InstanceID == "" {
		return apperror.ErrConflict
	}
	instance, err := q.FindWorkflowInstance(ctx, r.InstanceID)
	if err != nil {
		return err
	}
	if instance.State != "ACTIVE" {
		return apperror.ErrConflict
	}
	node, err := q.FindActiveWorkflowNode(ctx, r.InstanceID)
	if err != nil {
		return err
	}
	snapshot, err := decode[instanceSnapshot](instance.Snapshot)
	if err != nil {
		return err
	}
	if operation == "confirm-termination" {
		if r.Status != "TERMINATION_PENDING" || strings.TrimSpace(input.Comment) == "" {
			return apperror.ErrConflict
		}
		executors, err := q.InstanceExecutors(ctx, r.InstanceID)
		if err != nil {
			return err
		}
		if !slices.Contains(executors, actor) {
			return apperror.ErrForbidden
		}
		return finish(ctx, q, r, node, "TERMINATED")
	}
	if r.Status == "TERMINATION_PENDING" {
		return apperror.ErrConflict
	}
	if operation == "reassign" {
		return reassign(ctx, q, actor, r, node, input)
	}
	if !access.ID(input.TaskID) {
		return apperror.ErrInvalid
	}
	task, err := q.FindWorkflowTask(ctx, input.TaskID)
	if err != nil {
		return err
	}
	if task.NodeID != node.ID || task.AssigneeID != actor {
		return apperror.ErrForbidden
	}
	if node.State != "ACTIVE" {
		return apperror.ErrConflict
	}
	if err := access.Version(task.Version, input.TaskVersion); err != nil {
		return err
	}
	eligible, err := qualified(ctx, q, r, node, actor, task.Reassigned)
	if err != nil {
		return err
	}
	if !eligible {
		return apperror.ErrForbidden
	}
	switch operation {
	case "decide":
		if node.Kind != "approval" || task.State != "PENDING" || !slices.Contains([]string{"approve", "reject", "return"}, input.Decision) || strings.TrimSpace(input.Comment) == "" {
			return apperror.ErrConflict
		}
		if err := q.DecideWorkflowTask(ctx, dbgen.DecideWorkflowTaskParams{ID: task.ID, State: "COMPLETED", Decision: input.Decision, Comment: input.Comment}); err != nil {
			return err
		}
		if input.Decision == "reject" {
			return finish(ctx, q, r, node, "REJECTED")
		}
		if input.Decision == "return" {
			return finish(ctx, q, r, node, "RETURNED")
		}
		pending, err := q.PendingApprovalCount(ctx, node.ID)
		if err != nil {
			return err
		}
		if node.Mode == "all" && pending > 0 {
			return setRequest(ctx, q, r, r.Status, r.InstanceID, r.Revision)
		}
		if err := closeNode(ctx, q, node, "COMPLETED", task.ID); err != nil {
			return err
		}
		status, err := activate(ctx, q, r, snapshot.Definition, node.NodeIndex+1, node.Activation+1)
		if err != nil {
			return err
		}
		return setRequest(ctx, q, r, status, r.InstanceID, r.Revision)
	case "claim":
		if node.Kind != "execution" || task.State != "PENDING" || r.Status != "APPROVED" {
			return apperror.ErrConflict
		}
		if err := q.DecideWorkflowTask(ctx, dbgen.DecideWorkflowTaskParams{ID: task.ID, State: "CLAIMED", Decision: "claim", Comment: input.Comment}); err != nil {
			return err
		}
		if err := q.CancelWorkflowTasks(ctx, dbgen.CancelWorkflowTasksParams{NodeID: node.ID, ExceptID: task.ID}); err != nil {
			return err
		}
		return setRequest(ctx, q, r, "FULFILLING", r.InstanceID, r.Revision)
	case "deliver":
		return deliver(ctx, q, actor, r, node, task, snapshot.Definition, input)
	case "accept":
		if node.Kind != "acceptance" || task.State != "PENDING" || r.Status != "WAITING_ACCEPTANCE" || !slices.Contains([]string{"approve", "rework"}, input.Decision) || strings.TrimSpace(input.Comment) == "" {
			return apperror.ErrConflict
		}
		if err := q.DecideWorkflowTask(ctx, dbgen.DecideWorkflowTaskParams{ID: task.ID, State: "COMPLETED", Decision: input.Decision, Comment: input.Comment}); err != nil {
			return err
		}
		if input.Decision == "approve" {
			if err := assignDelivery(ctx, q, actor, r); err != nil {
				return err
			}
			return finish(ctx, q, r, node, "COMPLETED")
		}
		if err := closeNode(ctx, q, node, "COMPLETED", task.ID); err != nil {
			return err
		}
		status, err := activate(ctx, q, r, snapshot.Definition, int32(len(snapshot.Definition.Nodes)-2), node.Activation+1)
		if err != nil {
			return err
		}
		return setRequest(ctx, q, r, status, r.InstanceID, r.Revision)
	}
	return apperror.ErrInvalid
}
func deliver(ctx context.Context, q *dbgen.Queries, actor string, r Request, node dbgen.FindActiveWorkflowNodeRow, task dbgen.FindWorkflowTaskRow, definition Definition, input Command) error {
	if node.Kind != "execution" || task.State != "CLAIMED" || r.Status != "FULFILLING" {
		return apperror.ErrConflict
	}
	m := input.Manifest
	if err := validateManifest(m); err != nil {
		return err
	}
	scope, err := access.Scope(ctx, q, actor, "cmdb.asset.read")
	if err != nil {
		return err
	}
	for _, id := range m.AssetIDs {
		asset, err := q.FindAsset(ctx, id)
		if err != nil {
			return err
		}
		if !scope.Contains(asset.DepartmentID) {
			return apperror.ErrForbidden
		}
		if err := access.Asset(ctx, q, actor, id); err != nil {
			return err
		}
		if asset.DeletedAt.Valid || asset.DepartmentID != r.DepartmentID || (asset.ProjectID != "" && asset.ProjectID != r.ProjectID) || asset.OwnerID != "" || asset.Environment != r.Environment {
			return apperror.InvalidFields(map[string]string{"manifest.asset_ids": "交付资产须未删除、未分配给个人，部门和环境与申请一致；仅可选资源池或当前项目资产"})
		}
		reserved, err := q.AssetReservedByOtherRequest(ctx, dbgen.AssetReservedByOtherRequestParams{Asset: id, Request: r.ID})
		if err != nil {
			return err
		}
		if reserved {
			return apperror.ConflictFields(map[string]string{"manifest.asset_ids": "资产已用于其他未完成申请的交付，请选择其他资源"})
		}
		if err := q.LinkRequestAsset(ctx, dbgen.LinkRequestAssetParams{RequestID: r.ID, AssetID: id}); err != nil {
			return err
		}
	}
	old, err := q.ListDeliveries(ctx, r.ID)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := q.InsertDelivery(ctx, dbgen.InsertDeliveryParams{ID: uuid.NewString(), RequestID: r.ID, InstanceID: r.InstanceID, NodeID: node.ID, ExecutorID: actor, Manifest: raw, Version: int32(len(old) + 1)}); err != nil {
		return err
	}
	if err := q.DecideWorkflowTask(ctx, dbgen.DecideWorkflowTaskParams{ID: task.ID, State: "COMPLETED", Decision: "deliver", Comment: input.Comment}); err != nil {
		return err
	}
	if err := closeNode(ctx, q, node, "COMPLETED", task.ID); err != nil {
		return err
	}
	status, err := activate(ctx, q, r, definition, node.NodeIndex+1, node.Activation+1)
	if err != nil {
		return err
	}
	return setRequest(ctx, q, r, status, r.InstanceID, r.Revision)
}
func cancel(ctx context.Context, q *dbgen.Queries, actor string, r Request, comment string) error {
	if actor != r.ApplicantID {
		return apperror.ErrForbidden
	}
	if strings.TrimSpace(comment) == "" {
		return apperror.ErrInvalid
	}
	switch r.Status {
	case "DRAFT", "RETURNED":
		return setRequest(ctx, q, r, "CANCELLED", r.InstanceID, r.Revision)
	case "IN_APPROVAL", "APPROVED":
		executors, err := q.InstanceExecutors(ctx, r.InstanceID)
		if err != nil {
			return err
		}
		if len(executors) > 0 {
			return setRequest(ctx, q, r, "TERMINATION_PENDING", r.InstanceID, r.Revision)
		}
		node, err := q.FindActiveWorkflowNode(ctx, r.InstanceID)
		if err != nil {
			return err
		}
		return finish(ctx, q, r, node, "CANCELLED")
	case "FULFILLING", "WAITING_ACCEPTANCE":
		return setRequest(ctx, q, r, "TERMINATION_PENDING", r.InstanceID, r.Revision)
	}
	return apperror.ErrConflict
}
func reassign(ctx context.Context, q *dbgen.Queries, actor string, r Request, node dbgen.FindActiveWorkflowNodeRow, input Command) error {
	if !access.ID(input.AssigneeID) || strings.TrimSpace(input.Comment) == "" || node.Kind == "acceptance" {
		return apperror.ErrInvalid
	}
	eligible, err := qualified(ctx, q, r, node, input.AssigneeID, true)
	if err != nil {
		return err
	}
	if !eligible {
		return apperror.ErrForbidden
	}
	if node.State == "BLOCKED" {
		if input.TaskID != "" {
			return apperror.ErrInvalid
		}
		if err := q.InsertWorkflowTask(ctx, dbgen.InsertWorkflowTaskParams{ID: uuid.NewString(), NodeID: node.ID, AssigneeID: input.AssigneeID, Reassigned: true}); err != nil {
			return err
		}
		if err := q.SetWorkflowNodeState(ctx, dbgen.SetWorkflowNodeStateParams{ID: node.ID, State: "ACTIVE"}); err != nil {
			return err
		}
	} else {
		if !access.ID(input.TaskID) {
			return apperror.ErrInvalid
		}
		task, err := q.FindWorkflowTask(ctx, input.TaskID)
		if err != nil {
			return err
		}
		if task.NodeID != node.ID || task.State != "PENDING" {
			return apperror.ErrConflict
		}
		if err := access.Version(task.Version, input.TaskVersion); err != nil {
			return err
		}
		if err := q.ReassignWorkflowTask(ctx, dbgen.ReassignWorkflowTaskParams{ID: task.ID, AssigneeID: input.AssigneeID}); err != nil {
			return err
		}
	}
	if err := notify(ctx, q, input.AssigneeID, r.ID, "reassigned", "管理员已将任务重新分配给你，请查看流程记录"); err != nil {
		return err
	}
	// Preserve the administrator's reason in an immutable command event, rather
	// than replacing a participant's existing decision or shrinking an all-sign list.
	if err := notify(ctx, q, r.ApplicantID, r.ID, "reassigned", "任务重新分配原因："+input.Comment); err != nil {
		return err
	}
	return setRequest(ctx, q, r, r.Status, r.InstanceID, r.Revision)
}
