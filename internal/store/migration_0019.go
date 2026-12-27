package store

import (
	"context"
	"strings"

	"github.com/dynesshely/bot-harness/internal/qq"
)

// migrationIdentities adds the identity directory and its display-name history.
// identity_key is the same stable short hash the model sees as name#shortid.
func (s *Store) migrationIdentities(ctx context.Context) error {
	timeType := "TEXT"
	if s.dialect.IsPostgres() {
		timeType = "TIMESTAMPTZ"
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS identities (
  identity_key  TEXT PRIMARY KEY,
  kind          TEXT NOT NULL DEFAULT 'human',
  member_openid TEXT NOT NULL DEFAULT '',
  user_openid   TEXT NOT NULL DEFAULT '',
  is_bot        INTEGER NOT NULL DEFAULT 0,
  created_at    ` + timeType + ` NOT NULL,
  updated_at    ` + timeType + ` NOT NULL
)`,
		`CREATE TABLE IF NOT EXISTS identity_names (
  identity_key  TEXT NOT NULL,
  name          TEXT NOT NULL,
  first_seen_at ` + timeType + ` NOT NULL,
  last_seen_at  ` + timeType + ` NOT NULL,
  PRIMARY KEY (identity_key, name)
)`,
		`CREATE INDEX IF NOT EXISTS idx_identity_names_name ON identity_names(name)`,
	}
	for _, stmt := range stmts {
		if _, err := s.execContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// RecordIdentity upserts one stable identity and remembers the display name it
// used. It is best-effort: a directory failure must never lose a message.
func (s *Store) RecordIdentity(ctx context.Context, name, openID string, isBot bool) {
	openID = strings.TrimSpace(openID)
	if openID == "" {
		return
	}
	key := qq.StableKey(openID)
	kind := "human"
	if isBot {
		kind = "bot"
	}
	now := nowRFC3339()
	if _, err := s.execContext(ctx, `
INSERT INTO identities (identity_key, kind, member_openid, user_openid, is_bot, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (identity_key) DO UPDATE SET kind = excluded.kind, is_bot = excluded.is_bot, updated_at = excluded.updated_at`,
		key, kind, openID, openID, boolToInt(isBot), now, now); err != nil {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	_, _ = s.execContext(ctx, `
INSERT INTO identity_names (identity_key, name, first_seen_at, last_seen_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (identity_key, name) DO UPDATE SET last_seen_at = excluded.last_seen_at`,
		key, name, now, now)
}

// ListIdentityNames returns the recorded display names for one identity, oldest
// first. The model still reads the current message's name; this history backs
// admin/debug views and future alias hints.
func (s *Store) ListIdentityNames(ctx context.Context, identityKey string) ([]string, error) {
	rows, err := s.queryContext(ctx, `SELECT name FROM identity_names WHERE identity_key = ? ORDER BY first_seen_at ASC, name ASC`, identityKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
