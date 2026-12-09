package workflow

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/cmzhublog/ai-devops/backend/internal/projects"
	"github.com/google/uuid"
)

func TestPersistentWorkflowConcurrencyReturnReworkAndRecovery(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	auth := authorization.NewService(dbgen.New(pool))
	iam, err := identity.NewService(pool, auth)
	if err != nil {
		t.Fatal(err)
	}
	password := uuid.NewString()
	if err := iam.Bootstrap(ctx, password); err != nil {
		t.Fatal(err)
	}
	_, session, err := iam.Login(ctx, identity.LoginInput{Username: "admin", Password: password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	admin := session.User.ID
	department, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "研发项目"})
	if err != nil {
		t.Fatal(err)
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "workflow-team", Name: "工作流参与者", Permissions: []string{"project.read", "request.read", "request.create", "request.update", "request.submit", "workflow.task.approve", "request.fulfillment.execute", "request.delivery.accept", "cmdb.asset.read", "notification.read"}})
	if err != nil {
		t.Fatal(err)
	}
	users := []identity.User{}
	for _, name := range []string{"applicant", "approver-a", "approver-b", "leader", "operator"} {
		user, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: name, DisplayName: name, DepartmentID: department.ID, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: user.ID, ScopeKind: "department", DepartmentID: department.ID}); err != nil {
			t.Fatal(err)
		}
		users = append(users, user)
	}
	applicant, a, b, leader, operator := users[0].ID, users[1].ID, users[2].ID, users[3].ID, users[4].ID
	group := func(code string, members []string) string {
		t.Helper()
		id, err := iam.SaveGroup(ctx, admin, uuid.NewString(), "", identity.GroupInput{Code: code, Name: code, MemberIDs: members})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	approvers := group("approvers", []string{a, b, applicant})
	leaders := group("leaders", []string{a, leader})
	operations := group("operations", []string{operator})
	project, err := projects.NewService(pool).Save(ctx, admin, uuid.NewString(), "", projects.Input{Code: "project-test", Name: "项目", DepartmentID: department.ID, OwnerID: applicant, SupportGroupID: operations, Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	assets := cmdb.NewService(pool)
	asset, err := assets.SaveAsset(ctx, admin, uuid.NewString(), "", cmdb.AssetInput{Code: "delivery-ecs", Name: "交付资源", TypeVersionID: "00000000-0000-4001-8000-000000000001", DepartmentID: department.ID, Environment: "development", Status: "registered", Attributes: map[string]any{"instance_id": "i-workflow"}, Reason: "测试交付"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assets.GrantResource(ctx, admin, uuid.NewString(), "project", project, cmdb.GrantInput{UserID: applicant}); err != nil {
		t.Fatal(err)
	}
	s := NewService(pool)
	definition := Definition{Nodes: []Node{{Name: "开发组长会签", Kind: "approval", Mode: "all", GroupID: approvers, TimeoutHours: 24}, {Name: "部门领导", Kind: "approval", Mode: "any", GroupID: leaders, TimeoutHours: 24}, {Name: "运维执行", Kind: "execution", Mode: "any", GroupID: "project_support", TimeoutHours: 24}, {Name: "开发验收", Kind: "acceptance", Mode: "any", GroupID: "applicant", TimeoutHours: 24}}}
	template := TemplateInput{Code: "resource-flow", Name: "资源申请", Kind: "resource", DepartmentID: department.ID, ProjectID: project, Environment: "development", Priority: 100, Definition: definition}
	templateID, err := s.PublishTemplate(ctx, admin, uuid.NewString(), "", template)
	if err != nil {
		t.Fatal(err)
	}
	draft := Draft{Title: "申请数据库与服务器", Kind: "resource", ProjectID: project, Form: Form{Background: "业务需要", Quantity: 1, AcceptanceCriteria: "可用"}}
	verifyConfigurationChecks(t, ctx, s, iam, admin, department.ID, session.User.DepartmentID, template, applicant, a, b)
	request, err := s.SaveDraft(ctx, applicant, uuid.NewString(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	detail := func(id string) Detail {
		t.Helper()
		d, err := s.Detail(ctx, admin, id)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	currentTask := func(id, user string) Task {
		t.Helper()
		d := detail(id)
		for _, task := range d.Tasks {
			if task.AssigneeID == user && task.NodeState == "ACTIVE" && (task.State == "PENDING" || task.State == "CLAIMED") {
				return task
			}
		}
		t.Fatal("active task missing", user)
		return Task{}
	}
	perform := func(id, user, operation string, input Command) CommandResult {
		t.Helper()
		input.Version = detail(id).Request.Version
		if input.Key == "" {
			input.Key = uuid.NewString()
		}
		result, err := s.Command(ctx, user, uuid.NewString(), id, operation, input)
		if err != nil {
			t.Fatal(operation, err)
		}
		return result
	}
	taskCommand := func(id, user, operation, decision string, manifest Manifest) {
		t.Helper()
		task := currentTask(id, user)
		perform(id, user, operation, Command{TaskID: task.ID, TaskVersion: task.Version, Decision: decision, Comment: "已核验", Manifest: manifest})
	}
	if _, err := s.Command(ctx, applicant, uuid.NewString(), request, "submit", Command{Version: 1, Key: uuid.NewString(), AssigneeID: a}); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("submit accepted a fictitious reassignment audit field", err)
	}
	perform(request, applicant, "submit", Command{})
	initial := detail(request)
	if len(initial.Tasks) != 2 {
		t.Fatal("self-approval candidate was not excluded")
	}
	task := currentTask(request, a)
	input := Command{Version: initial.Request.Version, TaskID: task.ID, TaskVersion: task.Version, Decision: "approve", Comment: "同意", Key: uuid.NewString()}
	first, err := s.Command(ctx, a, uuid.NewString(), request, "decide", input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := s.Command(ctx, a, uuid.NewString(), request, "decide", input)
	if err != nil || !replay.Replayed || replay.Version != first.Version {
		t.Fatal("command replay advanced twice", err)
	}
	input.Comment = "changed"
	if _, err := s.Command(ctx, a, uuid.NewString(), request, "decide", input); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("same key accepted different input", err)
	}
	task = currentTask(request, b)
	version := detail(request).Request.Version
	var wait sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := s.Command(ctx, b, uuid.NewString(), request, "decide", Command{Version: version, TaskID: task.ID, TaskVersion: task.Version, Decision: "approve", Comment: "同意", Key: uuid.NewString()})
			results <- err
		}()
	}
	wait.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, apperror.ErrConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal("concurrent decision duplicated")
	}
	d := detail(request)
	if d.Request.Status != "IN_APPROVAL" {
		t.Fatal("next approval missing")
	}
	for _, task := range d.Tasks {
		if task.NodeIndex == 1 && task.AssigneeID == a {
			t.Fatal("same person independently approved consecutive nodes")
		}
	}
	// A restarted worker delivers pending Outbox events and reminds without advancing state.
	if _, err := pool.Exec(ctx, `UPDATE workflow_nodes SET remind_at=now()-interval '1 hour' WHERE state='ACTIVE'`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			resultsErr := ProcessNotifications(ctx, pool)
			if resultsErr != nil {
				t.Error(resultsErr)
			}
		}()
	}
	wait.Wait()
	notices, err := s.Notifications(ctx, leader)
	if err != nil || len(notices) < 2 {
		t.Fatal("persistent notification delivery missing", err)
	}
	before := len(notices)
	if err := ProcessNotifications(ctx, pool); err != nil {
		t.Fatal(err)
	}
	notices, err = s.Notifications(ctx, leader)
	if err != nil || len(notices) != before {
		t.Fatal("Outbox delivery duplicated", err)
	}
	if detail(request).Request.Status != "IN_APPROVAL" {
		t.Fatal("timer auto-approved request")
	}
	taskCommand(request, leader, "decide", "approve", Manifest{})
	if detail(request).Request.Status != "APPROVED" {
		t.Fatal("approval did not create fulfillment")
	}
	taskCommand(request, operator, "claim", "", Manifest{})
	// A rejected manifest must not advance the task or consume the command key.
	beforeDelivery := detail(request)
	deliveryTask := currentTask(request, operator)
	invalidDelivery := Command{Version: beforeDelivery.Request.Version, TaskID: deliveryTask.ID, TaskVersion: deliveryTask.Version, Key: uuid.NewString(), Manifest: Manifest{AssetIDs: []string{asset}}}
	_, invalidErr := s.Command(ctx, operator, uuid.NewString(), request, "deliver", invalidDelivery)
	var validation *apperror.ValidationError
	if !errors.As(invalidErr, &validation) || len(validation.Fields) != 5 {
		t.Fatal("missing field-level delivery validation", invalidErr)
	}
	afterDelivery := detail(request)
	if afterDelivery.Request.Version != beforeDelivery.Request.Version || len(afterDelivery.Deliveries) != len(beforeDelivery.Deliveries) || len(afterDelivery.Events) != len(beforeDelivery.Events) || currentTask(request, operator).State != "CLAIMED" {
		t.Fatal("invalid delivery mutated request or task")
	}
	manifest := Manifest{AssetIDs: []string{asset}, Summary: "资源已登记", Runbook: "runbook-ref", Monitoring: "monitor-ref", Backup: "backup-ref", Responsibility: "开发使用、运维维护"}
	invalidDelivery.Manifest = manifest
	result, err := s.Command(ctx, operator, uuid.NewString(), request, "deliver", invalidDelivery)
	if err != nil || result.Replayed {
		t.Fatal("invalid delivery consumed the key", err)
	}
	replayedDelivery, err := s.Command(ctx, operator, uuid.NewString(), request, "deliver", invalidDelivery)
	if err != nil || !replayedDelivery.Replayed || replayedDelivery.Version != result.Version {
		t.Fatal("delivery replay failed", err)
	}
	if err := assets.SetDeleted(ctx, admin, uuid.NewString(), asset, "误删除", 1, true); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("active delivery asset deletion was not blocked", err)
	}
	taskCommand(request, applicant, "accept", "rework", Manifest{})
	if detail(request).Request.Status != "APPROVED" {
		t.Fatal("acceptance rework did not reactivate execution")
	}
	taskCommand(request, operator, "claim", "", Manifest{})
	taskCommand(request, operator, "deliver", "", manifest)
	taskCommand(request, applicant, "accept", "approve", Manifest{})
	completed := detail(request)
	if completed.Request.Status != "COMPLETED" || len(completed.Deliveries) != 2 {
		t.Fatal("delivery history or completion missing")
	}

	assigned, err := assets.Asset(ctx, applicant, asset)
	if err != nil || assigned.ProjectID != project || assigned.OwnerID != "" {
		t.Fatal("project acceptance did not allocate pool asset", err)
	}
	personalDefinition := Definition{Nodes: []Node{{Name: "个人申请审批", Kind: "approval", Mode: "any", GroupID: approvers, TimeoutHours: 24}, {Name: "个人运维", Kind: "execution", Mode: "any", GroupID: operations, TimeoutHours: 24}, {Name: "本人验收", Kind: "acceptance", Mode: "any", GroupID: "applicant", TimeoutHours: 24}}}
	if _, err := s.PublishTemplate(ctx, admin, uuid.NewString(), "", TemplateInput{ApplicationScope: "personal", Code: "personal-resource", Name: "个人资源申请", Kind: "resource", DepartmentID: department.ID, Environment: "development", Priority: 100, Definition: personalDefinition}); err != nil {
		t.Fatal(err)
	}
	personalAsset, err := assets.SaveAsset(ctx, admin, uuid.NewString(), "", cmdb.AssetInput{Code: "personal-pool-server", Name: "个人待交付服务器", TypeVersionID: "00000000-0000-4001-8000-000000000001", DepartmentID: department.ID, Environment: "development", Status: "registered", Attributes: map[string]any{"instance_id": "i-personal"}, Reason: "个人资源池"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assets.GrantResource(ctx, admin, uuid.NewString(), "asset", personalAsset, cmdb.GrantInput{UserID: leader}); err != nil {
		t.Fatal(err)
	}
	personalDraft := Draft{ApplicationScope: "personal", TargetEnvironment: "development", Title: "个人开发机", Kind: "resource", Form: draft.Form}
	personal, err := s.SaveDraft(ctx, applicant, uuid.NewString(), "", personalDraft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Detail(ctx, leader, personal); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("same department leaked personal request", err)
	}
	perform(personal, applicant, "submit", Command{})
	taskCommand(personal, a, "decide", "approve", Manifest{})
	taskCommand(personal, operator, "claim", "", Manifest{})
	personalManifest := manifest
	personalManifest.AssetIDs = []string{personalAsset}
	taskCommand(personal, operator, "deliver", "", personalManifest)
	beforeAcceptance, err := assets.Asset(ctx, admin, personalAsset)
	if err != nil || beforeAcceptance.OwnerID != "" {
		t.Fatal("ownership granted before acceptance", err)
	}
	if _, err := assets.Asset(ctx, applicant, personalAsset); err != nil {
		t.Fatal("applicant cannot inspect delivered asset", err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT reject_acceptance CHECK(action<>'request.delivery.accept') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	personalTask := currentTask(personal, applicant)
	_, err = s.Command(ctx, applicant, uuid.NewString(), personal, "accept", Command{Version: detail(personal).Request.Version, TaskID: personalTask.ID, TaskVersion: personalTask.Version, Key: uuid.NewString(), Decision: "approve", Comment: "验收"})
	if err == nil {
		t.Fatal("acceptance escaped audit failure")
	}
	rolledBack, err := assets.Asset(ctx, admin, personalAsset)
	if err != nil || rolledBack.OwnerID != "" || detail(personal).Request.Status != "WAITING_ACCEPTANCE" {
		t.Fatal("ownership escaped rollback", err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_events DROP CONSTRAINT reject_acceptance`); err != nil {
		t.Fatal(err)
	}
	taskCommand(personal, applicant, "accept", "approve", Manifest{})
	owned, err := assets.Asset(ctx, applicant, personalAsset)
	if err != nil || owned.OwnerID != applicant || owned.ProjectID != "" {
		t.Fatal("personal assignment missing", err)
	}
	if _, err := assets.Asset(ctx, leader, personalAsset); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("personal asset leaked to department peer", err)
	}
	visible, err := assets.Assets(ctx, leader, cmdb.Filter{Page: 1, PageSize: 100, Search: "personal-pool-server"}, false)
	if err != nil || visible.Total != 0 || len(visible.Items) != 0 {
		t.Fatal("personal asset leaked through search/count", err)
	}
	if err := assets.ReleasePersonalAsset(ctx, admin, uuid.NewString(), personalAsset, cmdb.ReleaseInput{Version: owned.Version - 1, Reason: "过期版本"}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("stale personal release accepted", err)
	}
	if err := assets.ReleasePersonalAsset(ctx, admin, uuid.NewString(), personalAsset, cmdb.ReleaseInput{Version: owned.Version, Reason: "个人资源归还"}); err != nil {
		t.Fatal(err)
	}
	if _, err := assets.Asset(ctx, applicant, personalAsset); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("revoked personal access survived release", err)
	}
	termination, err := s.SaveDraft(ctx, applicant, uuid.NewString(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	perform(termination, applicant, "submit", Command{})
	taskCommand(termination, a, "decide", "approve", Manifest{})
	taskCommand(termination, b, "decide", "approve", Manifest{})
	taskCommand(termination, leader, "decide", "approve", Manifest{})
	taskCommand(termination, operator, "claim", "", Manifest{})
	taskCommand(termination, operator, "deliver", "", manifest)
	taskCommand(termination, applicant, "accept", "rework", Manifest{})
	perform(termination, applicant, "cancel", Command{Comment: "返工前申请终止"})
	if detail(termination).Request.Status != "TERMINATION_PENDING" {
		t.Fatal("rework cancellation forgot prior external execution")
	}
	perform(termination, operator, "confirm-termination", Command{Comment: "资源保留并登记责任，已完成人工补偿核验"})
	if detail(termination).Request.Status != "TERMINATED" {
		t.Fatal("termination confirmation failed")
	}
	// Publishing affects new instances only. Returned instances retain old snapshots.
	returned, err := s.SaveDraft(ctx, applicant, uuid.NewString(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	perform(returned, applicant, "submit", Command{})
	taskCommand(returned, a, "decide", "return", Manifest{})
	draft.Version = detail(returned).Request.Version
	draft.Title = "修改后的申请"
	if _, err := s.SaveDraft(ctx, applicant, uuid.NewString(), returned, draft); err != nil {
		t.Fatal(err)
	}
	template.Version = 1
	template.Definition.Nodes[0].Name = "第二版组长会签"
	if _, err := s.PublishTemplate(ctx, admin, uuid.NewString(), templateID, template); err != nil {
		t.Fatal(err)
	}
	perform(returned, applicant, "submit", Command{})
	d = detail(returned)
	if d.Request.Revision != 2 {
		t.Fatal("returned request did not create new revision")
	}
	foundOld, foundNew := false, false
	for _, task := range d.Tasks {
		if task.Revision == 1 && task.Name == "开发组长会签" {
			foundOld = true
		}
		if task.Revision == 2 && task.Name == "第二版组长会签" {
			foundNew = true
		}
	}
	if !foundOld || !foundNew {
		t.Fatal("template snapshots overwritten")
	}
	// Membership changes cannot silently remove a required countersign vote.
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), approvers, identity.GroupInput{Code: "approvers", Name: "approvers", MemberIDs: []string{b}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	task = currentTask(returned, a)
	_, err = s.Command(ctx, a, uuid.NewString(), returned, "decide", Command{Version: d.Request.Version, TaskID: task.ID, TaskVersion: task.Version, Decision: "approve", Comment: "离组后投票", Key: uuid.NewString()})
	if !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("former member approved pending task", err)
	}
	perform(returned, admin, "reassign", Command{TaskID: task.ID, TaskVersion: task.Version, AssigneeID: leader, Comment: "离组替换，保留会签席位"})
	taskCommand(returned, leader, "decide", "approve", Manifest{})
	if detail(returned).Request.Status != "IN_APPROVAL" {
		t.Fatal("all-sign required vote was reduced")
	}
	perform(returned, applicant, "cancel", Command{Comment: "执行前取消"})
	if detail(returned).Request.Status != "CANCELLED" {
		t.Fatal("cancellation failed")
	}
	// A template with no qualified candidates blocks, never auto-passes.
	blocked, err := s.SaveDraft(ctx, applicant, uuid.NewString(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), approvers, identity.GroupInput{Code: "approvers", Name: "approvers", MemberIDs: []string{}, Version: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTemplateEnabled(ctx, admin, uuid.NewString(), templateID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTemplateEnabled(ctx, admin, uuid.NewString(), templateID, true); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("invalid template re-enabled", err)
	}
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), approvers, identity.GroupInput{Code: "approvers", Name: "approvers", MemberIDs: []string{a, b}, Version: 3}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTemplateEnabled(ctx, admin, uuid.NewString(), templateID, true); err != nil {
		t.Fatal(err)
	}
	// The submit check rejects a now-invalid configuration and preserves the draft.
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), approvers, identity.GroupInput{Code: "approvers", Name: "approvers", MemberIDs: []string{}, Version: 4}); err != nil {
		t.Fatal(err)
	}
	d = detail(blocked)
	if _, err := s.Command(ctx, applicant, uuid.NewString(), blocked, "submit", Command{Version: d.Request.Version, Key: uuid.NewString()}); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("invalid submit was not rejected", err)
	}
	if detail(blocked).Request.Status != "DRAFT" {
		t.Fatal("failed preflight changed draft")
	}
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), approvers, identity.GroupInput{Code: "approvers", Name: "approvers", MemberIDs: []string{a, b}, Version: 5}); err != nil {
		t.Fatal(err)
	}
	perform(blocked, applicant, "submit", Command{})
	// Later revocation still blocks activation rather than bypassing approval.
	if _, err := iam.SaveGroup(ctx, admin, uuid.NewString(), leaders, identity.GroupInput{Code: "leaders", Name: "leaders", MemberIDs: []string{}, Version: 1}); err != nil {
		t.Fatal(err)
	}
	taskCommand(blocked, a, "decide", "approve", Manifest{})
	taskCommand(blocked, b, "decide", "approve", Manifest{})
	if len(detail(blocked).Blocked) != 1 {
		t.Fatal("empty approval candidates did not block")
	}
	perform(blocked, admin, "reassign", Command{AssigneeID: leader, Comment: "安排有效代理"})
	if len(detail(blocked).Blocked) != 0 {
		t.Fatal("blocked node recovery failed")
	}
	// Audit failure rolls the state transition, tasks and Outbox back together.
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT reject_decision CHECK(action<>'workflow.task.approve') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	task = currentTask(blocked, leader)
	d = detail(blocked)
	_, err = s.Command(ctx, leader, uuid.NewString(), blocked, "decide", Command{Version: d.Request.Version, TaskID: task.ID, TaskVersion: task.Version, Decision: "approve", Comment: "同意", Key: uuid.NewString()})
	if err == nil {
		t.Fatal("decision persisted without audit")
	}
	if detail(blocked).Request.Version != d.Request.Version || currentTask(blocked, leader).Version != task.Version {
		t.Fatal("decision escaped rollback")
	}
}
