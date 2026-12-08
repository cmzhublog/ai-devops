package cloudsync

import (
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // Container images need consistent IANA timezone data.

	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/robfig/cron/v3"
)

type ScheduleInput struct {
	Name           string `json:"name"`
	AccountID      string `json:"account_id"`
	TypeCode       string `json:"type_code"`
	CronExpression string `json:"cron_expression"`
	Timezone       string `json:"timezone"`
	Enabled        bool   `json:"enabled"`
	Version        int32  `json:"version"`
}
type Schedule struct {
	ID string `json:"id"`
	ScheduleInput
	AccountName     string     `json:"account_name"`
	ActorName       string     `json:"actor_name"`
	NextRunAt       *time.Time `json:"next_run_at"`
	LastTriggeredAt *time.Time `json:"last_triggered_at"`
	LastResult      string     `json:"last_result"`
}
type ScheduleRun struct {
	ID           string    `json:"id"`
	ScheduledFor time.Time `json:"scheduled_for"`
	TriggeredAt  time.Time `json:"triggered_at"`
	Result       string    `json:"result"`
	JobID        string    `json:"job_id"`
	JobStatus    string    `json:"job_status"`
}

// nextSchedule accepts only five-field cron. Timezone is a separate validated input.
func nextSchedule(expression, timezone string, after time.Time) (time.Time, error) {
	fields := strings.Fields(expression)
	if len(expression) > 128 || len(fields) != 5 || !regexp.MustCompile(`^[0-9A-Za-z*,/\-? ]+$`).MatchString(strings.Join(fields, " ")) {
		return time.Time{}, apperror.InvalidFields(map[string]string{"cron_expression": "请输入五段 Cron：分 时 日 月 周，例如 0 */6 * * *；不支持秒、@every 或内嵌时区"})
	}
	if len(timezone) > 64 || timezone == "Local" || !regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+./-]*$`).MatchString(timezone) {
		return time.Time{}, apperror.InvalidFields(map[string]string{"timezone": "请输入有效 IANA 时区，例如 Asia/Shanghai 或 UTC"})
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return time.Time{}, apperror.InvalidFields(map[string]string{"timezone": "时区不存在，请使用 Asia/Shanghai、UTC 等 IANA 时区"})
	}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	schedule, err := parser.Parse("CRON_TZ=" + timezone + " " + strings.Join(fields, " "))
	if err != nil {
		return time.Time{}, apperror.InvalidFields(map[string]string{"cron_expression": "Cron 格式或数值范围无效，请检查分、时、日、月、周"})
	}
	next := schedule.Next(after).UTC()
	if next.IsZero() {
		return time.Time{}, apperror.InvalidFields(map[string]string{"cron_expression": "该表达式在未来没有有效执行时间，请检查日期组合"})
	}
	return next, nil
}
