package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
)

// AdminSession is one browser login session backed by a refresh token.
type AdminSession struct {
	ID             string
	RefreshHash    string
	AdminTokenHash string
	CreatedAt      string
	ExpiresAt      string
	LastUsedAt     string
	Revoked        bool
	PrincipalKind  string
	PrincipalID    string
	Username       string
}

// AdminSessionInput describes a new session row.
type AdminSessionInput struct {
	ID             string
	RefreshHash    string
	AdminTokenHash string
	CreatedAt      string
	ExpiresAt      string
	LastUsedAt     string
	PrincipalKind  string
	PrincipalID    string
	Username       string
}

func (s *Store) CreateAdminSession(ctx context.Context, in AdminSessionInput) error {
	_, err := s.execContext(ctx, `
INSERT INTO admin_sessions (id, refresh_hash, admin_token_hash, created_at, expires_at, last_used_at, revoked, principal_kind, principal_id, username)
VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		in.ID, in.RefreshHash, in.AdminTokenHash, in.CreatedAt, in.ExpiresAt, in.LastUsedAt, in.PrincipalKind, in.PrincipalID, in.Username)
	return err
}

func scanAdminSession(row interface{ Scan(...any) error }) (*AdminSession, error) {
	var (
		out                        AdminSession
		created, expires, lastUsed nullableTimeText
		revoked                    int
	)
	if err := row.Scan(&out.ID, &out.RefreshHash, &out.AdminTokenHash, &created, &expires, &lastUsed, &revoked, &out.PrincipalKind, &out.PrincipalID, &out.Username); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	out.CreatedAt = created.Value
	out.ExpiresAt = expires.Value
	out.LastUsedAt = lastUsed.Value
	out.Revoked = revoked != 0
	return &out, nil
}

func (s *Store) AdminSessionByID(ctx context.Context, id string) (*AdminSession, error) {
	return scanAdminSession(s.queryRowContext(ctx, `
SELECT id, refresh_hash, admin_token_hash, created_at, expires_at, last_used_at, revoked, principal_kind, principal_id, username
  FROM admin_sessions WHERE id = ?`, id))
}

func (s *Store) AdminSessionByRefreshHash(ctx context.Context, hash string) (*AdminSession, error) {
	return scanAdminSession(s.queryRowContext(ctx, `
SELECT id, refresh_hash, admin_token_hash, created_at, expires_at, last_used_at, revoked, principal_kind, principal_id, username
  FROM admin_sessions WHERE refresh_hash = ?`, hash))
}

// RotateAdminSession replaces the refresh hash only if the presented old hash
// still matches, so replaying an already-rotated token cannot mint a session.
func (s *Store) RotateAdminSession(ctx context.Context, id, oldHash, newHash, expiresAt, lastUsedAt string) (bool, error) {
	res, err := s.execContext(ctx, `
UPDATE admin_sessions SET refresh_hash = ?, expires_at = ?, last_used_at = ?
 WHERE id = ? AND refresh_hash = ? AND revoked = 0`,
		newHash, expiresAt, lastUsedAt, id, oldHash)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) RevokeAdminSession(ctx context.Context, id, lastUsedAt string) error {
	_, err := s.execContext(ctx,
		`UPDATE admin_sessions SET revoked = 1, last_used_at = ? WHERE id = ?`, lastUsedAt, id)
	return err
}

// PruneAdminSessions removes expired or revoked sessions; best-effort cleanup.
func (s *Store) PruneAdminSessions(ctx context.Context, before string) error {
	_, err := s.execContext(ctx, `DELETE FROM admin_sessions WHERE revoked = 1 OR expires_at < ?`, before)
	return err
}

// AdminTokenHash returns the full SHA-256 fingerprint of a secret (an admin token
// or a refresh token). It is deliberately not the short model-visible StableKey.
func AdminTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
