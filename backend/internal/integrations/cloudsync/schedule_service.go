package cloudsync

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Service) Schedules(ctx context.Context, actor string) ([]Schedule, error) {
	scope, err := access.Scope(ctx, s.q, actor, "cloud.sync.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListCloudSchedules(ctx, dbgen.ListCloudSchedulesParams{Actor: actor, AllScope: scope.All, Departments: scope.DepartmentIDs})
	if err != nil {
		return nil, err
	}
	result := []Schedule{}
	for _, r := range rows {
		item := Schedule{ID: r.ID, ScheduleInput: ScheduleInput{Name: r.Name, AccountID: r.AccountID, TypeCode: r.TypeCode, CronExpression: r.CronExpression, Timezone: r.Timezone, Enabled: r.Enabled, Version: r.Version}, AccountName: r.AccountName, ActorName: r.ActorName, LastResult: r.LastResult}
		if r.Enabled {
			next := r.NextRunAt.Time
			item.NextRunAt = &next
		}
		if r.LastTriggeredAt.Valid {
			last := r.LastTriggeredAt.Time
			item.LastTriggeredAt = &last
		}
		result = append(result, item)
	}
	return result, nil
}
func (s *Service) SaveSchedule(ctx context.Context, actor, requestID, id string, input ScheduleInput) (string, error) {
	creating := id == ""
	if creating {
		id = uuid.NewString()
	}
	input.Name = strings.TrimSpace(input.Name)
	if !access.ID(id) || !access.ID(input.AccountID) || !slices.Contains([]string{"ecs", "rds"}, input.TypeCode) {
		return "", apperror.ErrInvalid
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 80 {
		return "", apperror.InvalidFields(map[string]string{"name": "名称须为 1–80 个字符，不能全为空白"})
	}
	next, err := nextSchedule(input.CronExpression, input.Timezone, time.Now())
	if err != nil {
		return "", err
	}
	input.CronExpression = strings.Join(strings.Fields(input.CronExpression), " ")
	err = access.Write(ctx, s.pool, actor, requestID, "cloud.schedule.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		account, err := q.FindCloudAccount(ctx, input.AccountID)
		if err != nil {
			return err
		}
		if err := access.Require(scope, account.DepartmentID); err != nil {
			return err
		}
		if err := access.Project(ctx, q, actor, account.ProjectID); err != nil {
			return err
		}
		if !creating {
			old, err := q.FindCloudSchedule(ctx, id)
			if err != nil {
				return err
			}
			if err := access.Require(scope, old.DepartmentID); err != nil {
				return err
			}
			if old.DeletedAt.Valid {
				return apperror.ErrNotFound
			}
			if old.AccountID != input.AccountID || old.TypeCode != input.TypeCode {
				return apperror.InvalidFields(map[string]string{"account_id": "账号和资源类型创建后不可修改，请新建计划"})
			}
			if err := access.Version(old.Version, input.Version); err != nil {
				return err
			}
		}
		if input.Enabled {
			if err := scheduledActorAllowed(ctx, q, actor, account.DepartmentID); err != nil {
				return err
			}
			project, err := q.FindProject(ctx, account.ProjectID)
			if err != nil {
				return err
			}
			if !account.Enabled || project.Archived {
				return apperror.ProtectedFields(map[string]string{"enabled": "云账号已停用或项目已归档，无法启用定时同步"})
			}
		}
		timestamp := pgtype.Timestamptz{Time: next, Valid: true}
		if creating {
			count, err := q.CountCloudSchedules(ctx)
			if err != nil {
				return err
			}
			if count >= 500 {
				return apperror.ErrProtected
			}
			return q.InsertCloudSchedule(ctx, dbgen.InsertCloudScheduleParams{ID: id, Name: input.Name, AccountID: input.AccountID, TypeCode: input.TypeCode, CronExpression: input.CronExpression, Timezone: input.Timezone, Enabled: input.Enabled, ActorID: actor, NextRunAt: timestamp})
		}
		return q.UpdateCloudSchedule(ctx, dbgen.UpdateCloudScheduleParams{ID: id, Name: input.Name, CronExpression: input.CronExpression, Timezone: input.Timezone, Enabled: input.Enabled, ActorID: actor, NextRunAt: timestamp})
	})
	if errors.Is(err, apperror.ErrConflict) && creating {
		return "", apperror.ConflictFields(map[string]string{"account_id": "此账号和资源类型已有定时计划，请编辑现有计划"})
	}
	return id, err
}
func scheduledActorAllowed(ctx context.Context, q *dbgen.Queries, actor, department string) error {
	for _, action := range []string{"cloud.schedule.manage", "cloud.sync.run"} {
		scope, err := access.Scope(ctx, q, actor, action)
		if err != nil {
			return err
		}
		if err := access.Require(scope, department); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) DeleteSchedule(ctx context.Context, actor, requestID, id string, version int32) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	return access.Write(ctx, s.pool, actor, requestID, "cloud.schedule.manage", id, func(q *dbgen.Queries, scope authorization.Scope) error {
		row, err := q.FindCloudSchedule(ctx, id)
		if err != nil {
			return err
		}
		if err := access.Require(scope, row.DepartmentID); err != nil {
			return err
		}
		account, err := q.FindCloudAccount(ctx, row.AccountID)
		if err != nil {
			return err
		}
		if err := access.Project(ctx, q, actor, account.ProjectID); err != nil {
			return err
		}
		if row.DeletedAt.Valid {
			return apperror.ErrNotFound
		}
		if err := access.Version(row.Version, version); err != nil {
			return err
		}
		return q.DeleteCloudSchedule(ctx, id)
	})
}
func (s *Service) ScheduleRuns(ctx context.Context, actor, id string) ([]ScheduleRun, error) {
	if !access.ID(id) {
		return nil, apperror.ErrInvalid
	}
	scope, err := access.Scope(ctx, s.q, actor, "cloud.sync.read")
	if err != nil {
		return nil, err
	}
	row, err := s.q.FindCloudSchedule(ctx, id)
	if err != nil {
		return nil, access.Classify(err)
	}
	if err := access.Require(scope, row.DepartmentID); err != nil {
		return nil, err
	}
	account, err := s.q.FindCloudAccount(ctx, row.AccountID)
	if err != nil {
		return nil, err
	}
	if err := access.Project(ctx, s.q, actor, account.ProjectID); err != nil {
		return nil, err
	}
	rows, err := s.q.ListCloudScheduleRuns(ctx, id)
	if err != nil {
		return nil, err
	}
	result := []ScheduleRun{}
	for _, r := range rows {
		result = append(result, ScheduleRun{ID: r.ID, ScheduledFor: r.ScheduledFor.Time, TriggeredAt: r.TriggeredAt.Time, Result: r.Result, JobID: r.JobID, JobStatus: r.JobStatus})
	}
	return result, nil
}
