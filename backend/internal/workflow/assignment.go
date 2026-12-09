package workflow

import (
	"context"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
)

// Assignment and acceptance commit together; failed acceptance never grants access.
func assignDelivery(ctx context.Context, q *dbgen.Queries, actor string, r Request) error {
	deliveries, err := q.ListDeliveries(ctx, r.ID)
	if err != nil {
		return err
	}
	if len(deliveries) == 0 {
		return apperror.ErrConflict
	}
	manifest, err := decode[Manifest](deliveries[0].Manifest)
	if err != nil {
		return err
	}
	for _, id := range manifest.AssetIDs {
		owner := ""
		if r.ApplicationScope == "personal" {
			owner = r.ApplicantID
		}
		count, err := q.AssignDeliveredAsset(ctx, dbgen.AssignDeliveredAssetParams{ID: id, ProjectID: r.ProjectID, OwnerID: owner, Actor: actor, DepartmentID: r.DepartmentID, Environment: r.Environment})
		if err != nil {
			return err
		}
		if count != 1 {
			return apperror.ConflictFields(map[string]string{"manifest.asset_ids": "资产归属或状态已变化，请由运维重新交付"})
		}
		if err := q.ClearAssetGrants(ctx, id); err != nil {
			return err
		}
		if err := q.RecordAssetRevision(ctx, dbgen.RecordAssetRevisionParams{ID: id, Actor: actor, Reason: "申请验收完成，设置资源归属"}); err != nil {
			return err
		}
	}
	return nil
}
