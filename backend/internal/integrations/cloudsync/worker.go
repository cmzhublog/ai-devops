package cloudsync

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/cmzhublog/ai-devops/backend/internal/extension"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProcessOne performs one bounded page outside the transaction, then commits
// results only while its fencing token and lease are still current.
func ProcessOne(ctx context.Context, pool *pgxpool.Pool, registry extension.CloudRegistry) error {
	q := dbgen.New(pool)
	if err := q.ExpireCloudJobs(ctx); err != nil {
		return err
	}
	job, err := q.ClaimCloudJob(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var account Account
	if err := json.Unmarshal(job.AccountSnapshot, &account); err != nil {
		return err
	}
	result := extension.DiscoveryPage{}
	failure := ""
	permanent := false
	current, err := q.FindCloudAccount(ctx, account.ID)
	if err != nil {
		return err
	}
	projectErr := access.Project(ctx, q, job.ActorID, account.ProjectID)
	if projectErr != nil && !errors.Is(projectErr, apperror.ErrForbidden) {
		return projectErr
	}
	scope, scopeErr := access.Scope(ctx, q, job.ActorID, "cloud.sync.run")
	connector, ok := registry[job.TypeCode]
	if !current.Enabled || scopeErr != nil || projectErr != nil || !scope.Contains(account.DepartmentID) {
		failure = "scope_revoked"
		permanent = true
	} else if !ok {
		failure = "connector_unavailable"
		permanent = true
	} else {
		result, err = connector.Discover(ctx, extension.DiscoveryScope{AccountID: account.ID, AccountCode: account.Code, CredentialReference: current.CredentialReference, Region: account.Region, TypeCode: job.TypeCode}, job.Page)
		if err != nil {
			failure = "provider_request_failed"
			if errors.Is(err, extension.ErrCredentialsUnavailable) {
				failure = "credentials_unavailable"
				permanent = true
			}
		}
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		if _, err := q.CheckCloudLease(ctx, dbgen.CheckCloudLeaseParams{ID: job.ID, Token: job.FencingToken}); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if failure != "" {
			return q.FailCloudJob(ctx, dbgen.FailCloudJobParams{ID: job.ID, ErrorCode: failure, Permanent: permanent})
		}
		// Recheck scopes after the network call; permission revocation cannot publish a preview.
		scope, err := access.Scope(ctx, q, job.ActorID, "cloud.sync.run")
		if err != nil || !scope.Contains(account.DepartmentID) {
			return q.FailCloudJob(ctx, dbgen.FailCloudJobParams{ID: job.ID, ErrorCode: "scope_revoked", Permanent: true})
		}
		if err := access.Project(ctx, q, job.ActorID, account.ProjectID); err != nil {
			if errors.Is(err, apperror.ErrForbidden) {
				return q.FailCloudJob(ctx, dbgen.FailCloudJobParams{ID: job.ID, ErrorCode: "scope_revoked", Permanent: true})
			}
			return err
		}
		if len(result.Resources) > 100 || job.Page > 50 {
			return q.FailCloudJob(ctx, dbgen.FailCloudJobParams{ID: job.ID, ErrorCode: "discovery_limit", Permanent: true})
		}
		for _, resource := range result.Resources {
			if resource.ExternalID == "" || len(resource.ExternalID) > 200 || resource.Attributes == nil {
				return apperror.ErrInvalid
			}
			resource.Attributes["cloud_account"] = account.Code
			raw, err := json.Marshal(resource.Attributes)
			if err != nil {
				return err
			}
			if len(raw) > 12000 {
				return apperror.ErrTooLarge
			}
			if err := q.InsertCloudObservation(ctx, dbgen.InsertCloudObservationParams{JobID: job.ID, ExternalID: resource.ExternalID, Name: resource.Name, Attributes: raw}); err != nil {
				return err
			}
		}
		if result.More {
			if job.Page >= 50 {
				return q.FailCloudJob(ctx, dbgen.FailCloudJobParams{ID: job.ID, ErrorCode: "discovery_limit", Permanent: true})
			}
			return q.AdvanceCloudJob(ctx, job.ID)
		}
		if err := preview(ctx, q, job.ID, account.ID, job.TypeCode); err != nil {
			return err
		}
		// Only a successful final page can update absence quality. Never delete assets.
		if err := q.UpdateCloudMissingRounds(ctx, dbgen.UpdateCloudMissingRoundsParams{JobID: job.ID, AccountID: account.ID, TypeCode: job.TypeCode}); err != nil {
			return err
		}
		if err := q.PreviewCloudJob(ctx, job.ID); err != nil {
			return err
		}
		pending, err := q.CountPendingCloudDiffs(ctx, job.ID)
		if err != nil {
			return err
		}
		if pending == 0 {
			return q.SetCloudJobState(ctx, dbgen.SetCloudJobStateParams{ID: job.ID, Status: "APPLIED"})
		}
		return nil
	})
}
func preview(ctx context.Context, q *dbgen.Queries, job, account, typeCode string) error {
	observations, err := q.ListCloudObservations(ctx, job)
	if err != nil {
		return err
	}
	for _, observation := range observations {
		identity, err := q.FindExternalResource(ctx, dbgen.FindExternalResourceParams{AccountID: account, TypeCode: typeCode, ExternalID: observation.ExternalID})
		creating := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !creating {
			return err
		}
		assetID := ""
		expected := int32(0)
		action := "CREATE"
		if !creating {
			assetID = identity.AssetID
			asset, err := q.FindAsset(ctx, assetID)
			if err != nil {
				return err
			}
			expected = asset.Version
			action = "UPDATE"
			var current, proposed map[string]any
			if err := json.Unmarshal(asset.Attributes, &current); err != nil {
				return err
			}
			if err := json.Unmarshal(observation.Attributes, &proposed); err != nil {
				return err
			}
			changed := false
			for key, value := range proposed {
				if !reflect.DeepEqual(value, current[key]) {
					changed = true
					break
				}
			}
			if !changed && !asset.DeletedAt.Valid {
				continue
			}
		}
		if err := q.InsertCloudDiff(ctx, dbgen.InsertCloudDiffParams{ID: uuid.NewString(), JobID: job, ExternalID: observation.ExternalID, AssetID: assetID, ExpectedVersion: expected, Name: observation.Name, Attributes: observation.Attributes, Action: action}); err != nil {
			return err
		}
	}
	return nil
}
