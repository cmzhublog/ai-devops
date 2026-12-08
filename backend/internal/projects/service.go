package projects

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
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
	rows, err := s.q.ListProjects(ctx, dbgen.ListProjectsParams{AllScope: scope.All, Departments: scope.DepartmentIDs})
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
	if !access.ID(id) || !access.ID(input.DepartmentID) || !access.ID(input.OwnerID) || !access.ID(input.SupportGroupID) || !regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`).MatchString(input.Code) || strings.TrimSpace(input.Name) == "" || utf8.RuneCountInString(input.Name) > 80 {
		return "", apperror.ErrInvalid
	}
	switch input.Environment {
	case "development", "testing", "staging", "production":
	default:
		return "", apperror.ErrInvalid
	}
	err := access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if err := access.Require(scope, input.DepartmentID); err != nil {
			return err
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		owner, err := q.FindManagedUser(ctx, input.OwnerID)
		if err != nil {
			return err
		}
		if !owner.Active || owner.DepartmentID != input.DepartmentID {
			return apperror.ErrInvalid
		}
		if _, err := q.FindGroup(ctx, input.SupportGroupID); err != nil {
			return err
		}
		if creating {
			return q.InsertProject(ctx, dbgen.InsertProjectParams{ID: id, Code: input.Code, Name: input.Name, DepartmentID: input.DepartmentID, OwnerID: input.OwnerID, SupportGroupID: input.SupportGroupID, Environment: input.Environment})
		}
		old, err := q.FindProject(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, old.DepartmentID); err != nil {
			return err
		}
		if old.Code != input.Code || old.DepartmentID != input.DepartmentID {
			return apperror.ErrInvalid
		}
		if err := access.Version(old.Version, input.Version); err != nil {
			return err
		}
		if old.Environment != input.Environment {
			count, err := q.ProjectAssetCount(ctx, id)
			if err != nil {
				return err
			}
			if count > 0 {
				return apperror.ErrProtected
			}
		}
		_, err = q.UpdateProject(ctx, dbgen.UpdateProjectParams{ID: id, Name: input.Name, OwnerID: input.OwnerID, SupportGroupID: input.SupportGroupID, Environment: input.Environment, Archived: input.Archived, Version: input.Version})
		return err
	})
	return id, err
}
func (s *Service) Delete(ctx context.Context, actor, requestID, id string, version int32) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "project.delete", id, func(q *dbgen.Queries, scope authorization.Scope) error {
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
