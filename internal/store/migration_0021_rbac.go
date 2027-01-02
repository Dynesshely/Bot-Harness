package store

import "context"

// migrationRBAC adds admin accounts, scoped API tokens, a dedicated admin
// audit log, and principal metadata on sessions. Existing sessions keep
// principal_kind=” and are treated as the legacy bootstrap owner.
func (s *Store) migrationRBAC(ctx context.Context) error {
	timeType := "TEXT"
	if s.dialect.IsPostgres() {
		timeType = "TIMESTAMPTZ"
	}
	stmts := []string{
		`ALTER TABLE admin_sessions ADD COLUMN principal_kind TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE admin_sessions ADD COLUMN principal_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE admin_sessions ADD COLUMN username TEXT NOT NULL DEFAULT ''`,
		`CREATE TABLE IF NOT EXISTS admin_users (
  id            TEXT PRIMARY KEY,
  username      TEXT NOT NULL,
  display_name  TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL,
  disabled      INTEGER NOT NULL DEFAULT 0,
  created_at    ` + timeType + ` NOT NULL,
  updated_at    ` + timeType + ` NOT NULL,
  last_login_at ` + timeType + `
)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_users_username ON admin_users(username)`,
		`CREATE TABLE IF NOT EXISTS admin_api_tokens (
  id           TEXT PRIMARY KEY,
  name         TEXT NOT NULL,
  token_hash   TEXT NOT NULL,
  role         TEXT NOT NULL,
  scopes       TEXT NOT NULL DEFAULT '',
  created_by   TEXT NOT NULL DEFAULT '',
  created_at   ` + timeType + ` NOT NULL,
  expires_at   ` + timeType + `,
  last_used_at ` + timeType + `,
  revoked      INTEGER NOT NULL DEFAULT 0
)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_api_tokens_hash ON admin_api_tokens(token_hash)`,
		`CREATE TABLE IF NOT EXISTS admin_audit_logs (
  id         TEXT PRIMARY KEY,
  actor_kind TEXT NOT NULL DEFAULT '',
  actor_id   TEXT NOT NULL DEFAULT '',
  actor_name TEXT NOT NULL DEFAULT '',
  actor_role TEXT NOT NULL DEFAULT '',
  method     TEXT NOT NULL,
  path       TEXT NOT NULL,
  action     TEXT NOT NULL DEFAULT '',
  status     INTEGER NOT NULL DEFAULT 0,
  ip         TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  detail     TEXT NOT NULL DEFAULT '',
  created_at ` + timeType + ` NOT NULL
)`,
		`CREATE INDEX IF NOT EXISTS idx_admin_audit_created ON admin_audit_logs(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_admin_audit_actor ON admin_audit_logs(actor_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.execContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
