package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// parseCronWithTimezone parses a standard 5-field cron expression, honouring
// CRON_TZ/TZ prefixes and the schedule's timezone column.
func parseCronWithTimezone(expr, timezone string) (cron.Schedule, error) {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	spec := strings.TrimSpace(expr)
	if spec == "" {
		return nil, errors.New("empty cron expression")
	}
	tz := strings.TrimSpace(timezone)
	if tz != "" && tz != "UTC" && !strings.HasPrefix(spec, "CRON_TZ=") && !strings.HasPrefix(spec, "TZ=") {
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, fmt.Errorf("invalid timezone %q", tz)
		}
		spec = "CRON_TZ=" + tz + " " + spec
	}
	return parser.Parse(spec)
}

// fireSchedules claims due cron schedules with a lease, then enqueues one run
// per schedule and advances next_run_at atomically. Status/column schedules are
// queued by database triggers when an issue enters their column.
func (w *Worker) fireSchedules(ctx context.Context) {
	lease := 2 * time.Minute
	due, err := w.st.ClaimDueCronSchedules(ctx, 20, lease)
	if err != nil {
		w.log.Warn("claim schedules", "err", err)
		return
	}
	for _, sc := range due {
		if sc.Cron == nil || strings.TrimSpace(*sc.Cron) == "" {
			_ = w.st.PauseInvalidSchedule(ctx, sc.ID, "cron expression is missing")
			continue
		}
		schedule, err := parseCronWithTimezone(*sc.Cron, sc.Timezone)
		if err != nil {
			w.log.Warn("parse cron", "cron", *sc.Cron, "timezone", sc.Timezone, "err", err)
			_ = w.st.PauseInvalidSchedule(ctx, sc.ID, err.Error())
			continue
		}
		now := time.Now()
		next := schedule.Next(now)
		if next.IsZero() {
			_ = w.st.PauseInvalidSchedule(ctx, sc.ID, "cron expression has no next run")
			continue
		}
		scheduledFor := now
		if sc.NextRunAt != nil {
			scheduledFor = *sc.NextRunAt
		}
		if err := w.st.EnqueueCronScheduleRun(ctx, &sc, next, scheduledFor); err != nil {
			w.log.Warn("enqueue scheduled run", "schedule", sc.ID, "err", err)
			_ = w.st.ReleaseScheduleLease(ctx, sc.ID)
		}
	}
}

// processReminders creates one due-soon notification per assigned issue per
// day. issue_reminder_log provides the daily dedupe.
func (w *Worker) processReminders(ctx context.Context) {
	candidates, err := w.st.IssueReminderCandidates(ctx, 100)
	if err != nil {
		w.log.Warn("issue reminders", "err", err)
		return
	}
	for _, c := range candidates {
		claimed, err := w.st.ClaimIssueReminder(ctx, c.IssueID, c.UserID, "due")
		if err != nil || !claimed {
			continue
		}
		pid, iid := c.ProjectID, c.IssueID
		if _, err := w.st.CreateSystemNotification(ctx, c.UserID, &pid, &iid, "issue.due_soon", c.IssueKey+" is due"); err != nil {
			w.log.Warn("create reminder notification", "issue", c.IssueID, "err", err)
		}
	}
}
