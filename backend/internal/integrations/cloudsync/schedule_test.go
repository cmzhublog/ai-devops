package cloudsync

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/cmdb"
	"github.com/cmzhublog/ai-devops/backend/internal/identity"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/testdb"
	"github.com/cmzhublog/ai-devops/backend/internal/projects"
	"github.com/google/uuid"
)

func TestScheduleCronAndTimezones(t *testing.T) {
	now := time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)
	next, err := nextSchedule("0 2 * * *", "Asia/Shanghai", now)
	if err != nil || !next.Equal(time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)) {
		t.Fatal("Shanghai daily schedule incorrect", next, err)
	}
	next, err = nextSchedule("0 2 * * *", "UTC", now)
	if err != nil || !next.Equal(time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)) {
		t.Fatal("UTC daily schedule incorrect", next, err)
	}
	for _, invalid := range []string{"", "TZ=0", "CRON_TZ=UTC * * * * *", "@every 1m", "0 * * * * *", "60 * * * *", "0 0 30 2 *"} {
		if _, err := nextSchedule(invalid, "UTC", now); !errors.Is(err, apperror.ErrInvalid) {
			t.Fatalf("invalid cron accepted: %s", invalid)
		}
	}
	for _, zone := range []string{"", "Local", "Mars/Base", "UTC now", "/etc/passwd"} {
		if _, err := nextSchedule("0 * * * *", zone, now); !errors.Is(err, apperror.ErrInvalid) {
			t.Fatal("invalid timezone accepted")
		}
	}
	// A nonexistent local hour at the DST transition is skipped, not run at a different hour.
	next, err = nextSchedule("30 2 * * *", "America/New_York", time.Date(2026, 3, 8, 6, 0, 0, 0, time.UTC))
	if err != nil || !next.Equal(time.Date(2026, 3, 9, 6, 30, 0, 0, time.UTC)) {
		t.Fatal("DST skip incorrect", next, err)
	}
}
func TestDurableSchedulesConcurrencyScopesAndPause(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	q := dbgen.New(pool)
	iam, err := identity.NewService(pool, authorization.NewService(q))
	if err != nil {
		t.Fatal(err)
	}
	password := uuid.NewString()
	if err := iam.Bootstrap(ctx, password); err != nil {
		t.Fatal(err)
	}
	_, session, err := iam.Login(ctx, identity.LoginInput{Username: "admin", Password: password}, uuid.NewString(), uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	admin, department := session.User.ID, session.User.DepartmentID
	group, err := iam.SaveGroup(ctx, admin, uuid.NewString(), "", identity.GroupInput{Code: "schedule-ops", Name: "支持组", MemberIDs: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	project, err := projects.NewService(pool).Save(ctx, admin, uuid.NewString(), "", projects.Input{Code: "schedule-project", Name: "计划项目", DepartmentID: department, OwnerID: admin, SupportGroupID: group, Environment: "development"})
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(pool)
	account, err := s.SaveAccount(ctx, admin, uuid.NewString(), "", AccountInput{Code: "schedule-cloud", Name: "计划账号", CredentialReference: "test-only-reference", DepartmentID: department, ProjectID: project, Region: "cn-hangzhou", Environment: "development", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	operator, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "scheduler", DisplayName: "调度员", DepartmentID: department, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	role, err := iam.SaveRole(ctx, admin, uuid.NewString(), "", identity.RoleInput{Code: "schedule-operator", Name: "定时管理", Permissions: []string{"cloud.schedule.manage", "cloud.sync.run", "cloud.sync.read", "cloud.account.read"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: operator.ID, ScopeKind: "department", DepartmentID: department})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cmdb.NewService(pool).GrantResource(ctx, admin, uuid.NewString(), "project", project, cmdb.GrantInput{UserID: operator.ID}); err != nil {
		t.Fatal(err)
	}
	input := ScheduleInput{Name: "每分钟采集", AccountID: account, TypeCode: "ecs", CronExpression: "* * * * *", Timezone: "Asia/Shanghai", Enabled: true}
	id, err := s.SaveSchedule(ctx, operator.ID, uuid.NewString(), "", input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSchedule(ctx, operator.ID, uuid.NewString(), "", input); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("duplicate account/type plan accepted", err)
	}
	list, err := s.Schedules(ctx, operator.ID)
	if err != nil || len(list) != 1 || list[0].NextRunAt == nil || !list[0].NextRunAt.After(time.Now()) {
		t.Fatal("next activation missing", err)
	}

	other, err := iam.CreateDepartment(ctx, admin, uuid.NewString(), identity.CreateDepartmentInput{Name: "隔离部门"})
	if err != nil {
		t.Fatal(err)
	}
	outsider, err := iam.CreateUser(ctx, admin, uuid.NewString(), identity.CreateUserInput{Username: "schedule-outsider", DisplayName: "其他部门", DepartmentID: other.ID, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iam.SaveBinding(ctx, admin, uuid.NewString(), "", identity.BindingInput{RoleID: role, SubjectType: "user", SubjectID: outsider.ID, ScopeKind: "department", DepartmentID: other.ID}); err != nil {
		t.Fatal(err)
	}
	hidden, err := s.Schedules(ctx, outsider.ID)
	if err != nil || len(hidden) != 0 {
		t.Fatal("schedule list escaped department scope", err)
	}
	if _, err := s.ScheduleRuns(ctx, outsider.ID, id); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("other department read schedule history", err)
	}
	if _, err := s.SaveSchedule(ctx, outsider.ID, uuid.NewString(), "", input); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("other department configured schedule", err)
	}
	at := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	setDue := func(when time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE cloud_sync_schedules SET next_run_at=$2 WHERE id=$1", id, when); err != nil {
			t.Fatal(err)
		}
	}
	runs := func() []ScheduleRun {
		t.Helper()
		result, err := s.ScheduleRuns(ctx, operator.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	dispatch := func(when time.Time) {
		t.Helper()
		setDue(when)
		if err := ProcessSchedules(ctx, pool, when); err != nil {
			t.Fatal(err)
		}
	}
	// Resume after downtime: only one activation, even with two scheduler processes.
	setDue(at.Add(-24 * time.Hour))
	var groupWait sync.WaitGroup
	failures := make(chan error, 2)
	for range 2 {
		groupWait.Add(1)
		go func() { defer groupWait.Done(); failures <- ProcessSchedules(ctx, pool, at) }()
	}
	groupWait.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	first := runs()
	if len(first) != 1 || first[0].Result != "ENQUEUED" || first[0].JobStatus != "QUEUED" {
		t.Fatal("duplicate or missing durable enqueue", first)
	}
	jobID := first[0].JobID
	row, err := q.FindCloudSchedule(ctx, id)
	if err != nil || !row.NextRunAt.Time.After(at) || row.Version != 1 {
		t.Fatal("missed slots replayed or config version changed", err)
	}
	jobs, err := s.Jobs(ctx, operator.ID)
	if err != nil || len(jobs) != 1 || jobs[0].ScheduleName != input.Name {
		t.Fatal("scheduled job source missing", err)
	}
	dispatch(at.Add(time.Minute))
	if result := runs()[0].Result; result != "SKIPPED_BUSY" {
		t.Fatal("running overlap not skipped", result)
	}
	if err := q.SetCloudJobState(ctx, dbgen.SetCloudJobStateParams{ID: jobID, Status: "PREVIEW"}); err != nil {
		t.Fatal(err)
	}
	dispatch(at.Add(2 * time.Minute))
	if result := runs()[0].Result; result != "SKIPPED_BUSY" {
		t.Fatal("pending preview was replaced", result)
	}
	current, err := q.FindCloudJob(ctx, jobID)
	if err != nil || current.Status != "PREVIEW" {
		t.Fatal("scheduler auto-applied a preview", err)
	}
	if err := s.Cancel(ctx, operator.ID, uuid.NewString(), jobID, current.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE cloud_accounts SET enabled=false WHERE id=$1", account); err != nil {
		t.Fatal(err)
	}
	dispatch(at.Add(3 * time.Minute))
	if result := runs()[0].Result; result != "SKIPPED_ACCOUNT" {
		t.Fatal("disabled account executed", result)
	}
	if _, err := pool.Exec(ctx, "UPDATE cloud_accounts SET enabled=true WHERE id=$1", account); err != nil {
		t.Fatal(err)
	}
	inactive := false
	if err := iam.UpdateUser(ctx, admin, uuid.NewString(), operator.ID, identity.UpdateUserInput{DisplayName: operator.DisplayName, DepartmentID: department, Active: &inactive, Version: 1}); err != nil {
		t.Fatal(err)
	}
	dispatch(at.Add(4 * time.Minute))
	adminRuns, err := s.ScheduleRuns(ctx, admin, id)
	if err != nil || adminRuns[0].Result != "SKIPPED_SCOPE" {
		t.Fatal("revoked execution identity still dispatched", err)
	}
	if _, err := s.ScheduleRuns(ctx, operator.ID, id); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatal("inactive identity read run history", err)
	}
	active := true
	if err := iam.UpdateUser(ctx, admin, uuid.NewString(), operator.ID, identity.UpdateUserInput{DisplayName: operator.DisplayName, DepartmentID: department, Active: &active, Version: 2}); err != nil {
		t.Fatal(err)
	}
	input.Enabled = false
	input.Version = 1
	if _, err := s.SaveSchedule(ctx, operator.ID, uuid.NewString(), id, input); err != nil {
		t.Fatal(err)
	}
	before := len(runs())
	dispatch(at.Add(5 * time.Minute))
	if len(runs()) != before {
		t.Fatal("paused plan ran")
	}
	if _, err := s.SaveSchedule(ctx, operator.ID, uuid.NewString(), id, input); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("stale schedule edit accepted")
	}
	input.Enabled = true
	input.Version = 2
	if _, err := s.SaveSchedule(ctx, operator.ID, uuid.NewString(), id, input); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSchedule(ctx, operator.ID, uuid.NewString(), id, 2); !errors.Is(err, apperror.ErrConflict) {
		t.Fatal("stale delete accepted")
	}
	if err := s.DeleteSchedule(ctx, operator.ID, uuid.NewString(), id, 3); err != nil {
		t.Fatal(err)
	}
	list, err = s.Schedules(ctx, operator.ID)
	if err != nil || len(list) != 0 {
		t.Fatal("deleted schedule listed", err)
	}
	if len(runs()) != before {
		t.Fatal("deleting plan removed run history")
	}
	dispatch(at.Add(6 * time.Minute))
	if len(runs()) != before {
		t.Fatal("deleted plan ran")
	}
	if _, err := s.SaveSchedule(ctx, operator.ID, uuid.NewString(), "", input); err != nil {
		t.Fatal("deleted scope could not be reconfigured", err)
	}
}
