// Package audit exposes immutable operation records to globally authorized readers.
package audit

import (
	"context"
	"time"

	"github.com/cmzhublog/ai-devops/backend/internal/platform/access"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	ID        string    `json:"id"`
	ActorID   string    `json:"actor_id"`
	Action    string    `json:"action"`
	ObjectID  string    `json:"object_id"`
	RequestID string    `json:"request_id"`
	CreatedAt time.Time `json:"created_at"`
}
type Page struct {
	Items    []Event `json:"items"`
	Total    int64   `json:"total"`
	Page     int32   `json:"page"`
	PageSize int32   `json:"page_size"`
}
type Service struct{ q *dbgen.Queries }

func NewService(pool *pgxpool.Pool) *Service { return &Service{q: dbgen.New(pool)} }
func (s *Service) List(ctx context.Context, actor string, page, size int32) (Page, error) {
	if page < 1 || page > 100000 || size < 1 || size > 100 {
		return Page{}, apperror.ErrInvalid
	}
	if _, err := access.Scope(ctx, s.q, actor, "audit.read"); err != nil {
		return Page{}, err
	}
	rows, err := s.q.ListAuditEvents(ctx, dbgen.ListAuditEventsParams{PageLimit: size, PageOffset: (page - 1) * size})
	if err != nil {
		return Page{}, err
	}
	total, err := s.q.CountAuditEvents(ctx)
	if err != nil {
		return Page{}, err
	}
	items := []Event{}
	for _, row := range rows {
		items = append(items, Event{ID: row.ID, ActorID: row.ActorID, Action: row.Action, ObjectID: row.ObjectID, RequestID: row.RequestID, CreatedAt: row.CreatedAt.Time})
	}
	return Page{Items: items, Total: total, Page: page, PageSize: size}, nil
}
