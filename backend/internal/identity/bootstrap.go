package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

// Bootstrap is a local operator command. It cannot reset an existing account.
func (s *Service) Bootstrap(ctx context.Context, password string) error {
	return s.bootstrap(ctx, password, false)
}

// BootstrapIfEmpty preserves existing accounts during repeat Compose deployments.
func (s *Service) BootstrapIfEmpty(ctx context.Context, password string) error {
	return s.bootstrap(ctx, password, true)
}

func (s *Service) bootstrap(ctx context.Context, password string, preserveExisting bool) error {
	if len(password) < 12 || len(password) > 72 {
		return errors.New("bootstrap password must contain 12 to 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return fmt.Errorf("hash bootstrap password: %w", err)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(41800729)"); err != nil {
			return err
		}
		q := dbgen.New(tx)
		count, err := q.CountUsersTotal(ctx)
		if err != nil {
			return err
		}
		if count > 0 {
			if preserveExisting {
				return nil
			}
			return errors.New("bootstrap refused: users already exist")
		}
		departmentID, userID, roleID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		if err := q.InsertDepartment(ctx, dbgen.InsertDepartmentParams{ID: departmentID, Name: "平台运维中心", ParentID: ""}); err != nil {
			return err
		}
		if err := q.InsertDepartmentClosure(ctx, dbgen.InsertDepartmentClosureParams{ID: departmentID, ParentID: ""}); err != nil {
			return err
		}
		if err := q.InsertUser(ctx, dbgen.InsertUserParams{ID: userID, Username: "admin", DisplayName: "平台管理员", DepartmentID: departmentID, PasswordHash: string(hash)}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO roles(id,code,name,builtin) VALUES($1,'platform_admin','平台管理员',true)", roleID); err != nil {
			return err
		}
		for _, action := range authorization.Permissions {
			if _, err := tx.Exec(ctx, "INSERT INTO role_permissions(role_id,permission) VALUES($1,$2)", roleID, action); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "INSERT INTO role_bindings(id,user_id,role_id,scope_kind) VALUES($1,$2,$3,'all')", uuid.NewString(), userID, roleID); err != nil {
			return err
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: userID, Action: "identity.bootstrap", ObjectID: userID, RequestID: uuid.NewString()})
	})
}
