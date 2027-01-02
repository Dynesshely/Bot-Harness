package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// AdminUser is a named administrator account (role + password hash).
type AdminUser struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Disabled     bool   `json:"disabled"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	LastLoginAt  string `json:"last_login_at"`
}

func scanAdminUser(row interface{ Scan(...any) error }) (*AdminUser, error) {
	var (
		u                        AdminUser
		created, updated, lastIn nullableTimeText
		disabled                 int
	)
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &disabled, &created, &updated, &lastIn); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.Disabled = disabled != 0
	u.CreatedAt, u.UpdatedAt, u.LastLoginAt = created.Value, updated.Value, lastIn.Value
	return &u, nil
}

const adminUserCols = `id, username, display_name, password_hash, role, disabled, created_at, updated_at, last_login_at`

func (s *Store) CreateAdminUser(ctx context.Context, u AdminUser) error {
	_, err := s.execContext(ctx, `INSERT INTO admin_users (`+adminUserCols+`) VALUES (?, ?, ?, ?, ?, ?, `+s.dialect.NullableTimeArg()+`, ?, `+s.dialect.NullableTimeArg()+`)`,
		u.ID, u.Username, u.DisplayName, u.PasswordHash, u.Role, boolInt(u.Disabled), u.CreatedAt, u.UpdatedAt, u.LastLoginAt)
	return err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Store) AdminUserByID(ctx context.Context, id string) (*AdminUser, error) {
	return scanAdminUser(s.queryRowContext(ctx, `SELECT `+adminUserCols+` FROM admin_users WHERE id = ?`, id))
}

func (s *Store) AdminUserByUsername(ctx context.Context, username string) (*AdminUser, error) {
	return scanAdminUser(s.queryRowContext(ctx, `SELECT `+adminUserCols+` FROM admin_users WHERE username = ?`, username))
}

func (s *Store) ListAdminUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.queryContext(ctx, `SELECT `+adminUserCols+` FROM admin_users ORDER BY username ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminUser
	for rows.Next() {
		u, err := scanAdminUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateAdminUser(ctx context.Context, id, displayName, role, passwordHash string, disabled bool, updatedAt string) error {
	_, err := s.execContext(ctx, `UPDATE admin_users SET display_name = ?, role = ?, password_hash = ?, disabled = ?, updated_at = ? WHERE id = ?`,
		displayName, role, passwordHash, boolInt(disabled), updatedAt, id)
	return err
}

func (s *Store) DeleteAdminUser(ctx context.Context, id string) (bool, error) {
	res, err := s.execContext(ctx, `DELETE FROM admin_users WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) CountEnabledOwners(ctx context.Context) (int, error) {
	var n int
	err := s.queryRowContext(ctx, `SELECT COUNT(*) FROM admin_users WHERE role = ? AND disabled = 0`, "owner").Scan(&n)
	return n, err
}

func (s *Store) TouchAdminUserLogin(ctx context.Context, id, at string) error {
	_, err := s.execContext(ctx, `UPDATE admin_users SET last_login_at = `+s.dialect.NullableTimeArg()+` WHERE id = ?`, at, id)
	return err
}

// AdminAPIToken is a scoped bearer token. Only its SHA-256 hash is stored.
type AdminAPIToken struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TokenHash  string `json:"-"`
	Role       string `json:"role"`
	Scopes     string `json:"scopes"`
	CreatedBy  string `json:"created_by"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at"`
	LastUsedAt string `json:"last_used_at"`
	Revoked    bool   `json:"revoked"`
}

func scanAdminAPIToken(row interface{ Scan(...any) error }) (*AdminAPIToken, error) {
	var (
		t                          AdminAPIToken
		created, expires, lastUsed nullableTimeText
		revoked                    int
	)
	if err := row.Scan(&t.ID, &t.Name, &t.TokenHash, &t.Role, &t.Scopes, &t.CreatedBy, &created, &expires, &lastUsed, &revoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t.CreatedAt, t.ExpiresAt, t.LastUsedAt = created.Value, expires.Value, lastUsed.Value
	t.Revoked = revoked != 0
	return &t, nil
}

const adminTokenCols = `id, name, token_hash, role, scopes, created_by, created_at, expires_at, last_used_at, revoked`

func (s *Store) CreateAdminAPIToken(ctx context.Context, t AdminAPIToken) error {
	_, err := s.execContext(ctx, `INSERT INTO admin_api_tokens (`+adminTokenCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, `+s.dialect.NullableTimeArg()+`, `+s.dialect.NullableTimeArg()+`, ?)`,
		t.ID, t.Name, t.TokenHash, t.Role, t.Scopes, t.CreatedBy, t.CreatedAt, t.ExpiresAt, t.LastUsedAt, boolInt(t.Revoked))
	return err
}

func (s *Store) ListAdminAPITokens(ctx context.Context) ([]AdminAPIToken, error) {
	rows, err := s.queryContext(ctx, `SELECT `+adminTokenCols+` FROM admin_api_tokens ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminAPIToken
	for rows.Next() {
		t, err := scanAdminAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) AdminAPITokenByHash(ctx context.Context, hash string) (*AdminAPIToken, error) {
	return scanAdminAPIToken(s.queryRowContext(ctx, `SELECT `+adminTokenCols+` FROM admin_api_tokens WHERE token_hash = ?`, hash))
}

func (s *Store) AdminAPITokenByID(ctx context.Context, id string) (*AdminAPIToken, error) {
	return scanAdminAPIToken(s.queryRowContext(ctx, `SELECT `+adminTokenCols+` FROM admin_api_tokens WHERE id = ?`, id))
}

func (s *Store) TouchAdminAPIToken(ctx context.Context, id, at string) error {
	_, err := s.execContext(ctx, `UPDATE admin_api_tokens SET last_used_at = `+s.dialect.NullableTimeArg()+` WHERE id = ?`, at, id)
	return err
}

func (s *Store) RevokeAdminAPIToken(ctx context.Context, id string) (bool, error) {
	res, err := s.execContext(ctx, `UPDATE admin_api_tokens SET revoked = 1 WHERE id = ? AND revoked = 0`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AdminAuditEntry is one immutable admin action record.
type AdminAuditEntry struct {
	ID        string `json:"id"`
	ActorKind string `json:"actor_kind"`
	ActorID   string `json:"actor_id"`
	ActorName string `json:"actor_name"`
	ActorRole string `json:"actor_role"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Action    string `json:"action"`
	Status    int    `json:"status"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"created_at"`
}

const adminAuditCols = `id, actor_kind, actor_id, actor_name, actor_role, method, path, action, status, ip, user_agent, detail, created_at`

func (s *Store) AddAdminAudit(ctx context.Context, e AdminAuditEntry) error {
	_, err := s.execContext(ctx, `INSERT INTO admin_audit_logs (`+adminAuditCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.ActorKind, e.ActorID, e.ActorName, e.ActorRole, e.Method, e.Path, e.Action, e.Status, e.IP, e.UserAgent, e.Detail, e.CreatedAt)
	return err
}

// AdminAuditFilter narrows audit queries. Empty/zero fields mean no filter.
type AdminAuditFilter struct {
	ActorID string
	Action  string
	Method  string
	Status  int
	From    string
	To      string
	Limit   int
	Offset  int
}

func (s *Store) ListAdminAudit(ctx context.Context, f AdminAuditFilter) ([]AdminAuditEntry, int, error) {
	where := []string{"1=1"}
	var args []any
	if strings.TrimSpace(f.ActorID) != "" {
		where = append(where, "actor_id = ?")
		args = append(args, strings.TrimSpace(f.ActorID))
	}
	if strings.TrimSpace(f.Action) != "" {
		where = append(where, "action LIKE ?")
		args = append(args, "%"+strings.TrimSpace(f.Action)+"%")
	}
	if strings.TrimSpace(f.Method) != "" {
		where = append(where, "method = ?")
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Method)))
	}
	if f.Status > 0 {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if strings.TrimSpace(f.From) != "" {
		where = append(where, "created_at >= ?")
		args = append(args, strings.TrimSpace(f.From))
	}
	if strings.TrimSpace(f.To) != "" {
		where = append(where, "created_at <= ?")
		args = append(args, strings.TrimSpace(f.To))
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.queryRowContext(ctx, `SELECT COUNT(*) FROM admin_audit_logs WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	qargs := append(append([]any{}, args...), limit, offset)
	rows, err := s.queryContext(ctx, `SELECT `+adminAuditCols+` FROM admin_audit_logs WHERE `+clause+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, qargs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []AdminAuditEntry
	for rows.Next() {
		var e AdminAuditEntry
		var created nullableTimeText
		if err := rows.Scan(&e.ID, &e.ActorKind, &e.ActorID, &e.ActorName, &e.ActorRole, &e.Method, &e.Path, &e.Action, &e.Status, &e.IP, &e.UserAgent, &e.Detail, &created); err != nil {
			return nil, 0, err
		}
		e.CreatedAt = created.Value
		out = append(out, e)
	}
	return out, total, rows.Err()
}
