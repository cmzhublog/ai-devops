package cmdb

import (
	"context"
	"net/netip"
	"slices"
	"strings"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
)

func (s *Service) Groups(ctx context.Context, actor string) ([]Group, error) {
	scope, err := access.Scope(ctx, s.q, actor, "cmdb.group.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListAssetGroups(ctx, dbgen.ListAssetGroupsParams{Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	items := []Group{}
	for _, r := range rows {
		items = append(items, Group{ID: r.ID, GroupInput: GroupInput{Code: r.Code, Name: r.Name, DepartmentID: r.DepartmentID, MemberIDs: r.MemberIds, Version: r.Version}})
	}
	return items, nil
}
func (s *Service) SaveGroup(ctx context.Context, actor, requestID, id string, input GroupInput) (string, error) {
	creating := id == ""
	if creating {
		id = uuid.NewString()
	}
	if !access.ID(id) || !codePattern.MatchString(input.Code) || !nameValid(input.Name) || !access.ID(input.DepartmentID) || len(input.MemberIDs) > 200 {
		return "", apperror.ErrInvalid
	}
	err := access.Write(ctx, s.pool, actor, requestID, "cmdb.group.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if err := access.Require(scope, input.DepartmentID); err != nil {
			return err
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		readScope, err := access.Scope(ctx, q, actor, "cmdb.asset.read")
		if err != nil {
			return err
		}
		if creating {
			if err := q.InsertAssetGroup(ctx, dbgen.InsertAssetGroupParams{ID: id, Code: input.Code, Name: input.Name, DepartmentID: input.DepartmentID}); err != nil {
				return err
			}
		} else {
			old, err := q.FindAssetGroup(ctx, id)
			if err != nil {
				return err
			}
			if err := access.Require(scope, old.DepartmentID); err != nil {
				return err
			}
			if old.DepartmentID != input.DepartmentID || old.Code != input.Code {
				return apperror.ErrInvalid
			}
			if err := access.Version(old.Version, input.Version); err != nil {
				return err
			}
			if _, err := q.UpdateAssetGroup(ctx, dbgen.UpdateAssetGroupParams{ID: id, Name: input.Name, Version: input.Version}); err != nil {
				return err
			}
			if err := q.ClearAssetGroupMembers(ctx, id); err != nil {
				return err
			}
		}
		slices.Sort(input.MemberIDs)
		for _, member := range slices.Compact(input.MemberIDs) {
			a, err := assetFor(ctx, q, readScope, member, false)
			if err != nil {
				return err
			}
			if a.DepartmentID != input.DepartmentID {
				return apperror.ErrInvalid
			}
			if err := q.AddAssetGroupMember(ctx, dbgen.AddAssetGroupMemberParams{GroupID: id, AssetID: member}); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}
func (s *Service) DeleteGroup(ctx context.Context, actor, requestID, id string, version int32) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "cmdb.group.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		old, err := q.FindAssetGroup(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, old.DepartmentID); err != nil {
			return err
		}
		if err := access.Version(old.Version, version); err != nil {
			return err
		}
		if err := q.ClearAssetGroupMembers(ctx, id); err != nil {
			return err
		}
		return q.DeleteAssetGroup(ctx, id)
	})
}
func (s *Service) RelationTypes(ctx context.Context, actor string) ([]RelationType, error) {
	if _, err := access.Scope(ctx, s.q, actor, "cmdb.relation.read"); err != nil {
		return nil, err
	}
	rows, err := s.q.ListRelationTypes(ctx)
	if err != nil {
		return nil, err
	}
	items := []RelationType{}
	for _, r := range rows {
		items = append(items, RelationType{ID: r.ID, Code: r.Code, Name: r.Name, SourceTypeID: r.SourceTypeID, TargetTypeID: r.TargetTypeID, Cardinality: r.Cardinality})
	}
	return items, nil
}
func (s *Service) CreateRelationType(ctx context.Context, actor, requestID string, input RelationType) (string, error) {
	if input.ID != "" || !codePattern.MatchString(input.Code) || !nameValid(input.Name) || !access.ID(input.SourceTypeID) || !access.ID(input.TargetTypeID) || !slices.Contains([]string{"one_to_one", "one_to_many", "many_to_many"}, input.Cardinality) {
		return "", apperror.ErrInvalid
	}
	id := uuid.NewString()
	err := access.Write(ctx, s.pool, actor, requestID, "cmdb.type.manage", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		return q.InsertRelationType(ctx, dbgen.InsertRelationTypeParams{ID: id, Code: input.Code, Name: input.Name, SourceTypeID: input.SourceTypeID, TargetTypeID: input.TargetTypeID, Cardinality: input.Cardinality})
	})
	return id, err
}
func (s *Service) Relations(ctx context.Context, actor, id string) ([]Relation, error) {
	if _, err := access.Scope(ctx, s.q, actor, "cmdb.relation.read"); err != nil {
		return nil, err
	}
	scope, err := access.Scope(ctx, s.q, actor, "cmdb.asset.read")
	if err != nil {
		return nil, err
	}
	if _, err := assetFor(ctx, s.q, scope, id, false); err != nil {
		return nil, err
	}
	rows, err := s.q.ListAssetRelations(ctx, dbgen.ListAssetRelationsParams{Actor: actor, ID: id, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	items := []Relation{}
	for _, r := range rows {
		items = append(items, Relation{ID: r.ID, RelationInput: RelationInput{TypeID: r.TypeID, SourceID: r.SourceID, TargetID: r.TargetID}, Name: r.Name, SourceName: r.SourceName, TargetName: r.TargetName})
	}
	return items, nil
}
func (s *Service) CreateRelation(ctx context.Context, actor, requestID string, input RelationInput) (string, error) {
	if !access.ID(input.TypeID) || !access.ID(input.SourceID) || !access.ID(input.TargetID) || input.SourceID == input.TargetID {
		return "", apperror.ErrInvalid
	}
	id := uuid.NewString()
	err := access.Write(ctx, s.pool, actor, requestID, "cmdb.relation.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		from, err := assetFor(ctx, q, scope, input.SourceID, false)
		if err != nil {
			return err
		}
		to, err := assetFor(ctx, q, scope, input.TargetID, false)
		if err != nil {
			return err
		}
		readScope, err := access.Scope(ctx, q, actor, "cmdb.asset.read")
		if err != nil {
			return err
		}
		if !readScope.Contains(from.DepartmentID) || !readScope.Contains(to.DepartmentID) {
			return apperror.ErrForbidden
		}
		kind, err := q.FindRelationType(ctx, input.TypeID)
		if err != nil {
			return err
		}
		source, err := q.FindAssetTypeVersion(ctx, from.TypeVersionID)
		if err != nil {
			return err
		}
		target, err := q.FindAssetTypeVersion(ctx, to.TypeVersionID)
		if err != nil {
			return err
		}
		if source.ID != kind.SourceTypeID || target.ID != kind.TargetTypeID {
			return apperror.ErrInvalid
		}
		conflicts, err := q.RelationCardinalityConflict(ctx, dbgen.RelationCardinalityConflictParams{TypeID: input.TypeID, Column2: kind.Cardinality, SourceID: input.SourceID, TargetID: input.TargetID})
		if err != nil {
			return err
		}
		if conflicts > 0 {
			return apperror.ErrConflict
		}
		return q.InsertAssetRelation(ctx, dbgen.InsertAssetRelationParams{ID: id, TypeID: input.TypeID, SourceID: input.SourceID, TargetID: input.TargetID})
	})
	return id, err
}
func (s *Service) DeleteRelation(ctx context.Context, actor, requestID, id string) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "cmdb.relation.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		r, err := q.FindAssetRelation(ctx, id)
		if err != nil {
			return err
		}
		if _, err := assetFor(ctx, q, scope, r.SourceID, false); err != nil {
			return err
		}
		if _, err := assetFor(ctx, q, scope, r.TargetID, false); err != nil {
			return err
		}
		return q.DeleteAssetRelation(ctx, id)
	})
}
func (s *Service) IPs(ctx context.Context, actor string) ([]IPAddress, error) {
	scope, err := access.Scope(ctx, s.q, actor, "cmdb.ip.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListIPAddresses(ctx, dbgen.ListIPAddressesParams{Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	items := []IPAddress{}
	for _, r := range rows {
		items = append(items, IPAddress{ID: r.ID, IPInput: IPInput{NetworkSpace: r.NetworkSpace, Address: r.Address, DepartmentID: r.DepartmentID, AssetID: r.AssetID, Purpose: r.Purpose, Version: r.Version}})
	}
	return items, nil
}
func (s *Service) SaveIP(ctx context.Context, actor, requestID, id string, input IPInput) (string, error) {
	creating := id == ""
	if creating {
		id = uuid.NewString()
	}
	address, err := netip.ParseAddr(input.Address)
	if err != nil || address.Zone() != "" || !access.ID(id) || !access.ID(input.DepartmentID) || strings.TrimSpace(input.NetworkSpace) == "" || len(input.NetworkSpace) > 100 || len(input.Purpose) > 500 {
		return "", apperror.ErrInvalid
	}
	input.Address = address.Unmap().String()
	err = access.Write(ctx, s.pool, actor, requestID, "cmdb.ip.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		if err := access.Require(scope, input.DepartmentID); err != nil {
			return err
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		if input.AssetID != "" {
			readScope, err := access.Scope(ctx, q, actor, "cmdb.asset.read")
			if err != nil {
				return err
			}
			a, err := assetFor(ctx, q, readScope, input.AssetID, false)
			if err != nil {
				return err
			}
			if a.DepartmentID != input.DepartmentID {
				return apperror.ErrInvalid
			}
		}
		if creating {
			return q.InsertIPAddress(ctx, dbgen.InsertIPAddressParams{ID: id, NetworkSpace: input.NetworkSpace, Address: input.Address, DepartmentID: input.DepartmentID, AssetID: input.AssetID, Purpose: input.Purpose})
		}
		old, err := q.FindIPAddress(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, old.DepartmentID); err != nil {
			return err
		}
		if old.AssetID != "" {
			if err := access.Asset(ctx, q, actor, old.AssetID); err != nil {
				return err
			}
		}
		if old.NetworkSpace != input.NetworkSpace || old.Address != input.Address || old.DepartmentID != input.DepartmentID {
			return apperror.ErrInvalid
		}
		if err := access.Version(old.Version, input.Version); err != nil {
			return err
		}
		_, err = q.UpdateIPAddress(ctx, dbgen.UpdateIPAddressParams{ID: id, AssetID: input.AssetID, Purpose: input.Purpose, Version: input.Version})
		return err
	})
	return id, err
}
func (s *Service) DeleteIP(ctx context.Context, actor, requestID, id string, version int32) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "cmdb.ip.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		old, err := q.FindIPAddress(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, old.DepartmentID); err != nil {
			return err
		}
		if old.AssetID != "" {
			if err := access.Asset(ctx, q, actor, old.AssetID); err != nil {
				return err
			}
		}
		if err := access.Version(old.Version, version); err != nil {
			return err
		}
		if old.AssetID != "" {
			return apperror.ErrProtected
		}
		return q.DeleteIPAddress(ctx, id)
	})
}
