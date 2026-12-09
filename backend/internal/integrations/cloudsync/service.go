package cloudsync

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
	"github.com/cmzhublog/ai-devops/backend/internal/platform/secretbox"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool   *pgxpool.Pool
	q      *dbgen.Queries
	assets *cmdb.Service
	vault  *secretbox.Keyring
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: dbgen.New(pool), assets: cmdb.NewService(pool)}
}

// NewServiceWithCredentials enables encrypted AK/SK storage using an external keyring.
func NewServiceWithCredentials(pool *pgxpool.Pool, vault *secretbox.Keyring) *Service {
	s := NewService(pool)
	s.vault = vault
	return s
}
func accountFromRow(r dbgen.FindCloudAccountRow) Account {
	return Account{
		ID: r.ID, HasAccessKey: r.HasAccessKey, Code: r.Code, Name: r.Name, AccessKeyID: r.AccessKeyID,
		CredentialReference: r.CredentialReference, DepartmentID: r.DepartmentID, ProjectID: r.ProjectID,
		Region: r.Region, Environment: r.Environment, Enabled: r.Enabled, Version: r.Version,
	}
}
func (s *Service) Accounts(ctx context.Context, actor string) ([]Account, error) {
	scope, err := access.Scope(ctx, s.q, actor, "cloud.account.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListCloudAccounts(ctx, dbgen.ListCloudAccountsParams{Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	items := []Account{}
	for _, r := range rows {
		items = append(items, accountFromRow(dbgen.FindCloudAccountRow(r)))
	}
	return items, nil
}
func (s *Service) SaveAccount(ctx context.Context, actor, requestID, id string, input AccountInput) (string, error) {
	creating := id == ""
	if creating {
		id = uuid.NewString()
	}
	code := regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`)
	if !access.ID(id) || !code.MatchString(input.Code) || !regexp.MustCompile(`^[a-z][a-z0-9-]{2,40}$`).MatchString(input.Region) || strings.TrimSpace(input.Name) == "" || utf8.RuneCountInString(input.Name) > 80 || !access.ID(input.DepartmentID) || !access.ID(input.ProjectID) || !cmdb.EnvironmentValid(input.Environment) {
		return "", apperror.ErrInvalid
	}
	err := access.Write(ctx, s.pool, actor, requestID, "cloud.account.manage", id, func(q *dbgen.Queries, _ authorization.Scope) error {
		project, err := q.FindProject(ctx, input.ProjectID)
		if err != nil {
			return err
		}
		if project.Archived || project.DepartmentID != input.DepartmentID || project.Environment != input.Environment {
			return apperror.ErrInvalid
		}

		var old dbgen.FindCloudAccountRow
		if !creating {
			old, err = q.FindCloudAccount(ctx, id)
			if err != nil {
				return err
			}
			unchangedScope := old.Code == input.Code && old.Region == input.Region && old.DepartmentID == input.DepartmentID && old.ProjectID == input.ProjectID && old.Environment == input.Environment
			if !unchangedScope {
				return apperror.ErrInvalid
			}
			if err := access.Version(old.Version, input.Version); err != nil {
				return err
			}
		}
		reference, ciphertext, err := s.prepareCredentials(id, input, old)
		if err != nil {
			return err
		}
		if creating {
			err = q.InsertCloudAccount(ctx, dbgen.InsertCloudAccountParams{
				ID: id, Code: input.Code, Name: input.Name, CredentialReference: reference,
				DepartmentID: input.DepartmentID, ProjectID: input.ProjectID, Region: input.Region,
				Environment: input.Environment, Enabled: input.Enabled,
			})
		} else {
			err = q.UpdateCloudAccount(ctx, dbgen.UpdateCloudAccountParams{
				ID: id, Name: input.Name, CredentialReference: reference, Enabled: input.Enabled,
			})
		}
		if err != nil {
			return err
		}
		if ciphertext == "" {
			return nil
		}
		return q.SaveCloudCredentials(ctx, dbgen.SaveCloudCredentialsParams{
			AccountID: id, AccessKeyID: input.AccessKeyID, SecretCiphertext: ciphertext,
		})
	})
	return id, err
}
func (s *Service) Enqueue(ctx context.Context, actor, requestID, accountID, typeCode string) (string, error) {
	if !access.ID(accountID) || !slices.Contains([]string{"ecs", "rds"}, typeCode) {
		return "", apperror.ErrInvalid
	}
	id := uuid.NewString()
	err := access.Write(ctx, s.pool, actor, requestID, "cloud.sync.run", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		account, err := q.FindCloudAccount(ctx, accountID)
		if err != nil {
			return err
		}
		if err := access.Require(scope, account.DepartmentID); err != nil {
			return err
		}
		if err := access.Project(ctx, q, actor, account.ProjectID); err != nil {
			return err
		}
		if !account.Enabled {
			return apperror.ErrProtected
		}
		snapshot, err := json.Marshal(accountFromRow(account))
		if err != nil {
			return err
		}
		return q.InsertCloudJob(ctx, dbgen.InsertCloudJobParams{ID: id, AccountID: accountID, TypeCode: typeCode, ActorID: actor, AccountSnapshot: snapshot})
	})
	return id, err
}
func (s *Service) Jobs(ctx context.Context, actor string) ([]Job, error) {
	scope, err := access.Scope(ctx, s.q, actor, "cloud.sync.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListCloudJobs(ctx, dbgen.ListCloudJobsParams{Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	items := []Job{}
	for _, r := range rows {
		j := Job{ScheduleName: r.ScheduleName, ID: r.ID, AccountID: r.AccountID, Name: r.Name, TypeCode: r.TypeCode, Status: r.Status, Page: r.Page, Attempts: r.Attempts, ErrorCode: r.ErrorCode, Version: r.Version, CreatedAt: r.CreatedAt.Time}
		if r.FinishedAt.Valid {
			t := r.FinishedAt.Time
			j.FinishedAt = &t
		}
		items = append(items, j)
	}
	return items, nil
}
func jobFor(ctx context.Context, q *dbgen.Queries, scope authorization.Scope, id string) (dbgen.FindCloudJobRow, Account, error) {
	if !access.ID(id) {
		return dbgen.FindCloudJobRow{}, Account{}, apperror.ErrInvalid
	}
	job, err := q.FindCloudJob(ctx, id)
	if err != nil {
		return job, Account{}, err
	}
	var snapshot Account
	if err := json.Unmarshal(job.AccountSnapshot, &snapshot); err != nil {
		return job, Account{}, err
	}
	if err := access.Require(scope, snapshot.DepartmentID); err != nil {
		return job, snapshot, err
	}
	if err := access.Project(ctx, q, scope.ActorID, snapshot.ProjectID); err != nil {
		return job, snapshot, err
	}
	return job, snapshot, nil
}
func (s *Service) Preview(ctx context.Context, actor, id string, page int32) (Preview, error) {
	if page < 1 || page > 50 {
		return Preview{}, apperror.ErrInvalid
	}
	scope, err := access.Scope(ctx, s.q, actor, "cloud.sync.read")
	if err != nil {
		return Preview{}, err
	}
	job, account, err := jobFor(ctx, s.q, scope, id)
	if err != nil {
		return Preview{}, access.Classify(err)
	}
	if job.Status != "PREVIEW" && job.Status != "APPLIED" {
		return Preview{}, apperror.ErrConflict
	}
	rows, err := s.q.ListCloudDiffs(ctx, dbgen.ListCloudDiffsParams{JobID: id, PageOffset: (page - 1) * 100})
	if err != nil {
		return Preview{}, err
	}
	pending, err := s.q.CountPendingCloudDiffs(ctx, id)
	if err != nil {
		return Preview{}, err
	}
	result := Preview{Items: []Diff{}, Pending: pending, Missing: []Missing{}}
	for _, r := range rows {
		attributes := map[string]any{}
		if err := json.Unmarshal(r.Attributes, &attributes); err != nil {
			return Preview{}, err
		}
		result.Items = append(result.Items, Diff{ID: r.ID, ExternalID: r.ExternalID, AssetID: r.AssetID, ExpectedVersion: r.ExpectedVersion, Name: r.Name, Attributes: attributes, Action: r.Action, State: r.State})
	}
	missing, err := s.q.ListMissingCloudResources(ctx, account.ID)
	if err != nil {
		return Preview{}, err
	}
	for _, r := range missing {
		result.Missing = append(result.Missing, Missing{AssetID: r.AssetID, Name: r.Name, ExternalID: r.ExternalID, TypeCode: r.TypeCode, MissingRounds: r.MissingRounds, LastSeenAt: r.LastSeenAt.Time})
	}
	return result, nil
}
func (s *Service) Cancel(ctx context.Context, actor, requestID, id string, version int32) error {
	return access.Write(ctx, s.pool, actor, requestID, "cloud.sync.run", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		job, _, err := jobFor(ctx, q, scope, id)
		if err != nil {
			return err
		}
		if err := access.Version(job.Version, version); err != nil {
			return err
		}
		if slices.Contains([]string{"APPLIED", "CANCELLED"}, job.Status) {
			return apperror.ErrConflict
		}
		return q.SetCloudJobState(ctx, dbgen.SetCloudJobStateParams{ID: id, Status: "CANCELLED"})
	})
}
func (s *Service) Apply(ctx context.Context, actor, requestID, id string, version int32, ids []string) error {
	if len(ids) < 1 || len(ids) > 20 || !access.ID(id) {
		return apperror.ErrInvalid
	}
	// The coordinator passes the same transaction to CMDB, identities, diffs and audit.
	return access.Classify(pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		scope, err := access.Scope(ctx, q, actor, "cloud.sync.apply")
		if err != nil {
			return err
		}
		job, account, err := jobFor(ctx, q, scope, id)
		if err != nil {
			return err
		}
		if job.Status != "PREVIEW" {
			return apperror.ErrConflict
		}
		if err := access.Version(job.Version, version); err != nil {
			return err
		}
		current, err := q.FindCloudAccount(ctx, account.ID)
		if err != nil {
			return err
		}
		if !current.Enabled {
			return apperror.ErrProtected
		}
		for _, diffID := range ids {
			if !access.ID(diffID) {
				return apperror.ErrInvalid
			}
			diff, err := q.FindCloudDiff(ctx, diffID)
			if err != nil {
				return err
			}
			if diff.JobID != id || diff.State != "PENDING" {
				return apperror.ErrConflict
			}
			var attributes map[string]any
			if err := json.Unmarshal(diff.Attributes, &attributes); err != nil {
				return err
			}
			asset, err := s.assets.ApplyCloud(ctx, tx, actor, diff.AssetID, diff.Name, job.TypeCode, account.DepartmentID, account.ProjectID, account.Environment, attributes, diff.ExpectedVersion)
			if err != nil {
				return err
			}
			if diff.AssetID == "" {
				if err := q.InsertExternalResource(ctx, dbgen.InsertExternalResourceParams{AccountID: account.ID, TypeCode: job.TypeCode, ExternalID: diff.ExternalID, AssetID: asset}); err != nil {
					return err
				}
			}
			if err := q.SetCloudDiffApplied(ctx, diffID); err != nil {
				return err
			}
		}
		remaining, err := q.CountPendingCloudDiffs(ctx, id)
		if err != nil {
			return err
		}
		state := "PREVIEW"
		if remaining == 0 {
			state = "APPLIED"
		}
		if err := q.SetCloudJobState(ctx, dbgen.SetCloudJobStateParams{ID: id, Status: state}); err != nil {
			return err
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: actor, Action: "cloud.sync.apply", ObjectID: id, RequestID: requestID})
	}))
}
