package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, q: dbgen.New(pool)} }
func (s *Service) Types(ctx context.Context, actor string) ([]AssetType, error) {
	if _, err := access.Scope(ctx, s.q, actor, "cmdb.type.read"); err != nil {
		return nil, err
	}
	rows, err := s.q.ListAssetTypes(ctx)
	if err != nil {
		return nil, err
	}
	items := []AssetType{}
	for _, r := range rows {
		items = append(items, AssetType{ID: r.ID, Code: r.Code, Name: r.Name, Active: r.Active, VersionID: r.VersionID, Version: r.Version, Schema: r.Schema})
	}
	return items, nil
}
func (s *Service) PublishType(ctx context.Context, actor, requestID, id string, input TypeInput) (string, error) {
	creating := id == ""
	if creating {
		id = uuid.NewString()
	}
	if !access.ID(id) || !codePattern.MatchString(input.Code) || !nameValid(input.Name) {
		return "", apperror.ErrInvalid
	}
	if _, err := compileSchema(input.Schema); err != nil {
		return "", err
	}
	err := access.Write(ctx, s.pool, actor, requestID, "cmdb.type.manage", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		version := int32(1)
		if creating {
			if err := q.InsertAssetType(ctx, dbgen.InsertAssetTypeParams{ID: id, Code: input.Code, Name: input.Name}); err != nil {
				return err
			}
		} else {
			rows, err := q.ListAssetTypes(ctx)
			if err != nil {
				return err
			}
			found := false
			for _, r := range rows {
				if r.ID == id {
					if !reflect.DeepEqual(uniqueFields(r.Schema), uniqueFields(input.Schema)) {
						return access.Invalid("unique key definitions require an explicit data migration")
					}
					if !r.Active {
						return apperror.ErrProtected
					}
					if r.Code != input.Code || r.Name != input.Name {
						return apperror.ErrInvalid
					}
					if r.Version >= version {
						version = r.Version + 1
					}
					found = true
				}
			}
			if !found {
				return apperror.ErrNotFound
			}
			if err := access.Version(version-1, input.Version); err != nil {
				return err
			}
		}
		return q.InsertAssetTypeVersion(ctx, dbgen.InsertAssetTypeVersionParams{ID: uuid.NewString(), TypeID: id, Version: version, Schema: input.Schema})
	})
	return id, err
}
func (s *Service) RetireType(ctx context.Context, actor, requestID, id string) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "cmdb.type.manage", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		rows, err := q.ListAssetTypes(ctx)
		if err != nil {
			return err
		}
		found := false
		for _, r := range rows {
			if r.ID == id {
				found = true
			}
		}
		if !found {
			return apperror.ErrNotFound
		}
		count, err := q.AssetTypeUseCount(ctx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return apperror.ErrProtected
		}
		return q.RetireAssetType(ctx, id)
	})
}
func assetFromRow(r dbgen.FindAssetRow) Asset {
	a := Asset{OwnerID: r.OwnerID, CloudAccountName: r.CloudAccountName, CloudAccountCode: r.CloudAccountCode, ID: r.ID, AssetInput: AssetInput{Code: r.Code, Name: r.Name, TypeVersionID: r.TypeVersionID, DepartmentID: r.DepartmentID, ProjectID: r.ProjectID, Environment: r.Environment, Status: r.Status, Description: r.Description, Version: r.Version}, TypeCode: r.TypeCode, TypeName: r.TypeName, Source: r.Source, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, UpdatedBy: r.UpdatedBy}
	// JSONB is written only from validated object values.
	_ = json.Unmarshal(r.Metadata, &a.Metadata)
	_ = json.Unmarshal(r.Attributes, &a.Attributes)
	if r.DeletedAt.Valid {
		t := r.DeletedAt.Time
		a.DeletedAt = &t
	}
	return a
}
func assetFor(ctx context.Context, q *dbgen.Queries, scope authorization.Scope, id string, deleted bool) (Asset, error) {
	if !access.ID(id) {
		return Asset{}, apperror.ErrInvalid
	}
	r, err := q.FindAsset(ctx, id)
	if err != nil {
		return Asset{}, access.Classify(err)
	}
	if err := access.Require(scope, r.DepartmentID); err != nil {
		return Asset{}, err
	}
	if err := access.Asset(ctx, q, scope.ActorID, id); err != nil {
		return Asset{}, err
	}
	a := assetFromRow(r)
	if !deleted && a.DeletedAt != nil {
		return Asset{}, apperror.ErrNotFound
	}
	return a, nil
}
func (s *Service) Asset(ctx context.Context, actor, id string) (Asset, error) {
	scope, err := access.Scope(ctx, s.q, actor, "cmdb.asset.read")
	if err != nil {
		return Asset{}, err
	}
	return assetFor(ctx, s.q, scope, id, true)
}
func (s *Service) Assets(ctx context.Context, actor string, filter Filter, export bool) (AssetPage, error) {
	action := "cmdb.asset.read"
	if export {
		action = "cmdb.asset.export"
	}
	scope, err := access.Scope(ctx, s.q, actor, action)
	if err != nil {
		return AssetPage{}, err
	}
	if (filter.ProjectID != "" && !access.ID(filter.ProjectID)) || (filter.DepartmentID != "" && !access.ID(filter.DepartmentID)) || (filter.Environment != "" && !EnvironmentValid(filter.Environment)) || filter.Page < 1 || filter.Page > 100000 || filter.PageSize < 1 || filter.PageSize > 100 || len(filter.Search) > 100 || (filter.TypeID != "" && !access.ID(filter.TypeID)) {
		return AssetPage{}, apperror.ErrInvalid
	}
	params := dbgen.ListAssetsParams{FilterDepartment: filter.DepartmentID, ProjectID: filter.ProjectID, Environment: filter.Environment, Delivery: filter.Delivery, Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs, Deleted: filter.Deleted, Search: filter.Search, TypeID: filter.TypeID, PageLimit: filter.PageSize, PageOffset: (filter.Page - 1) * filter.PageSize}
	rows, err := s.q.ListAssets(ctx, params)
	if err != nil {
		return AssetPage{}, err
	}
	count, err := s.q.CountAssets(ctx, dbgen.CountAssetsParams{FilterDepartment: filter.DepartmentID, ProjectID: filter.ProjectID, Environment: filter.Environment, Delivery: filter.Delivery, Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs, Deleted: filter.Deleted, Search: filter.Search, TypeID: filter.TypeID})
	if err != nil {
		return AssetPage{}, err
	}
	items := []Asset{}
	for _, r := range rows {
		items = append(items, assetFromRow(dbgen.FindAssetRow(r)))
	}
	return AssetPage{Items: items, Total: count, Page: filter.Page, PageSize: filter.PageSize}, nil
}
func validateAsset(ctx context.Context, q *dbgen.Queries, scope authorization.Scope, input AssetInput) (dbgen.FindAssetTypeVersionRow, error) {
	if !codePattern.MatchString(input.Code) || !nameValid(input.Name) || !access.ID(input.TypeVersionID) || !access.ID(input.DepartmentID) || !EnvironmentValid(input.Environment) || !slices.Contains([]string{"planned", "registered", "in_use", "maintenance", "pending_retirement", "retired"}, input.Status) || len(input.Description) > 4000 || strings.TrimSpace(input.Reason) == "" || len(input.Reason) > 500 {
		return dbgen.FindAssetTypeVersionRow{}, apperror.ErrInvalid
	}
	if err := access.Require(scope, input.DepartmentID); err != nil {
		return dbgen.FindAssetTypeVersionRow{}, err
	}
	if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
		return dbgen.FindAssetTypeVersionRow{}, err
	}
	if input.ProjectID != "" {
		if !access.ID(input.ProjectID) {
			return dbgen.FindAssetTypeVersionRow{}, apperror.ErrInvalid
		}
		project, err := q.FindProject(ctx, input.ProjectID)
		if err != nil {
			return dbgen.FindAssetTypeVersionRow{}, err
		}
		if err := access.Project(ctx, q, scope.ActorID, input.ProjectID); err != nil {
			return dbgen.FindAssetTypeVersionRow{}, err
		}
		if project.Archived || project.DepartmentID != input.DepartmentID || project.Environment != input.Environment {
			return dbgen.FindAssetTypeVersionRow{}, apperror.ErrInvalid
		}
	}
	model, err := q.FindAssetTypeVersion(ctx, input.TypeVersionID)
	if err != nil {
		return model, err
	}
	if !model.Active {
		return model, apperror.ErrProtected
	}
	if err := validateAttributes(model.Schema, input.Attributes); err != nil {
		return model, err
	}
	return model, validateMetadata(input.Metadata)
}
func writeUnique(ctx context.Context, q *dbgen.Queries, id, typeID string, schema []byte, attributes map[string]any) error {
	if err := q.ClearAssetUniqueValues(ctx, id); err != nil {
		return err
	}
	var doc struct {
		Properties map[string]struct {
			Unique bool `json:"x-unique"`
		}
	}
	if err := json.Unmarshal(schema, &doc); err != nil {
		return err
	}
	for name, field := range doc.Properties {
		if value, ok := attributes[name]; ok && field.Unique {
			encoded, err := json.Marshal(value)
			if err != nil {
				return err
			}
			if len(encoded) > 1024 {
				return access.Invalid("unique value exceeds index limit")
			}
			if err := q.InsertAssetUniqueValue(ctx, dbgen.InsertAssetUniqueValueParams{TypeID: typeID, Field: name, Value: encoded, AssetID: id}); err != nil {
				return err
			}
		}
	}
	return nil
}
func saveAsset(ctx context.Context, q *dbgen.Queries, scope authorization.Scope, actor, id string, input AssetInput, creating bool, source string) error {
	model, err := validateAsset(ctx, q, scope, input)
	if err != nil {
		return err
	}
	if input.Metadata == nil {
		input.Metadata = map[string]any{}
	}
	metadata, err := json.Marshal(input.Metadata)
	if err != nil {
		return err
	}
	attributes, err := json.Marshal(input.Attributes)
	if err != nil {
		return err
	}
	if creating {
		err = q.InsertAsset(ctx, dbgen.InsertAssetParams{ID: id, Code: input.Code, Name: input.Name, TypeVersionID: input.TypeVersionID, DepartmentID: input.DepartmentID, ProjectID: input.ProjectID, Environment: input.Environment, Status: input.Status, Description: input.Description, Metadata: metadata, Attributes: attributes, Source: source, Actor: actor})
	} else {
		old, err := assetFor(ctx, q, scope, id, false)
		if err != nil {
			return err
		}
		if err := access.Version(old.Version, input.Version); err != nil {
			return err
		}
		if old.ProjectID != input.ProjectID {
			manager, err := access.Scope(ctx, q, actor, "resource.access.manage")
			if err != nil {
				return err
			}
			if err := access.Require(manager, old.DepartmentID); err != nil {
				return err
			}
			count, err := q.AssetDependencyCount(ctx, id)
			if err != nil {
				return err
			}
			if count > 0 {
				return apperror.ErrProtected
			}
		}
		if old.Code != input.Code {
			return apperror.ErrInvalid
		}
		oldModel, err := q.FindAssetTypeVersion(ctx, old.TypeVersionID)
		if err != nil {
			return err
		}
		if oldModel.ID != model.ID {
			return apperror.ErrInvalid
		}
		// Department changes could leave hidden IP assignments, relations or group members.
		if old.DepartmentID != input.DepartmentID {
			return apperror.ErrProtected
		}
		_, err = q.UpdateAsset(ctx, dbgen.UpdateAssetParams{ID: id, Name: input.Name, TypeVersionID: input.TypeVersionID, DepartmentID: input.DepartmentID, ProjectID: input.ProjectID, Environment: input.Environment, Status: input.Status, Description: input.Description, Metadata: metadata, Attributes: attributes, Actor: actor, Version: input.Version})
		if err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	if err := writeUnique(ctx, q, id, model.ID, model.Schema, input.Attributes); err != nil {
		return err
	}
	return q.RecordAssetRevision(ctx, dbgen.RecordAssetRevisionParams{ID: id, Reason: input.Reason, Actor: actor})
}
func (s *Service) SaveAsset(ctx context.Context, actor, requestID, id string, input AssetInput) (string, error) {
	creating := id == ""
	action := "cmdb.asset.update"
	if creating {
		id = uuid.NewString()
		action = "cmdb.asset.create"
	}
	if !access.ID(id) {
		return "", apperror.ErrInvalid
	}
	err := access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, scope authorization.Scope) error {
		return saveAsset(ctx, q, scope, actor, id, input, creating, "manual")
	})
	return id, err
}
func (s *Service) SetDeleted(ctx context.Context, actor, requestID, id, reason string, version int32, deleted bool) error {
	if !access.ID(id) || strings.TrimSpace(reason) == "" || len(reason) > 500 {
		return apperror.ErrInvalid
	}
	action := "cmdb.asset.delete"
	if !deleted {
		action = "cmdb.asset.restore"
	}
	return access.Write(ctx, s.pool, actor, requestID, action, id, func(q *dbgen.Queries, scope authorization.Scope) error {
		a, err := assetFor(ctx, q, scope, id, true)
		if err != nil {
			return err
		}
		if err := access.Version(a.Version, version); err != nil {
			return err
		}
		if (a.DeletedAt != nil) == deleted {
			return apperror.ErrConflict
		}
		if deleted {
			bound, err := q.FindAssetAgent(ctx, id)
			if err == nil && bound.Status != "REVOKED" {
				return apperror.ProtectedFields(map[string]string{"agent": "请先在 Agent 面板吊销机器身份，再删除资产"})
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			count, err := q.AssetDependencyCount(ctx, id)
			if err != nil {
				return err
			}
			if count > 0 {
				return apperror.ErrProtected
			}
		} else {
			a.Reason = reason
			model, err := validateAsset(ctx, q, scope, a.AssetInput)
			if err != nil {
				return err
			}
			if err := writeUnique(ctx, q, id, model.ID, model.Schema, a.Attributes); err != nil {
				return err
			}
		}
		if _, err := q.SetAssetDeleted(ctx, dbgen.SetAssetDeletedParams{ID: id, Actor: actor, Version: version, Deleted: deleted}); err != nil {
			return err
		}
		if deleted {
			if err := q.ClearAssetUniqueValues(ctx, id); err != nil {
				return err
			}
		}
		return q.RecordAssetRevision(ctx, dbgen.RecordAssetRevisionParams{ID: id, Actor: actor, Reason: reason})
	})
}
func (s *Service) History(ctx context.Context, actor, id string) ([]Revision, error) {
	if _, err := s.Asset(ctx, actor, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListAssetRevisions(ctx, id)
	if err != nil {
		return nil, err
	}
	items := []Revision{}
	for _, r := range rows {
		items = append(items, Revision{Version: r.Version, Snapshot: r.Snapshot, Reason: r.Reason, ActorID: r.ActorID, CreatedAt: r.CreatedAt.Time})
	}
	return items, nil
}
func (s *Service) Import(ctx context.Context, actor, requestID string, inputs []AssetInput) ([]string, error) {
	if len(inputs) < 1 || len(inputs) > 20 {
		return nil, apperror.ErrInvalid
	}
	ids := []string{}
	err := access.Write(ctx, s.pool, actor, requestID, "cmdb.asset.import", uuid.NewString(), func(q *dbgen.Queries, scope authorization.Scope) error {
		createScope, err := access.Scope(ctx, q, actor, "cmdb.asset.create")
		if err != nil {
			return err
		}
		for _, input := range inputs {
			if !createScope.Contains(input.DepartmentID) {
				return apperror.ErrForbidden
			}
			id := uuid.NewString()
			if err := saveAsset(ctx, q, scope, actor, id, input, true, "import"); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

// ApplyCloud merges only the connector's normalized technical attributes. It
// participates in the caller's transaction and preserves all business metadata.
func (s *Service) ApplyCloud(ctx context.Context, tx pgx.Tx, actor, id, name, typeCode, department, project, environment string, attributes map[string]any, expected int32) (string, error) {
	q := dbgen.New(tx)
	creating := id == ""
	action := "cmdb.asset.update"
	if creating {
		action = "cmdb.asset.create"
	}
	scope, err := access.Scope(ctx, q, actor, action)
	if err != nil {
		return "", err
	}
	input := AssetInput{Code: "cloud-" + uuid.NewString(), Name: name, DepartmentID: department, ProjectID: project, Environment: environment, Status: "registered", Metadata: map[string]any{}, Attributes: attributes, Reason: "Confirmed read-only cloud discovery"}
	if creating {
		types, err := q.ListAssetTypes(ctx)
		if err != nil {
			return "", err
		}
		for _, kind := range types {
			if kind.Active && kind.Code == typeCode {
				input.TypeVersionID = kind.VersionID
				break
			}
		}
		if input.TypeVersionID == "" {
			return "", apperror.ErrProtected
		}
		id = uuid.NewString()
	} else {
		readScope, err := access.Scope(ctx, q, actor, "cmdb.asset.read")
		if err != nil {
			return "", err
		}
		old, err := assetFor(ctx, q, readScope, id, false)
		if err != nil {
			return "", err
		}
		stored, err := q.FindAsset(ctx, id)
		if err != nil {
			return "", err
		}
		if old.Source != "cloud" || old.TypeCode != typeCode || old.DepartmentID != department || (stored.SourceProjectID != project && old.ProjectID != project) || old.Environment != environment {
			return "", apperror.ErrProtected
		}
		if err := access.Version(old.Version, expected); err != nil {
			return "", err
		}
		input = old.AssetInput
		input.Reason = "Confirmed read-only cloud discovery"
		for key, value := range attributes {
			input.Attributes[key] = value
		}

		// Upgrade only when the old schema cannot hold newly collected ECS network fields.
		// Validation of the complete merged record prevents loss of custom business attributes.
		if typeCode == "ecs" {
			model, err := q.FindAssetTypeVersion(ctx, input.TypeVersionID)
			if err != nil {
				return "", err
			}
			if err := validateAttributes(model.Schema, input.Attributes); err != nil {
				networkModel, err := q.FindAssetTypeVersion(ctx, "00000000-0000-4002-8000-000000000001")
				if err != nil {
					return "", err
				}
				if err := validateAttributes(networkModel.Schema, input.Attributes); err != nil {
					return "", err
				}
				input.TypeVersionID = networkModel.VersionID
			}
		}
	}
	if err := saveAsset(ctx, q, scope, actor, id, input, creating, "cloud"); err != nil {
		return "", err
	}
	if creating {
		if err := q.SetCloudSourceProject(ctx, dbgen.SetCloudSourceProjectParams{ID: id, Project: project}); err != nil {
			return "", err
		}
	}
	return id, nil
}
