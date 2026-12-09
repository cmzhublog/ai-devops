package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/cmzhublog/ai-devops/backend/internal/integrations/cloudsync"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/secretbox"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/cmzhublog/ai-devops/backend/internal/workflow"
	"github.com/google/uuid"
)

func TestBusinessHTTPSContracts(t *testing.T) {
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
	keyringPath := filepath.Join(t.TempDir(), "cloud-keyring.json")
	rawKeyring, err := json.Marshal(map[string]any{"active": "http-test", "keys": map[string]string{"http-test": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("h", 32)))}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyringPath, rawKeyring, 0600); err != nil {
		t.Fatal(err)
	}
	vault, err := secretbox.Load(keyringPath)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(NewRouterWithCloudService(iam, auth, []string{"https://console.example"}, slog.New(slog.NewTextHandler(io.Discard, nil)), pool, cloudsync.NewServiceWithCredentials(pool, vault)))
	defer server.Close()
	client := server.Client()
	cookie := ""
	csrf := ""
	call := func(method, path string, input any, status int, version string) map[string]json.RawMessage {
		t.Helper()
		var payload []byte
		if input != nil {
			var err error
			payload, err = json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequest(method, server.URL+"/api/v1"+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "https://console.example")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "ai-devops")
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("Cookie", cookie)
		if version != "" {
			req.Header.Set("If-Match", version)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != status {
			t.Fatalf("%s %s expected %d, got %d", method, path, status, res.StatusCode)
		}
		if path == "/auth/login" {
			for _, c := range res.Cookies() {
				if c.Name == cookieName {
					cookie = c.Name + "=" + c.Value
				}
			}
		}
		result := map[string]json.RawMessage{}
		if status != 204 {
			if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	field := func(row map[string]json.RawMessage, name string) string {
		t.Helper()
		var result string
		if err := json.Unmarshal(row[name], &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	login := call("POST", "/auth/login", identity.LoginInput{Username: "admin", Password: password}, 200, "")
	csrf = field(login, "csrf_token")
	var user identity.User
	if err := json.Unmarshal(login["user"], &user); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/asset-types", "/assets", "/asset-groups", "/asset-relation-types", "/ip-addresses", "/projects", "/workflow-templates", "/requests", "/notifications", "/cloud/accounts", "/cloud/jobs", "/cloud/schedules", "/directory/status", "/audit-events"} {
		call("GET", path, nil, 200, "")
	}
	group := field(call("POST", "/groups", identity.GroupInput{Code: "http-ops", Name: "运维支持", MemberIDs: []string{}}, 201, ""), "id")
	wrongDepartment := field(call("POST", "/departments", identity.CreateDepartmentInput{Name: "其他负责部门"}, 201, ""), "id")
	badProject := call("POST", "/projects", map[string]any{"code": "th_project", "name": "泰国项目", "department_id": wrongDepartment, "owner_id": user.ID, "support_group_id": group, "environment": "development", "archived": false}, 400, "")
	var fieldErrors map[string]string
	if err := json.Unmarshal(badProject["field_errors"], &fieldErrors); err != nil || fieldErrors["owner_id"] == "" || len(fieldErrors) != 1 {
		t.Fatal("project owner mismatch did not return precise field error", err)
	}
	filtered := call("GET", "/users?department_id="+wrongDepartment+"&active_only=true", nil, 200, "")
	var filteredTotal int64
	if err := json.Unmarshal(filtered["total"], &filteredTotal); err != nil || filteredTotal != 0 {
		t.Fatal("HTTP department user filter ignored", err)
	}
	project := field(call("POST", "/projects", map[string]any{"code": "http-project", "name": "HTTPS 项目", "department_id": user.DepartmentID, "owner_id": user.ID, "support_group_id": group, "environment": "development", "archived": false}, 201, ""), "id")
	grant := field(call("POST", "/projects/"+project+"/grants", cmdb.GrantInput{UserID: user.ID}, 201, ""), "id")
	grants := call("GET", "/projects/"+project+"/grants", nil, 200, "")
	var grantRows []cmdb.ResourceGrant
	if err := json.Unmarshal(grants["items"], &grantRows); err != nil || len(grantRows) != 1 || grantRows[0].SubjectName == "" {
		t.Fatal("resource grant contract invalid", err)
	}
	call("POST", "/projects/"+project+"/grants", cmdb.GrantInput{UserID: user.ID, GroupID: group}, 400, "")
	call("DELETE", "/projects/"+project+"/grants/"+grant, nil, 204, "")
	cloudInput := cloudsync.AccountInput{Code: "http-cloud", Name: "HTTP 加密凭据", AccessKeyID: "TestAccessKeyID0001", AccessKeySecret: "TestSecret0000000001", DepartmentID: user.DepartmentID, ProjectID: project, Region: "cn-hangzhou", Environment: "development", Enabled: false}
	cloudID := field(call("POST", "/cloud/accounts", cloudInput, 201, ""), "id")

	scheduleInput := cloudsync.ScheduleInput{Name: "HTTP 定时计划", AccountID: cloudID, TypeCode: "ecs", CronExpression: "0 2 * * *", Timezone: "Asia/Shanghai", Enabled: false}
	scheduleID := field(call("POST", "/cloud/schedules", scheduleInput, 201, ""), "id")
	schedulesResponse := call("GET", "/cloud/schedules", nil, 200, "")
	var plans []cloudsync.Schedule
	if err := json.Unmarshal(schedulesResponse["items"], &plans); err != nil || len(plans) != 1 || plans[0].NextRunAt != nil {
		t.Fatal("paused schedule contract invalid", err)
	}
	scheduleInput.Version = 1
	scheduleInput.Enabled = true
	call("PUT", "/cloud/schedules/"+scheduleID, scheduleInput, 409, "")
	scheduleInput.Enabled = false
	scheduleInput.CronExpression = "0 * * * *"
	call("PUT", "/cloud/schedules/"+scheduleID, scheduleInput, 200, "")
	call("PUT", "/cloud/schedules/"+scheduleID, scheduleInput, 409, "")
	call("GET", "/cloud/schedules/"+scheduleID+"/runs", nil, 200, "")
	call("DELETE", "/cloud/schedules/"+scheduleID, nil, 204, "2")
	scheduleInput.CronExpression = "0 * * * * *"
	invalidSchedule := call("POST", "/cloud/schedules", scheduleInput, 400, "")
	var scheduleErrors map[string]string
	if err := json.Unmarshal(invalidSchedule["field_errors"], &scheduleErrors); err != nil || scheduleErrors["cron_expression"] == "" {
		t.Fatal("invalid cron lacked field guidance", err)
	}
	publicCloud := call("GET", "/cloud/accounts", nil, 200, "")
	if bytes.Contains(publicCloud["items"], []byte(cloudInput.AccessKeySecret)) || bytes.Contains(publicCloud["items"], []byte("access_key_secret")) {
		t.Fatal("HTTPS response leaked SK")
	}
	stored, err := dbgen.New(pool).FindCloudCredentials(ctx, cloudID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.SecretCiphertext == cloudInput.AccessKeySecret || !strings.HasPrefix(stored.SecretCiphertext, "v1:http-test:") {
		t.Fatal("HTTP write did not encrypt SK")
	}
	call("POST", "/cloud/jobs", map[string]string{"account_id": cloudID, "type_code": "ecs"}, 409, "")
	cloudInput.Version = 1
	cloudInput.AccessKeySecret = ""
	cloudInput.Name = "保留 SK"
	call("PUT", "/cloud/accounts/"+cloudID, cloudInput, 200, "")
	afterEdit, err := dbgen.New(pool).FindCloudCredentials(ctx, cloudID)
	if err != nil || afterEdit.SecretCiphertext != stored.SecretCiphertext {
		t.Fatal("HTTP ordinary edit changed SK")
	}
	input := cmdb.AssetInput{Code: "http-ecs", Name: "HTTPS 云资源", TypeVersionID: "00000000-0000-4001-8000-000000000001", DepartmentID: user.DepartmentID, ProjectID: project, Environment: "development", Status: "registered", Description: "契约验证", Metadata: map[string]any{}, Attributes: map[string]any{"instance_id": "i-https"}, Reason: "登记"}
	asset := field(call("POST", "/assets", input, 201, ""), "id")
	input.Name = "已编辑"
	input.Version = 1
	call("PUT", "/assets/"+asset, input, 200, "")
	call("GET", "/assets/"+asset+"/history", nil, 200, "")
	call("DELETE", "/assets/"+asset, map[string]any{"reason": "回收站验证", "version": 2}, 204, "2")
	call("POST", "/assets/"+asset+"/restore", map[string]any{"reason": "恢复验证", "version": 3}, 204, "")
	template := workflow.TemplateInput{Code: "http-template", Name: "HTTPS 流程", Kind: "resource", DepartmentID: user.DepartmentID, ProjectID: project, Environment: "development", Priority: 1, Definition: workflow.Definition{Nodes: []workflow.Node{{Name: "审批", Kind: "approval", Mode: "all", GroupID: group, TimeoutHours: 24}, {Name: "执行", Kind: "execution", Mode: "any", GroupID: "project_support", TimeoutHours: 24}, {Name: "验收", Kind: "acceptance", Mode: "any", GroupID: "applicant", TimeoutHours: 24}}}}
	reportResponse := call("POST", "/workflow-templates/validate", template, 200, "")
	var configValid bool
	if err := json.Unmarshal(reportResponse["valid"], &configValid); err != nil || configValid {
		t.Fatal("empty group incorrectly passed configuration check", err)
	}
	call("POST", "/workflow-templates", template, 400, "")
	reviewer := field(call("POST", "/users", identity.CreateUserInput{Username: "http-approver", DisplayName: "审批测试", DepartmentID: user.DepartmentID, Password: password}, 201, ""), "id")
	roleID := field(call("POST", "/roles", identity.RoleInput{Code: "http-approver", Name: "审批测试", Permissions: []string{"workflow.task.approve", "request.fulfillment.execute", "request.read", "cmdb.asset.read"}}, 201, ""), "id")
	call("POST", "/role-bindings", identity.BindingInput{RoleID: roleID, SubjectType: "user", SubjectID: reviewer, ScopeKind: "department", DepartmentID: user.DepartmentID}, 201, "")
	call("PUT", "/groups/"+group, identity.GroupInput{Code: "http-ops", Name: "运维支持", MemberIDs: []string{reviewer}, Version: 1}, 200, "")
	call("POST", "/workflow-templates", template, 201, "")
	call("PUT", "/groups/"+group, identity.GroupInput{Code: "http-ops", Name: "运维支持", MemberIDs: []string{}, Version: 2}, 200, "")
	request := field(call("POST", "/requests", workflow.Draft{Title: "HTTPS 申请", Kind: "resource", ProjectID: project, Form: workflow.Form{Background: "业务验证", Quantity: 1, AcceptanceCriteria: "可运行"}}, 201, ""), "id")
	submit := workflow.Command{Version: 1, Key: uuid.NewString()}
	call("POST", "/requests/"+request+"/commands/submit", submit, 400, "")
	call("PUT", "/groups/"+group, identity.GroupInput{Code: "http-ops", Name: "运维支持", MemberIDs: []string{reviewer}, Version: 3}, 200, "")
	submit.Key = uuid.NewString()
	call("POST", "/requests/"+request+"/commands/submit", submit, 200, "")
	detail := call("GET", "/requests/"+request, nil, 200, "")
	var blocked []workflow.BlockedNode
	if err := json.Unmarshal(detail["blocked_nodes"], &blocked); err != nil || len(blocked) != 0 {
		t.Fatal("fixed configuration should not create a blocked node", err)
	}
	cancel := workflow.Command{Version: 2, Key: uuid.NewString(), Comment: "契约验证结束"}
	call("POST", "/requests/"+request+"/commands/cancel", cancel, 200, "")
	replay := call("POST", "/requests/"+request+"/commands/cancel", cancel, 200, "")
	var replayed bool
	if err := json.Unmarshal(replay["replayed"], &replayed); err != nil || !replayed {
		t.Fatal("HTTP command replay not recognized", err)
	}
	call("POST", "/directory/users", identity.DirectoryUserInput{Username: "not-configured", DepartmentID: user.DepartmentID}, 409, "")
}
