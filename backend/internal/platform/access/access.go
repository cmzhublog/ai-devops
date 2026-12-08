// Package access coordinates authorized, audited business transactions.
package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Scope(ctx context.Context, q *dbgen.Queries, actor, action string) (authorization.Scope, error) {
	scope, err := authorization.NewService(q).ScopeFor(ctx, actor, action)
	if err != nil {
		return scope, err
	}
	if (!scope.All && len(scope.DepartmentIDs) == 0) || (authorization.IsGlobalAction(action) && !scope.All) {
		return scope, apperror.ErrForbidden
	}
	return scope, nil
}

// Business writers share the governance lock so reference checks and scope
// changes cannot race. This favors correctness for the initial single-company deployment.
func Write(ctx context.Context, pool *pgxpool.Pool, actor, requestID, action, id string, change func(*dbgen.Queries, authorization.Scope) error) error {
	return Classify(pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockIdentityManagement(ctx); err != nil {
			return err
		}
		scope, err := Scope(ctx, q, actor, action)
		if err != nil {
			return err
		}
		if err := change(q, scope); err != nil {
			return err
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: actor, RequestID: requestID, Action: action, ObjectID: id})
	}))
}
func Classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrNotFound
	}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) {
		switch pgerr.Code {
		case "23505":
			return apperror.ErrConflict
		case "23503":
			return apperror.ErrProtected
		case "23514", "22P02":
			return apperror.ErrInvalid
		}
	}
	return err
}
func Version(actual, expected int32) error {
	if expected < 1 {
		return apperror.ErrInvalid
	}
	if actual != expected {
		return apperror.ErrConflict
	}
	return nil
}
func ID(id string) bool { _, err := uuid.Parse(id); return err == nil }
func Require(scope authorization.Scope, department string) error {
	if !scope.Contains(department) {
		return apperror.ErrForbidden
	}
	return nil
}
func Invalid(reason string) error { return fmt.Errorf("%s: %w", reason, apperror.ErrInvalid) }
