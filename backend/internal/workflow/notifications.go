package workflow

import (
	"context"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (s *Service) Notifications(ctx context.Context, actor string) ([]Notification, error) {
	if _, err := access.Scope(ctx, s.q, actor, "notification.read"); err != nil {
		return nil, err
	}
	rows, err := s.q.ListNotifications(ctx, actor)
	if err != nil {
		return nil, err
	}
	items := []Notification{}
	for _, r := range rows {
		item := Notification{ID: r.ID, ObjectID: r.ObjectID, EventType: r.EventType, Message: r.Message, CreatedAt: r.CreatedAt.Time}
		if r.ReadAt.Valid {
			t := r.ReadAt.Time
			item.ReadAt = &t
		}
		items = append(items, item)
	}
	return items, nil
}
func (s *Service) ReadNotification(ctx context.Context, actor, id string) error {
	if !access.ID(id) {
		return apperror.ErrInvalid
	}
	if _, err := access.Scope(ctx, s.q, actor, "notification.read"); err != nil {
		return err
	}
	return s.q.ReadNotification(ctx, dbgen.ReadNotificationParams{ID: id, UserID: actor})
}

// ProcessNotifications has no external side effects. Both the notification and
// its Outbox acknowledgement commit in one transaction; a crash rolls both back.
// External transports must use separate leased jobs rather than hold this lock.
func ProcessNotifications(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		nodes, err := q.FindDueWorkflowNodes(ctx)
		if err != nil {
			return err
		}
		for _, node := range nodes {
			if err := q.InsertWorkflowReminder(ctx, dbgen.InsertWorkflowReminderParams{NodeID: node.ID, ScheduledAt: node.RemindAt}); err != nil {
				return err
			}
			users, err := q.PendingNodeAssignees(ctx, node.ID)
			if err != nil {
				return err
			}
			instance, err := q.FindWorkflowInstance(ctx, node.InstanceID)
			if err != nil {
				return err
			}
			if len(users) == 0 {
				r, err := q.FindRequest(ctx, instance.RequestID)
				if err != nil {
					return err
				}
				users = []string{r.ApplicantID}
			}
			for _, user := range users {
				if err := notify(ctx, q, user, instance.RequestID, "overdue", "流程节点已超时，请查看待办或联系流程管理员；系统不会自动审批"); err != nil {
					return err
				}
			}
			if err := q.AdvanceWorkflowReminder(ctx, node.ID); err != nil {
				return err
			}
		}
		events, err := q.ClaimNotificationEvents(ctx)
		if err != nil {
			return err
		}
		for _, event := range events {
			if err := q.InsertNotification(ctx, dbgen.InsertNotificationParams{ID: uuid.NewString(), EventID: event.ID, UserID: event.UserID, ObjectID: event.ObjectID, EventType: event.EventType, Message: event.Message}); err != nil {
				return err
			}
			if err := q.MarkOutboxDelivered(ctx, event.ID); err != nil {
				return err
			}
		}
		return nil
	})
}
