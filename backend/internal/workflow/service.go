package workflow

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, q: dbgen.New(pool)} }
func validName(value string) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= 120
}
func applicationScope(value string) string {
	if value == "" {
		return "project"
	}
	return value
}
func validKind(value string) bool {
	return slices.Contains([]string{"resource", "access", "change", "renewal", "retirement", "transfer"}, value)
}
func (s *Service) Templates(ctx context.Context, actor string) ([]Template, error) {
	if _, err := access.Scope(ctx, s.q, actor, "workflow.template.read"); err != nil {
		return nil, err
	}
	rows, err := s.q.ListWorkflowTemplates(ctx)
	if err != nil {
		return nil, err
	}
	items := []Template{}
	for _, r := range rows {
		definition, err := decode[Definition](r.Definition)
		if err != nil {
			return nil, err
		}
		items = append(items, Template{ID: r.ID, VersionID: r.VersionID, Enabled: r.Enabled, TemplateInput: TemplateInput{ApplicationScope: r.ApplicationScope, Code: r.Code, Name: r.Name, Kind: r.RequestKind, DepartmentID: r.DepartmentID, ProjectID: r.ProjectID, Environment: r.Environment, Priority: r.Priority, Version: r.Version, Definition: definition}})
	}
	return items, nil
}
func validateDefinition(def Definition) error {
	if len(def.Nodes) < 3 || len(def.Nodes) > 10 {
		return apperror.ErrInvalid
	}
	for index, node := range def.Nodes {
		if !validName(node.Name) || node.TimeoutHours < 1 || node.TimeoutHours > 720 {
			return apperror.ErrInvalid
		}
		if index < len(def.Nodes)-2 {
			if node.Kind != "approval" || !access.ID(node.GroupID) || !slices.Contains([]string{"any", "all"}, node.Mode) {
				return apperror.ErrInvalid
			}
		} else if index == len(def.Nodes)-2 {
			if node.Kind != "execution" || node.Mode != "any" || (node.GroupID != "project_support" && !access.ID(node.GroupID)) {
				return apperror.ErrInvalid
			}
		} else if node.Kind != "acceptance" || node.GroupID != "applicant" || node.Mode != "any" {
			return apperror.ErrInvalid
		}
	}
	return nil
}
func (s *Service) PublishTemplate(ctx context.Context, actor, requestID, id string, input TemplateInput) (string, error) {
	input.ApplicationScope = applicationScope(input.ApplicationScope)
	if !slices.Contains([]string{"project", "personal"}, input.ApplicationScope) || (input.ApplicationScope == "personal" && input.ProjectID != "") {
		return "", apperror.ErrInvalid
	}
	if input.ApplicationScope == "personal" {
		for _, node := range input.Definition.Nodes {
			if node.GroupID == "project_support" {
				return "", apperror.InvalidFields(map[string]string{"definition": "个人申请模板须指定固定运维用户组"})
			}
		}
	}

	creating := id == ""
	if creating {
		id = uuid.NewString()
	}
	if !access.ID(id) || !regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`).MatchString(input.Code) || !validName(input.Name) || !validKind(input.Kind) || (input.DepartmentID != "" && !access.ID(input.DepartmentID)) || (input.ProjectID != "" && !access.ID(input.ProjectID)) || (input.Environment != "*" && !cmdb.EnvironmentValid(input.Environment)) || input.Priority < 0 || input.Priority > 1000 {
		return "", apperror.ErrInvalid
	}
	if err := validateDefinition(input.Definition); err != nil {
		return "", err
	}
	definition, err := json.Marshal(input.Definition)
	if err != nil {
		return "", err
	}
	err = access.Write(ctx, s.pool, actor, requestID, "workflow.template.manage", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		report, err := checkConfiguration(ctx, q, input, "")
		if err != nil {
			return err
		}
		if err := configurationError(report); err != nil {
			return err
		}
		version := int32(1)
		if creating {
			if err := q.InsertWorkflowTemplate(ctx, dbgen.InsertWorkflowTemplateParams{ID: id, Code: input.Code, Name: input.Name}); err != nil {
				return err
			}
		} else {
			templates, err := q.ListWorkflowTemplates(ctx)
			if err != nil {
				return err
			}
			found := false
			for _, r := range templates {
				if r.ID == id {
					found = true
					if r.Code != input.Code || r.Name != input.Name {
						return apperror.ErrInvalid
					}
					if r.Version >= version {
						version = r.Version + 1
					}
				}
			}
			if !found {
				return apperror.ErrNotFound
			}
			if err := access.Version(version-1, input.Version); err != nil {
				return err
			}
		}
		return q.InsertWorkflowTemplateVersion(ctx, dbgen.InsertWorkflowTemplateVersionParams{ID: uuid.NewString(), TemplateID: id, Version: version, RequestKind: input.Kind, DepartmentID: input.DepartmentID, ProjectID: input.ProjectID, Environment: input.Environment, Priority: input.Priority, Definition: definition, ApplicationScope: input.ApplicationScope})
	})
	return id, err
}
func (s *Service) SetTemplateEnabled(ctx context.Context, actor, requestID, id string, enabled bool) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "workflow.template.manage", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		rows, err := q.ListWorkflowTemplates(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.ID == id {
				if enabled {
					definition, err := decode[Definition](row.Definition)
					if err != nil {
						return err
					}
					report, err := checkConfiguration(ctx, q, TemplateInput{ApplicationScope: row.ApplicationScope, DepartmentID: row.DepartmentID, ProjectID: row.ProjectID, Environment: row.Environment, Definition: definition}, "")
					if err != nil {
						return err
					}
					if err := configurationError(report); err != nil {
						return err
					}
				}
				return q.SetWorkflowTemplateEnabled(ctx, dbgen.SetWorkflowTemplateEnabledParams{ID: id, Enabled: enabled})
			}
		}
		return apperror.ErrNotFound
	})
}
func requestFromRow(row dbgen.FindRequestRow) (Request, error) {
	form, err := decode[Form](row.Form)
	return Request{ID: row.ID, Code: row.Code, Draft: Draft{ApplicationScope: row.ApplicationScope, TargetEnvironment: row.Environment, Title: row.Title, Kind: row.Kind, ProjectID: row.ProjectID, Form: form, Version: row.Version}, DepartmentID: row.DepartmentID, ApplicantID: row.ApplicantID, Environment: row.Environment, Status: row.Status, Revision: row.Revision, InstanceID: row.ActiveInstanceID, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time}, err
}
func requestFor(ctx context.Context, q *dbgen.Queries, scope authorization.Scope, id string) (Request, error) {
	if !access.ID(id) {
		return Request{}, apperror.ErrInvalid
	}
	row, err := q.FindRequest(ctx, id)
	if err != nil {
		return Request{}, access.Classify(err)
	}
	if err := access.Require(scope, row.DepartmentID); err != nil {
		return Request{}, err
	}
	if err := access.Request(ctx, q, scope.ActorID, id); err != nil {
		return Request{}, err
	}
	return requestFromRow(row)
}
func validForm(form Form, production bool, kind string) bool {
	if strings.TrimSpace(form.Background) == "" || strings.TrimSpace(form.AcceptanceCriteria) == "" || form.Quantity < 1 || form.Quantity > 1000 {
		return false
	}
	for _, value := range []string{form.Background, form.AssetType, form.Specification, form.Network, form.CostCenter, form.ExpiresAt, form.AcceptanceCriteria, form.RollbackPlan} {
		if len(value) > 3000 {
			return false
		}
	}
	return !production || kind != "change" || strings.TrimSpace(form.RollbackPlan) != ""
}
func (s *Service) SaveDraft(ctx context.Context, actor, requestID, id string, input Draft) (string, error) {
	creating := id == ""
	action := "request.update"
	if creating {
		id = uuid.NewString()
		action = "request.create"
	}
	input.ApplicationScope = applicationScope(input.ApplicationScope)
	if !access.ID(id) || !slices.Contains([]string{"project", "personal"}, input.ApplicationScope) || (input.ApplicationScope == "project" && !access.ID(input.ProjectID)) || (input.ApplicationScope == "personal" && (input.ProjectID != "" || !cmdb.EnvironmentValid(input.TargetEnvironment))) || !validName(input.Title) || !validKind(input.Kind) {
		return "", apperror.ErrInvalid
	}
	err := access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, scope authorization.Scope) error {
		department, environment := "", input.TargetEnvironment
		if input.ApplicationScope == "project" {
			project, err := q.FindProject(ctx, input.ProjectID)
			if err != nil {
				return err
			}
			if project.Archived {
				return apperror.ErrProtected
			}
			projectScope, err := access.Scope(ctx, q, actor, "project.read")
			if err != nil {
				return err
			}
			if err := access.Require(projectScope, project.DepartmentID); err != nil {
				return err
			}
			if err := access.Project(ctx, q, actor, input.ProjectID); err != nil {
				return err
			}
			department, environment = project.DepartmentID, project.Environment
		} else {
			user, err := q.FindManagedUser(ctx, actor)
			if err != nil {
				return err
			}
			department = user.DepartmentID
		}
		if err := access.Require(scope, department); err != nil {
			return err
		}
		if !validForm(input.Form, environment == "production", input.Kind) {
			return apperror.ErrInvalid
		}
		form, err := json.Marshal(input.Form)
		if err != nil {
			return err
		}
		if creating {
			return q.InsertRequest(ctx, dbgen.InsertRequestParams{ID: id, Code: "REQ-" + uuid.NewString(), Title: input.Title, Kind: input.Kind, ProjectID: input.ProjectID, DepartmentID: department, ApplicantID: actor, Environment: environment, Form: form, ApplicationScope: input.ApplicationScope})
		}
		old, err := requestFor(ctx, q, scope, id)
		if err != nil {
			return err
		}
		if old.ApplicantID != actor {
			return apperror.ErrForbidden
		}
		if old.ProjectID != input.ProjectID || old.Kind != input.Kind || old.ApplicationScope != input.ApplicationScope || old.Environment != environment {
			return apperror.ErrInvalid
		}
		if old.Status != "DRAFT" && old.Status != "RETURNED" {
			return apperror.ErrConflict
		}
		if err := access.Version(old.Version, input.Version); err != nil {
			return err
		}
		return q.EditRequest(ctx, dbgen.EditRequestParams{ID: id, Title: input.Title, Form: form})
	})
	return id, err
}
func (s *Service) List(ctx context.Context, actor string, page, size int32, mine bool) (Page, error) {
	if page < 1 || page > 100000 || size < 1 || size > 100 {
		return Page{}, apperror.ErrInvalid
	}
	scope, err := access.Scope(ctx, s.q, actor, "request.read")
	if err != nil {
		return Page{}, err
	}
	rows, err := s.q.ListRequests(ctx, dbgen.ListRequestsParams{AllScope: scope.All, Departments: scope.DepartmentIDs, Mine: mine, Actor: actor, PageLimit: size, PageOffset: (page - 1) * size})
	if err != nil {
		return Page{}, err
	}
	total, err := s.q.CountRequests(ctx, dbgen.CountRequestsParams{AllScope: scope.All, Departments: scope.DepartmentIDs, Mine: mine, Actor: actor})
	if err != nil {
		return Page{}, err
	}
	items := []Request{}
	for _, row := range rows {
		item, err := requestFromRow(dbgen.FindRequestRow(row))
		if err != nil {
			return Page{}, err
		}
		items = append(items, item)
	}
	return Page{Items: items, Total: total, Page: page, PageSize: size}, nil
}
func (s *Service) Detail(ctx context.Context, actor, id string) (Detail, error) {
	scope, err := access.Scope(ctx, s.q, actor, "request.read")
	if err != nil {
		return Detail{}, err
	}
	r, err := requestFor(ctx, s.q, scope, id)
	if err != nil {
		return Detail{}, err
	}
	result := Detail{Events: []Event{}, Request: r, Tasks: []Task{}, Blocked: []BlockedNode{}, Deliveries: []Delivery{}}
	tasks, err := s.q.ListRequestTasks(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	for _, t := range tasks {
		result.Tasks = append(result.Tasks, Task{ID: t.ID, AssigneeID: t.AssigneeID, AssigneeName: t.AssigneeName, State: t.State, Decision: t.Decision, Comment: t.Comment, Version: t.Version, Reassigned: t.Reassigned, NodeID: t.NodeID, Name: t.Name, Kind: t.Kind, Mode: t.Mode, NodeState: t.NodeState, Activation: t.Activation, NodeIndex: t.NodeIndex, DueAt: t.DueAt.Time, InstanceID: t.InstanceID, Revision: t.Revision})
	}
	blocked, err := s.q.ListBlockedNodes(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	for _, n := range blocked {
		result.Blocked = append(result.Blocked, BlockedNode{ID: n.ID, Name: n.Name, Kind: n.Kind, InstanceID: n.InstanceID, Revision: n.Revision})
	}
	deliveries, err := s.q.ListDeliveries(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	for _, d := range deliveries {
		manifest, err := decode[Manifest](d.Manifest)
		if err != nil {
			return Detail{}, err
		}
		result.Deliveries = append(result.Deliveries, Delivery{ID: d.ID, ExecutorID: d.ExecutorID, Manifest: manifest, Version: d.Version, CreatedAt: d.CreatedAt.Time})
	}
	events, err := s.q.ListWorkflowEvents(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	for _, e := range events {
		result.Events = append(result.Events, Event{ID: e.ID, ActorID: e.ActorID, Operation: e.Operation, Comment: e.Comment, Decision: e.Decision, TaskID: e.TaskID, PreviousAssigneeID: e.PreviousAssigneeID, NewAssigneeID: e.NewAssigneeID, CreatedAt: e.CreatedAt.Time})
	}
	return result, nil
}
