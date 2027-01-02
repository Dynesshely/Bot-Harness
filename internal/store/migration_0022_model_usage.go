package store

import "context"

// migrationModelUsage adds the per-purpose/provider/model usage ledger.
func (s *Store) migrationModelUsage(ctx context.Context) error {
	timeType := "TEXT"
	if s.dialect.IsPostgres() {
		timeType = "TIMESTAMPTZ"
	}
	stmts := []string{
		"CREATE TABLE IF NOT EXISTS model_usage (" +
			"id TEXT PRIMARY KEY, " +
			"purpose TEXT NOT NULL DEFAULT '', " +
			"provider TEXT NOT NULL DEFAULT '', " +
			"model TEXT NOT NULL DEFAULT '', " +
			"prompt_tokens INTEGER NOT NULL DEFAULT 0, " +
			"completion_tokens INTEGER NOT NULL DEFAULT 0, " +
			"total_tokens INTEGER NOT NULL DEFAULT 0, " +
			"latency_ms INTEGER NOT NULL DEFAULT 0, " +
			"success INTEGER NOT NULL DEFAULT 0, " +
			"error TEXT NOT NULL DEFAULT '', " +
			"created_at " + timeType + " NOT NULL)",
		"CREATE INDEX IF NOT EXISTS idx_model_usage_created ON model_usage(created_at)",
		"CREATE INDEX IF NOT EXISTS idx_model_usage_purpose ON model_usage(purpose, created_at)",
	}
	for _, stmt := range stmts {
		if _, err := s.execContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
