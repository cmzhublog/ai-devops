package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/google/uuid"
)

func TestModelSecurityAndValidation(t *testing.T) {
	valid := json.RawMessage(`{"type":"object","additionalProperties":false,"required":["port"],"properties":{"port":{"type":"integer","minimum":1,"maximum":65535}}}`)
	if err := validateAttributes(valid, map[string]any{"port": float64(6379)}); err != nil {
		t.Fatal(err)
	}
	for _, attributes := range []map[string]any{{"port": float64(0)}, {"port": "6379"}, {"port": float64(6379), "extra": true}, {}} {
		if err := validateAttributes(valid, attributes); !errors.Is(err, apperror.ErrInvalid) {
			t.Fatal("invalid attributes accepted", err)
		}
	}
	for _, raw := range []string{`{"$ref":"file:///etc/passwd"}`, `{"type":"object","additionalProperties":true,"properties":{}}`, `{"type":"object","additionalProperties":false,"properties":{"items":{"type":"array","items":{"type":"string","maxLength":2}}}}`} {
		if _, err := compileSchema([]byte(raw)); err == nil {
			t.Fatal("unsafe schema accepted")
		}
	}
}
func TestAssetsIsolationHistoryIPAndAtomicImport(t *testing.T) {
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
	actor := session.User.ID
	s := NewService(pool)
	a, err := iam.CreateDepartment(ctx, actor, uuid.NewString(), identity.CreateDepartmentInput{Name: "资产部门"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := iam.CreateDepartment(ctx, actor, uuid.NewString(), identity.CreateDepartmentInput{Name: "隔离部门"})
	if err != nil {
		t.Fatal(err)
	}
	schema := json.RawMessage(`{"type":"object","additionalProperties":false,"required":["endpoint"],"properties":{"endpoint":{"type":"string","maxLength":100,"x-unique":true},"port":{"type":"integer","minimum":1,"maximum":65535}}}`)
	model, err := s.PublishType(ctx, actor, uuid.NewString(), "", TypeInput{Code: "redis", Name: "Redis", Schema: schema})
	if err != nil {
		t.Fatal(err)
	}
	types, err := s.Types(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	versionID := ""
	for _, kind := range types {
		if kind.ID == model {
			versionID = kind.VersionID
		}
	}
	draft := AssetInput{Code: "redis-1", Name: "Redis 1", TypeVersionID: versionID, DepartmentID: a.ID, Environment: "development", Status: "registered", Attributes: map[string]any{"endpoint": "cache.example", "port": float64(6379)}, Reason: "登记"}
	id, err := s.SaveAsset(ctx, actor, uuid.NewString(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := draft
	duplicate.Code = "redis-2"
	if _, err := s.SaveAsset(ctx, actor, uuid.NewString(), "", duplicate); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("unique field violated", err)
	}
	bad := draft
	bad.Code = "import-2"
	bad.Attributes = map[string]any{"endpoint": "bad", "port": float64(0)}
	good := draft
	good.Code = "import-1"
	good.Attributes = map[string]any{"endpoint": "import.example"}
	if _, err := s.Import(ctx, actor, uuid.NewString(), []AssetInput{good, bad}); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatal("invalid import accepted", err)
	}
	page, err := s.Assets(ctx, actor, Filter{Page: 1, PageSize: 20, Search: "import-"}, false)
	if err != nil || page.Total != 0 {
		t.Fatal("import not atomic", err)
	}
	limited, err := iam.CreateUser(ctx, actor, uuid.NewString(), identity.CreateUserInput{Username: "limited", DisplayName: "受限", DepartmentID: b.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	role, err := iam.SaveRole(ctx, actor, uuid.NewString(), "", identity.RoleInput{Code: "asset-reader", Name: "读取", Permissions: []string{"cmdb.asset.read", "cmdb.asset.export", "cmdb.asset.update", "cmdb.ip.manage"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, actor, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: limited.ID, ScopeKind: "department", DepartmentID: b.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Asset(ctx, limited.ID, id); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("cross department read accepted", err)
	}
	page, err = s.Assets(ctx, limited.ID, Filter{Page: 1, PageSize: 20}, true)
	if err != nil || page.Total != 0 {
		t.Fatal("export leaked assets", err)
	}
	ip, err := s.SaveIP(ctx, actor, uuid.NewString(), "", IPInput{NetworkSpace: "vpc-a", Address: "2001:0db8::1", DepartmentID: a.ID, AssetID: id})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIP(ctx, actor, uuid.NewString(), "", IPInput{NetworkSpace: "vpc-a", Address: "2001:db8:0::1", DepartmentID: a.ID}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("IP normalization uniqueness failed", err)
	}
	if _, err := s.SaveIP(ctx, actor, uuid.NewString(), "", IPInput{NetworkSpace: "vpc-b", Address: "2001:db8::1", DepartmentID: b.ID}); err != nil {
		t.Fatal("separate spaces should permit same address", err)
	}
	if err := s.SetDeleted(ctx, actor, uuid.NewString(), id, "删除", 1, true); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("assigned IP not protected", err)
	}
	if err := s.DeleteIP(ctx, actor, uuid.NewString(), ip, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("assigned IP deletion not protected", err)
	}
	if _, err := s.SaveIP(ctx, actor, uuid.NewString(), ip, IPInput{NetworkSpace: "vpc-a", Address: "2001:db8::1", DepartmentID: a.ID, Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDeleted(ctx, actor, uuid.NewString(), id, "退役", 1, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAsset(ctx, actor, uuid.NewString(), "", duplicate); err != nil {
		t.Fatal("retired unique keys should be released", err)
	}
	if err := s.SetDeleted(ctx, actor, uuid.NewString(), id, "恢复", 2, false); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("restored duplicate unique key accepted", err)
	}
	history, err := s.History(ctx, actor, id)
	if err != nil || len(history) != 2 || history[0].Version != 2 {
		t.Fatal("history missing", err)
	}
	if err := iam.DeleteDepartment(ctx, actor, uuid.NewString(), a.ID, 1); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("department deleted with assets or IPs", err)
	}
	// Auditing failure must roll back the asset and its uniqueness entries.
	if _, err := pool.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT reject_asset_write CHECK(action<>'cmdb.asset.create') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	rollback := good
	rollback.Code = "rollback"
	if _, err := s.SaveAsset(ctx, actor, uuid.NewString(), "", rollback); err == nil {
		t.Fatal("write succeeded without audit")
	}
	page, err = s.Assets(ctx, actor, Filter{Page: 1, PageSize: 20, Search: "rollback"}, false)
	if err != nil || page.Total != 0 {
		t.Fatal("asset write escaped rollback", err)
	}
}

func TestRelationCardinalityAndHiddenEndpoints(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	iam, err := identity.NewService(pool, authorization.NewService(dbgen.New(pool)))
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
	s := NewService(pool)
	a, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "关系A"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "关系B"})
	if err != nil {
		t.Fatal(err)
	}
	create := func(code, department string) string {
		t.Helper()
		id, err := s.SaveAsset(ctx, admin, uuid.NewString(), "", AssetInput{Code: code, Name: code, TypeVersionID: "00000000-0000-4001-8000-000000000003", DepartmentID: department, Environment: "development", Status: "registered", Attributes: map[string]any{}, Reason: "关系测试"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a1, a2, b1 := create("asset-a1", a.ID), create("asset-a2", a.ID), create("secret-b1", b.ID)
	kind, err := s.CreateRelationType(ctx, admin, uuid.NewString(), RelationType{Code: "depends-on", Name: "依赖", SourceTypeID: "00000000-0000-4000-8000-000000000003", TargetTypeID: "00000000-0000-4000-8000-000000000003", Cardinality: "one_to_many"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRelation(ctx, admin, uuid.NewString(), RelationInput{TypeID: kind, SourceID: a1, TargetID: a2}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRelation(ctx, admin, uuid.NewString(), RelationInput{TypeID: kind, SourceID: b1, TargetID: a2}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("one-to-many target accepted two sources", err)
	}
	hidden, err := s.CreateRelation(ctx, admin, uuid.NewString(), RelationInput{TypeID: kind, SourceID: a1, TargetID: b1})
	if err != nil {
		t.Fatal(err)
	}
	user, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "relation-reader", DisplayName: "关系读取", DepartmentID: a.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "relation-scoped", Name: "范围关系", Permissions: []string{"cmdb.asset.read", "cmdb.relation.read", "cmdb.relation.manage"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: user.ID, ScopeKind: "department", DepartmentID: a.ID}); err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{a1, a2} {
		if _, err := s.GrantResource(ctx, admin, uuid.NewString(), "asset", asset, GrantInput{UserID: user.ID}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Relations(ctx, user.ID, a1)
	if err != nil || len(rows) != 1 || rows[0].TargetName == "secret-b1" {
		t.Fatal("relation leaked hidden endpoint", err)
	}
	if err := s.DeleteRelation(ctx, user.ID, uuid.NewString(), hidden); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("cross-department relation deletion allowed", err)
	}
	if err := s.SetDeleted(ctx, admin, uuid.NewString(), a1, "删除", 1, true); !errors.Is(err, apperror.ErrProtected) {
		t.Fatal("asset dependencies not protected", err)
	}
}
