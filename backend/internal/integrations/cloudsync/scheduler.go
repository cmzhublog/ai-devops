package cloudsync

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProcessSchedules atomically advances at most 20 due schedules and persists jobs.
// It shares the governance lock with manual enqueue and configuration changes.
// Missed activations collapse into one run; no cloud API is called in this transaction.
func ProcessSchedules(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	now = now.UTC()
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		rows, err := q.DueCloudSchedules(ctx, pgtype.Timestamptz{Time: now, Valid: true})
		if err != nil {
			return err
		}
		for _, row := range rows {
			next, parseErr := nextSchedule(row.CronExpression, row.Timezone, now)
			result := "INVALID_SCHEDULE"
			jobID := ""
			if parseErr == nil {
				result, jobID, err = enqueueScheduled(ctx, q, row)
				if err != nil {
					return err
				}
			} else {
				next = row.NextRunAt.Time
			}
			if err := q.InsertCloudScheduleRun(ctx, dbgen.InsertCloudScheduleRunParams{
				ID: uuid.NewString(), ScheduleID: row.ID, ScheduledFor: row.NextRunAt,
				TriggeredAt: pgtype.Timestamptz{Time: now, Valid: true}, Result: result, JobID: jobID,
			}); err != nil {
				return err
			}
			if err := q.AdvanceCloudSchedule(ctx, dbgen.AdvanceCloudScheduleParams{
				ID: row.ID, NextRunAt: pgtype.Timestamptz{Time: next, Valid: true}, Enabled: parseErr == nil,
			}); err != nil {
				return err
			}
		}
		return q.PruneCloudScheduleRuns(ctx)
	})
}
func enqueueScheduled(ctx context.Context, q *dbgen.Queries, row dbgen.DueCloudSchedulesRow) (string, string, error) {
	account, err := q.FindCloudAccount(ctx, row.AccountID)
	if err != nil {
		return "", "", err
	}
	if err := scheduledActorAllowed(ctx, q, row.ActorID, account.DepartmentID); err != nil {
		if errors.Is(err, apperror.ErrForbidden) || errors.Is(err, pgx.ErrNoRows) {
			return "SKIPPED_SCOPE", "", nil
		}
		return "", "", err
	}
	if err := access.Project(ctx, q, row.ActorID, account.ProjectID); err != nil {
		if errors.Is(err, apperror.ErrForbidden) {
			return "SKIPPED_SCOPE", "", nil
		}
		return "", "", err
	}
	project, err := q.FindProject(ctx, account.ProjectID)
	if err != nil {
		return "", "", err
	}
	if !account.Enabled || project.Archived {
		return "SKIPPED_ACCOUNT", "", nil
	}
	busy, err := q.HasActiveCloudJob(ctx, dbgen.HasActiveCloudJobParams{AccountID: row.AccountID, TypeCode: row.TypeCode})
	if err != nil {
		return "", "", err
	}
	if busy {
		return "SKIPPED_BUSY", "", nil
	}
	snapshot, err := json.Marshal(accountFromRow(account))
	if err != nil {
		return "", "", err
	}
	id := uuid.NewString()
	if err := q.InsertCloudJob(ctx, dbgen.InsertCloudJobParams{ID: id, AccountID: row.AccountID, TypeCode: row.TypeCode, ActorID: row.ActorID, AccountSnapshot: snapshot}); err != nil {
		return "", "", err
	}
	if err := q.SetCloudJobSchedule(ctx, dbgen.SetCloudJobScheduleParams{ID: id, ScheduleID: pgtype.UUID{Bytes: uuid.MustParse(row.ID), Valid: true}}); err != nil {
		return "", "", err
	}
	if err := q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: row.ActorID, Action: "cloud.sync.run", ObjectID: id, RequestID: uuid.NewString()}); err != nil {
		return "", "", err
	}
	return "ENQUEUED", id, nil
}
