package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// ModelUsageInput is one completed (or failed) model call.
type ModelUsageInput struct {
	Purpose          string
	Provider         string
	Model            string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	LatencyMS        int64
	Success          bool
	Error            string
	CreatedAt        string
}

// ModelUsage is one persisted usage row.
type ModelUsage struct {
	ID               string `json:"id"`
	Purpose          string `json:"purpose"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	TotalTokens      int    `json:"total_tokens"`
	LatencyMS        int64  `json:"latency_ms"`
	Success          bool   `json:"success"`
	Error            string `json:"error,omitempty"`
	CreatedAt        string `json:"created_at"`
}

// ModelUsageSummary is the aggregate for one purpose/provider/model tuple.
type ModelUsageSummary struct {
	Purpose          string `json:"purpose"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	Calls            int64  `json:"calls"`
	Successes        int64  `json:"successes"`
	Failures         int64  `json:"failures"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	TotalTokens      int64  `json:"total_tokens"`
	LatencySumMS     int64  `json:"latency_sum_ms"`
	AvgLatencyMS     int64  `json:"avg_latency_ms"`
}

func randomUsageID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(buf)
}

func (s *Store) RecordModelUsage(ctx context.Context, in ModelUsageInput) error {
	if in.CreatedAt == "" {
		in.CreatedAt = nowRFC3339()
	}
	_, err := s.execContext(ctx, "INSERT INTO model_usage (id, purpose, provider, model, prompt_tokens, completion_tokens, total_tokens, latency_ms, success, error, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		randomUsageID(), strings.TrimSpace(in.Purpose), strings.TrimSpace(in.Provider), strings.TrimSpace(in.Model),
		in.PromptTokens, in.CompletionTokens, in.TotalTokens, in.LatencyMS, boolToInt(in.Success), truncateUsageError(in.Error), in.CreatedAt)
	return err
}

func truncateUsageError(s string) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 500 {
		return string([]rune(s)[:500])
	}
	return s
}

func (s *Store) ListModelUsage(ctx context.Context, since string, limit int) ([]ModelUsage, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	query := "SELECT id, purpose, provider, model, prompt_tokens, completion_tokens, total_tokens, latency_ms, success, error, created_at FROM model_usage"
	args := []any{}
	if strings.TrimSpace(since) != "" {
		query += " WHERE created_at >= ?"
		args = append(args, strings.TrimSpace(since))
	}
	query += " ORDER BY created_at DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.queryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelUsage{}
	for rows.Next() {
		var u ModelUsage
		var success int
		var created nullableTimeText
		if err := rows.Scan(&u.ID, &u.Purpose, &u.Provider, &u.Model, &u.PromptTokens, &u.CompletionTokens, &u.TotalTokens, &u.LatencyMS, &success, &u.Error, &created); err != nil {
			return nil, err
		}
		u.Success = success != 0
		u.CreatedAt = created.Value
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SummarizeModelUsage(ctx context.Context, since string) ([]ModelUsageSummary, error) {
	query := "SELECT purpose, provider, model, COUNT(*) AS calls, SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END) AS successes, SUM(CASE WHEN success = 0 THEN 1 ELSE 0 END) AS failures, COALESCE(SUM(prompt_tokens),0) AS prompt_tokens, COALESCE(SUM(completion_tokens),0) AS completion_tokens, COALESCE(SUM(total_tokens),0) AS total_tokens, COALESCE(SUM(latency_ms),0) AS latency_sum_ms FROM model_usage"
	args := []any{}
	if strings.TrimSpace(since) != "" {
		query += " WHERE created_at >= ?"
		args = append(args, strings.TrimSpace(since))
	}
	query += " GROUP BY purpose, provider, model ORDER BY total_tokens DESC, calls DESC"
	rows, err := s.queryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelUsageSummary{}
	for rows.Next() {
		var row ModelUsageSummary
		if err := rows.Scan(&row.Purpose, &row.Provider, &row.Model, &row.Calls, &row.Successes, &row.Failures, &row.PromptTokens, &row.CompletionTokens, &row.TotalTokens, &row.LatencySumMS); err != nil {
			return nil, err
		}
		if row.Calls > 0 {
			row.AvgLatencyMS = row.LatencySumMS / row.Calls
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
