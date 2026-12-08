package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cmzhublog/ai-devops/backend/internal/authorization"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/apperror"
	"github.com/cmzhublog/ai-devops/backend/internal/platform/dbgen"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const SessionLifetime = 8 * time.Hour

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`)

type Service struct {
	pool          *pgxpool.Pool
	queries       *dbgen.Queries
	authorization *authorization.Service
	dummyHash     []byte
	directory     Directory
}

func NewService(pool *pgxpool.Pool, auth *authorization.Service) (*Service, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(randomToken()), 12)
	if err != nil {
		return nil, fmt.Errorf("prepare password verification: %w", err)
	}
	return &Service{pool: pool, queries: dbgen.New(pool), authorization: auth, dummyHash: hash}, nil
}

func (s *Service) Login(ctx context.Context, input LoginInput, source, requestID string) (string, Session, error) {
	if len(input.Username) > 64 || len(input.Password) > 72 || input.Username == "" || input.Password == "" {
		return "", Session{}, apperror.ErrUnauthorized
	}
	// Check the source first so blocked clients cannot keep creating account keys.
	ipAttempts, err := s.queries.TakeRateLimit(ctx, tokenHash("login-ip:"+source))
	if err != nil {
		return "", Session{}, fmt.Errorf("limit login source: %w", err)
	}
	if ipAttempts > 30 {
		return "", Session{}, apperror.ErrRateLimited
	}
	userAttempts, err := s.queries.TakeRateLimit(ctx, tokenHash("login-user:"+strings.ToLower(input.Username)))
	if err != nil {
		return "", Session{}, fmt.Errorf("limit login account: %w", err)
	}
	if userAttempts > 8 {
		return "", Session{}, apperror.ErrRateLimited
	}
	user, err := s.queries.FindLogin(ctx, input.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(input.Password))
		return "", Session{}, apperror.ErrUnauthorized
	}
	if err != nil {
		return "", Session{}, fmt.Errorf("find login account: %w", err)
	}
	sourceInfo, err := s.queries.FindUserSource(ctx, user.ID)
	if err != nil {
		return "", Session{}, err
	}
	if !user.Active {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(input.Password))
		return "", Session{}, apperror.ErrUnauthorized
	}
	lifetime := SessionLifetime
	if sourceInfo.IdentitySource == "ldap" {
		if s.directory == nil || s.directory.Authenticate(ctx, input.Username, input.Password, sourceInfo.DirectorySubject) != nil {
			return "", Session{}, apperror.ErrUnauthorized
		}
		lifetime = 15 * time.Minute
	} else if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		return "", Session{}, apperror.ErrUnauthorized
	}
	token, csrf := randomToken(), randomToken()
	err = s.withinTx(ctx, func(q *dbgen.Queries) error {
		if err := q.InsertSession(ctx, dbgen.InsertSessionParams{TokenHash: tokenHash(token), UserID: user.ID, CSRFToken: csrf, AuthVersion: user.AuthVersion, ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(lifetime), Valid: true}}); err != nil {
			return err
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: user.ID, Action: "identity.login", ObjectID: user.ID, RequestID: requestID})
	})
	if err != nil {
		return "", Session{}, fmt.Errorf("create session: %w", err)
	}
	return token, Session{User: User{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, DepartmentID: user.DepartmentID}, CSRFToken: csrf}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if len(token) != 64 {
		return Session{}, apperror.ErrUnauthorized
	}
	row, err := s.queries.FindSession(ctx, tokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, apperror.ErrUnauthorized
	}
	if err != nil {
		return Session{}, fmt.Errorf("load session: %w", err)
	}
	return Session{User: User{ID: row.ID, Username: row.Username, DisplayName: row.DisplayName, DepartmentID: row.DepartmentID}, CSRFToken: row.CSRFToken}, nil
}

func (s *Service) Logout(ctx context.Context, token, requestID string) error {
	session, err := s.Authenticate(ctx, token)
	if err != nil {
		return err
	}
	err = s.withinTx(ctx, func(q *dbgen.Queries) error {
		if err := q.DeleteSession(ctx, tokenHash(token)); err != nil {
			return err
		}
		return q.RecordAudit(ctx, dbgen.RecordAuditParams{ID: uuid.NewString(), ActorID: session.User.ID, Action: "identity.logout", ObjectID: session.User.ID, RequestID: requestID})
	})
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *Service) CheckRequestLimit(ctx context.Context, userID string) error {
	attempts, err := s.queries.TakeRateLimit(ctx, tokenHash("api-user:"+userID))
	if err != nil {
		return fmt.Errorf("limit authenticated request: %w", err)
	}
	if attempts > 180 {
		return apperror.ErrRateLimited
	}
	return nil
}

type Department struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
	Version  int32  `json:"version"`
}
type UserRecord struct {
	User
	IdentitySource string `json:"identity_source"`
	DepartmentName string `json:"department_name"`
	Active         bool   `json:"active"`
	Version        int32  `json:"version"`
}
type Role struct {
	ID          string   `json:"id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	Version     int32    `json:"version"`
	Builtin     bool     `json:"builtin"`
}

func (s *Service) Departments(ctx context.Context, actor string) ([]Department, error) {
	scope, err := s.require(ctx, actor, "iam.department.read")
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.ListDepartments(ctx, dbgen.ListDepartmentsParams{AllDepartments: scope.All, DepartmentIds: scope.DepartmentIDs})
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}
	items := []Department{}
	for _, r := range rows {
		items = append(items, Department{ID: r.ID, Name: r.Name, ParentID: r.ParentID, Version: r.Version})
	}
	return items, nil
}

func (s *Service) Users(ctx context.Context, actor string, page, pageSize int32) ([]UserRecord, int64, error) {
	return s.SearchUsers(ctx, actor, page, pageSize, "")
}

type UserFilter struct {
	DepartmentID string
	ActiveOnly   bool
}

func (s *Service) SearchUsers(ctx context.Context, actor string, page, pageSize int32, search string) ([]UserRecord, int64, error) {
	return s.SearchUsersFiltered(ctx, actor, page, pageSize, search, UserFilter{})
}
func (s *Service) SearchUsersFiltered(ctx context.Context, actor string, page, pageSize int32, search string, filter UserFilter) ([]UserRecord, int64, error) {
	if filter.DepartmentID != "" && !validID(filter.DepartmentID) {
		return nil, 0, apperror.ErrInvalid
	}
	if len(search) > 100 {
		return nil, 0, apperror.ErrInvalid
	}
	scope, err := s.require(ctx, actor, "iam.user.read")
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.queries.ListUsers(ctx, dbgen.ListUsersParams{FilterDepartment: filter.DepartmentID, ActiveOnly: filter.ActiveOnly, Search: search, AllDepartments: scope.All, DepartmentIds: scope.DepartmentIDs, Limit: pageSize, Offset: (page - 1) * pageSize})
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	total, err := s.queries.CountUsers(ctx, dbgen.CountUsersParams{FilterDepartment: filter.DepartmentID, ActiveOnly: filter.ActiveOnly, Search: search, AllDepartments: scope.All, DepartmentIds: scope.DepartmentIDs})
	if err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	items := []UserRecord{}
	for _, r := range rows {
		items = append(items, UserRecord{User: User{ID: r.ID, Username: r.Username, DisplayName: r.DisplayName, DepartmentID: r.DepartmentID}, DepartmentName: r.DepartmentName, IdentitySource: r.IdentitySource, Active: r.Active, Version: r.Version})
	}
	return items, total, nil
}

func (s *Service) Roles(ctx context.Context, actor string) ([]Role, error) {
	scope, err := s.require(ctx, actor, "iam.role.read")
	if err != nil {
		return nil, err
	}
	// Role definitions are global; a department range cannot expose them.
	if !scope.All {
		return nil, apperror.ErrForbidden
	}
	rows, err := s.queries.ListRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	items := []Role{}
	for _, r := range rows {
		items = append(items, Role{ID: r.ID, Code: r.Code, Name: r.Name, Permissions: r.Permissions, Version: r.Version, Builtin: r.Builtin})
	}
	return items, nil
}

func (s *Service) CreateDepartment(ctx context.Context, actor, requestID string, input CreateDepartmentInput) (Department, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 80 {
		return Department{}, apperror.ErrInvalid
	}
	if input.ParentID != "" {
		if _, err := uuid.Parse(input.ParentID); err != nil {
			return Department{}, apperror.ErrInvalid
		}
	}
	id := uuid.NewString()
	err := s.manage(ctx, actor, requestID, "iam.department.create", id, func(q *dbgen.Queries, auth *authorization.Service, scope authorization.Scope) error {
		if !scope.All && (input.ParentID == "" || !scope.Contains(input.ParentID)) {
			return apperror.ErrForbidden
		}
		if input.ParentID != "" {
			if _, err := q.FindManagedDepartment(ctx, input.ParentID); err != nil {
				return err
			}
		}
		if err := q.InsertDepartment(ctx, dbgen.InsertDepartmentParams{ID: id, Name: input.Name, ParentID: input.ParentID}); err != nil {
			return err
		}
		if err := q.InsertDepartmentClosure(ctx, dbgen.InsertDepartmentClosureParams{ID: id, ParentID: input.ParentID}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Department{}, classifyWrite(err)
	}
	return Department{ID: id, Name: input.Name, ParentID: input.ParentID, Version: 1}, nil
}

func (s *Service) CreateUser(ctx context.Context, actor, requestID string, input CreateUserInput) (User, error) {
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if !usernamePattern.MatchString(input.Username) || input.DisplayName == "" || utf8.RuneCountInString(input.DisplayName) > 80 || len(input.Password) < 12 || len(input.Password) > 72 {
		return User{}, apperror.ErrInvalid
	}
	if _, err := uuid.Parse(input.DepartmentID); err != nil {
		return User{}, apperror.ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), 12)
	if err != nil {
		return User{}, fmt.Errorf("hash new password: %w", err)
	}
	id := uuid.NewString()
	err = s.manage(ctx, actor, requestID, "iam.user.create", id, func(q *dbgen.Queries, auth *authorization.Service, scope authorization.Scope) error {
		if !scope.Contains(input.DepartmentID) {
			return apperror.ErrForbidden
		}
		if _, err := q.FindManagedDepartment(ctx, input.DepartmentID); err != nil {
			return err
		}
		if err := checkUserPlacement(ctx, q, auth, actor, id, input.DepartmentID); err != nil {
			return err
		}
		if err := q.InsertUser(ctx, dbgen.InsertUserParams{ID: id, Username: input.Username, DisplayName: input.DisplayName, DepartmentID: input.DepartmentID, PasswordHash: string(hash)}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return User{}, classifyWrite(err)
	}
	return User{ID: id, Username: input.Username, DisplayName: input.DisplayName, DepartmentID: input.DepartmentID}, nil
}

func (s *Service) require(ctx context.Context, actor, action string) (authorization.Scope, error) {
	scope, err := s.authorization.ScopeFor(ctx, actor, action)
	if err != nil {
		return scope, err
	}
	if !scope.All && len(scope.DepartmentIDs) == 0 {
		return scope, apperror.ErrForbidden
	}
	return scope, nil
}

func (s *Service) withinTx(ctx context.Context, fn func(*dbgen.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.queries.WithTx(tx)) })
}

func tokenHash(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}
func randomToken() string {
	var buf [32]byte
	_, err := rand.Read(buf[:])
	if err != nil {
		panic("cryptographic random source unavailable")
	}
	return hex.EncodeToString(buf[:])
}
func classifyWrite(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrNotFound
	}
	if errors.Is(err, apperror.ErrInvalid) || errors.Is(err, apperror.ErrConflict) || errors.Is(err, apperror.ErrForbidden) || errors.Is(err, apperror.ErrProtected) {
		return err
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
	return fmt.Errorf("persist identity change: %w", err)
}
