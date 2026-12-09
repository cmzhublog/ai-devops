package projects

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Input struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	DepartmentID   string `json:"department_id"`
	OwnerID        string `json:"owner_id"`
	SupportGroupID string `json:"support_group_id"`
	Environment    string `json:"environment"`
	Archived       bool   `json:"archived"`
	Version        int32  `json:"version"`
}
type Project struct {
	ID string `json:"id"`
	Input
}
type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, q: dbgen.New(pool)} }
func (s *Service) List(ctx context.Context, actor string) ([]Project, error) {
	scope, err := access.Scope(ctx, s.q, actor, "project.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListProjects(ctx, dbgen.ListProjectsParams{Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	items := []Project{}
	for _, r := range rows {
		items = append(items, Project{ID: r.ID, Input: Input{Code: r.Code, Name: r.Name, DepartmentID: r.DepartmentID, OwnerID: r.OwnerID, SupportGroupID: r.SupportGroupID, Environment: r.Environment, Archived: r.Archived, Version: r.Version}})
	}
	return items, nil
}
func (s *Service) Save(ctx context.Context, actor, requestID, id string, input Input) (string, error) {
	creating := id == ""
	action := "project.update"
	if creating {
		id = uuid.NewString()
		action = "project.create"
	}
	input.Name = strings.TrimSpace(input.Name)
	if !access.ID(id) {
		return "", apperror.ErrInvalid
	}
	fields := map[string]string{}
	if !regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`).MatchString(input.Code) {
		fields["code"] = "项目编码须为 3–64 位英文字母、数字、下划线（_）、短横线（-）或点（.），不能含空格或中文"
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 80 {
		fields["name"] = "项目名称须为 1–80 个字符，不能全为空白"
	}
	if !access.ID(input.DepartmentID) {
		fields["department_id"] = "请选择有效的负责部门"
	}
	if !access.ID(input.OwnerID) {
		fields["owner_id"] = "请选择所选部门内已启用的业务负责人"
	}
	if !access.ID(input.SupportGroupID) {
		fields["support_group_id"] = "请选择有效的运维支持用户组"
	}
	switch input.Environment {
	case "development", "testing", "staging", "production":
	default:
		fields["environment"] = "环境须为开发、测试、预发布或生产"
	}
	if !creating && input.Version < 1 {
		fields["version"] = "缺少项目版本，请刷新后重新编辑"
	}
	if creating && input.Archived {
		fields["archived"] = "新建项目默认为进行中，请创建后再归档"
	}
	if len(fields) > 0 {
		return "", apperror.InvalidFields(fields)
	}
	err := access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if err := access.Require(scope, input.DepartmentID); err != nil {
			return err
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.InvalidFields(map[string]string{"department_id": "负责部门不存在或已删除，请重新选择"})
			}
			return err
		}
		owner, err := q.FindManagedUser(ctx, input.OwnerID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.InvalidFields(map[string]string{"owner_id": "业务负责人不存在或已删除，请重新选择"})
			}
			return err
		}
		if !owner.Active {
			return apperror.InvalidFields(map[string]string{"owner_id": "业务负责人已停用，请选择启用用户"})
		}
		if owner.DepartmentID != input.DepartmentID {
			return apperror.InvalidFields(map[string]string{"owner_id": "业务负责人必须属于所选负责部门，请选择本部门的启用用户"})
		}
		if _, err := q.FindGroup(ctx, input.SupportGroupID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.InvalidFields(map[string]string{"support_group_id": "运维支持用户组不存在或已删除，请重新选择"})
			}
			return err
		}
		if creating {
			return q.InsertProject(ctx, dbgen.InsertProjectParams{ID: id, Code: input.Code, Name: input.Name, DepartmentID: input.DepartmentID, OwnerID: input.OwnerID, SupportGroupID: input.SupportGroupID, Environment: input.Environment})
		}
		if err := access.Project(ctx, q, actor, id); err != nil {
			return err
		}
		old, err := q.FindProject(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, old.DepartmentID); err != nil {
			return err
		}
		immutable := map[string]string{}
		if old.Code != input.Code {
			immutable["code"] = "项目编码创建后不可修改"
		}
		if old.DepartmentID != input.DepartmentID {
			immutable["department_id"] = "项目负责部门创建后不可直接修改"
		}
		if len(immutable) > 0 {
			return apperror.InvalidFields(immutable)
		}
		if err := access.Version(old.Version, input.Version); err != nil {
			return apperror.ConflictFields(map[string]string{"version": "项目已被其他人修改，请刷新后重新编辑"})
		}
		if old.Environment != input.Environment {
			count, err := q.ProjectAssetCount(ctx, id)
			if err != nil {
				return err
			}
			if count > 0 {
				return apperror.ProtectedFields(map[string]string{"environment": "项目已有资产、申请或云账号引用，不能更改环境；请为其他环境新建项目"})
			}
		}
		_, err = q.UpdateProject(ctx, dbgen.UpdateProjectParams{ID: id, Name: input.Name, OwnerID: input.OwnerID, SupportGroupID: input.SupportGroupID, Environment: input.Environment, Archived: input.Archived, Version: input.Version})
		return err
	})
	if creating && errors.Is(err, apperror.ErrConflict) {
		return "", apperror.ConflictFields(map[string]string{"code": "项目编码已存在，请使用其他编码"})
	}
	return id, err
}
func (s *Service) Delete(ctx context.Context, actor, requestID, id string, version int32) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "project.delete", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if err := access.Project(ctx, q, actor, id); err != nil {
			return err
		}
		old, err := q.FindProject(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, old.DepartmentID); err != nil {
			return err
		}
		if err := access.Version(old.Version, version); err != nil {
			return err
		}
		return q.DeleteProject(ctx, id)
	})
}
