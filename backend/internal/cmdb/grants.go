package cmdb

import (
	"context"
	"strings"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type GrantInput struct {
	UserID    string `json:"user_id"`
	GroupID   string `json:"group_id"`
	ExpiresAt string `json:"expires_at"`
}
type ResourceGrant struct {
	ID          string `json:"id"`
	SubjectName string `json:"subject_name"`
	ProjectID   string `json:"project_id"`
	AssetID     string `json:"asset_id"`
	GrantInput
}

func grantTarget(ctx context.Context, q *dbgen.Queries, scope authorization.Scope, kind, id string) (string, error) {
	if !access.ID(id) {
		return "", apperror.ErrInvalid
	}
	var department string
	switch kind {
	case "project":
		row, err := q.FindProject(ctx, id)
		if err != nil {
			return "", err
		}
		department = row.DepartmentID
	case "asset":
		row, err := q.FindAsset(ctx, id)
		if err != nil {
			return "", err
		}
		if err := access.Require(scope, row.DepartmentID); err != nil {
			return "", err
		}
		if row.ProjectID != "" {
			return "", apperror.InvalidFields(map[string]string{"project_id": "项目资产应通过项目访问授权管理，不能单独绕过项目授权"})
		}
		department = row.DepartmentID
	default:
		return "", apperror.ErrInvalid
	}
	return department, access.Require(scope, department)
}
func grantIDs(kind, id string) (string, string) {
	if kind == "project" {
		return id, ""
	}
	return "", id
}
func (s *Service) ResourceGrants(ctx context.Context, actor, kind, id string) ([]ResourceGrant, error) {
	scope, err := access.Scope(ctx, s.q, actor, "resource.access.manage")
	if err != nil {
		return nil, err
	}
	if _, err := grantTarget(ctx, s.q, scope, kind, id); err != nil {
		return nil, err
	}
	project, asset := grantIDs(kind, id)
	rows, err := s.q.ListResourceGrants(ctx, dbgen.ListResourceGrantsParams{ProjectID: project, AssetID: asset})
	if err != nil {
		return nil, err
	}
	items := []ResourceGrant{}
	for _, row := range rows {
		expires := ""
		if row.ExpiresAt.Valid {
			expires = row.ExpiresAt.Time.Format(time.RFC3339)
		}
		items = append(items, ResourceGrant{SubjectName: row.SubjectName, ID: row.ID, ProjectID: row.ProjectID, AssetID: row.AssetID, GrantInput: GrantInput{UserID: row.UserID, GroupID: row.GroupID, ExpiresAt: expires}})
	}
	return items, nil
}
func (s *Service) GrantResource(ctx context.Context, actor, requestID, kind, target string, input GrantInput) (string, error) {
	if (input.UserID == "") == (input.GroupID == "") || (input.UserID != "" && !access.ID(input.UserID)) || (input.GroupID != "" && !access.ID(input.GroupID)) {
		return "", apperror.InvalidFields(map[string]string{"subject": "请选择一个有效用户或用户组"})
	}
	expires := pgtype.Timestamptz{}
	if input.ExpiresAt != "" {
		value, err := time.Parse(time.RFC3339, input.ExpiresAt)
		if err != nil || !value.After(time.Now()) {
			return "", apperror.InvalidFields(map[string]string{"expires_at": "有效期须为未来的 RFC3339 时间"})
		}
		expires = pgtype.Timestamptz{Time: value, Valid: true}
	}
	id := uuid.NewString()
	err := access.Write(ctx, s.pool, actor, requestID, "resource.access.manage", target, func(q *dbgen.Queries, scope authorization.Scope) error {
		department, err := grantTarget(ctx, q, scope, kind, target)
		if err != nil {
			return err
		}
		if input.UserID != "" {
			user, err := q.FindManagedUser(ctx, input.UserID)
			if err != nil {
				return err
			}
			if !user.Active {
				return apperror.ErrProtected
			}
			actions := []string{"cmdb.asset.read"}
			if kind == "project" {
				actions = append(actions, "project.read", "cloud.account.read", "cloud.sync.read", "request.create")
			}
			allowed := false
			for _, action := range actions {
				scope, err := authorization.NewService(q).ScopeFor(ctx, input.UserID, action)
				if err != nil {
					return err
				}
				if scope.Contains(department) {
					allowed = true
					break
				}
			}
			if !allowed {
				return apperror.InvalidFields(map[string]string{"user_id": "接收人须先具备覆盖资源部门的相关操作权限"})
			}

		} else if _, err := q.FindGroup(ctx, input.GroupID); err != nil {
			return err
		}
		project, asset := grantIDs(kind, target)
		existing, err := q.ListResourceGrants(ctx, dbgen.ListResourceGrantsParams{ProjectID: project, AssetID: asset})
		if err != nil {
			return err
		}
		if len(existing) >= 500 {
			return apperror.InvalidFields(map[string]string{"subject": "每个对象最多保留 500 条授权，请先清理失效记录"})
		}
		return q.InsertResourceGrant(ctx, dbgen.InsertResourceGrantParams{ID: id, ProjectID: project, AssetID: asset, UserID: input.UserID, GroupID: input.GroupID, ExpiresAt: expires, Actor: actor})
	})
	return id, err
}
func (s *Service) RevokeResource(ctx context.Context, actor, requestID, kind, target, id string) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "resource.access.manage", target, func(q *dbgen.Queries, scope authorization.Scope) error {
		if _, err := grantTarget(ctx, q, scope, kind, target); err != nil {
			return err
		}
		project, asset := grantIDs(kind, target)
		count, err := q.DeleteResourceGrant(ctx, dbgen.DeleteResourceGrantParams{ID: id, ProjectID: project, AssetID: asset})
		if err != nil {
			return err
		}
		if count != 1 {
			return apperror.ErrNotFound
		}
		return nil
	})
}

type ReleaseInput struct {
	Version int32  `json:"version"`
	Reason  string `json:"reason"`
}

func (s *Service) ReleasePersonalAsset(ctx context.Context, actor, requestID, id string, input ReleaseInput) error {
	if input.Version < 1 || strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 500 {
		return apperror.InvalidFields(map[string]string{"reason": "请填写收回原因（1–500 UTF-8 字节），并刷新确认资产版本"})
	}
	return access.Write(ctx, s.pool, actor, requestID, "resource.access.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if _, err := grantTarget(ctx, q, scope, "asset", id); err != nil {
			return err
		}
		asset, err := q.FindAsset(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Version(asset.Version, input.Version); err != nil {
			return err
		}
		reserved, err := q.AssetReservedByOtherRequest(ctx, dbgen.AssetReservedByOtherRequestParams{Asset: id, Request: "00000000-0000-0000-0000-000000000000"})
		if err != nil {
			return err
		}
		if reserved {
			return apperror.ErrProtected
		}
		count, err := q.ReleasePersonalAsset(ctx, dbgen.ReleasePersonalAssetParams{ID: id, Actor: actor, Version: input.Version})
		if err != nil {
			return err
		}
		if count != 1 {
			return apperror.ErrConflict
		}
		if err := q.ClearAssetGrants(ctx, id); err != nil {
			return err
		}
		return q.RecordAssetRevision(ctx, dbgen.RecordAssetRevisionParams{ID: id, Actor: actor, Reason: "收回个人授权：" + strings.TrimSpace(input.Reason)})
	})
}
