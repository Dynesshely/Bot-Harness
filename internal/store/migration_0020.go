package store

import "context"

// migrationAdminSessions adds the server-side refresh session table. Access
// cookies are short-lived HMAC values; refresh cookies are opaque random tokens
// whose hashes live here so they can rotate, expire and be revoked.
func (s *Store) migrationAdminSessions(ctx context.Context) error {
	timeType := "TEXT"
	if s.dialect.IsPostgres() {
		timeType = "TIMESTAMPTZ"
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS admin_sessions (
  id               TEXT PRIMARY KEY,
  refresh_hash     TEXT NOT NULL,
  admin_token_hash TEXT NOT NULL,
  created_at       ` + timeType + ` NOT NULL,
  expires_at       ` + timeType + ` NOT NULL,
  last_used_at     ` + timeType + ` NOT NULL,
  revoked          INTEGER NOT NULL DEFAULT 0
)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_admin_sessions_refresh ON admin_sessions(refresh_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_admin_sessions_expires ON admin_sessions(expires_at)`,
	}
	for _, stmt := range stmts {
		if _, err := s.execContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
