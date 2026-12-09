package access

import (
	"context"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
)

func Project(ctx context.Context, q *dbgen.Queries, actor, id string) error {
	allowed, err := q.CanAccessProject(ctx, dbgen.CanAccessProjectParams{Actor: actor, ID: id})
	if err != nil {
		return err
	}
	if !allowed {
		return apperror.ErrForbidden
	}
	return nil
}
func Asset(ctx context.Context, q *dbgen.Queries, actor, id string) error {
	allowed, err := q.CanAccessAsset(ctx, dbgen.CanAccessAssetParams{Actor: actor, ID: id})
	if err != nil {
		return err
	}
	if !allowed {
		return apperror.ErrForbidden
	}
	return nil
}
func Request(ctx context.Context, q *dbgen.Queries, actor, id string) error {
	allowed, err := q.CanAccessRequest(ctx, dbgen.CanAccessRequestParams{Actor: actor, ID: id})
	if err != nil {
		return err
	}
	if !allowed {
		return apperror.ErrForbidden
	}
	return nil
}
