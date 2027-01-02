package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrComplianceTargetRequired means an export/delete request identified no
// group, member, user or conversation.
var ErrComplianceTargetRequired = errors.New("compliance: group_openid, member_openid, user_openid or conversation_id is required")

// --- standard retention (time-based) ---

func (s *Store) PruneRecordsBefore(ctx context.Context, before string) (int64, error) {
	res, err := s.execContext(ctx, "DELETE FROM records WHERE created_at < ?", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PruneToolCallsBefore(ctx context.Context, before string) (int64, error) {
	res, err := s.execContext(ctx, "DELETE FROM tool_calls WHERE created_at < ?", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PruneAdminAuditBefore(ctx context.Context, before string) (int64, error) {
	res, err := s.execContext(ctx, "DELETE FROM admin_audit_logs WHERE created_at < ?", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PruneJoinDecisionsBefore(ctx context.Context, before string) (int64, error) {
	res, err := s.execContext(ctx, "DELETE FROM join_decisions WHERE created_at < ?", before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// --- compliance export / delete ---

// ComplianceTarget identifies the data subject(s). At least one field is set.
type ComplianceTarget struct {
	GroupOpenID    string `json:"group_openid,omitempty"`
	MemberOpenID   string `json:"member_openid,omitempty"`
	UserOpenID     string `json:"user_openid,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
}

func (t ComplianceTarget) normalized() ComplianceTarget {
	t.GroupOpenID = strings.TrimSpace(t.GroupOpenID)
	t.MemberOpenID = strings.TrimSpace(t.MemberOpenID)
	t.UserOpenID = strings.TrimSpace(t.UserOpenID)
	t.ConversationID = strings.TrimSpace(t.ConversationID)
	return t
}

func (t ComplianceTarget) valid() bool {
	return t.GroupOpenID != "" || t.MemberOpenID != "" || t.UserOpenID != "" || t.ConversationID != ""
}

func sqlMarks(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func (s *Store) queryRowsMaps(ctx context.Context, query string, args ...any) ([]map[string]any, error) {
	rows, err := s.queryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0)
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

type complianceScope struct {
	target  ComplianceTarget
	convIDs []string
	group   string
	members []string
	user    string
}

func (s *Store) complianceScope(ctx context.Context, target ComplianceTarget) (*complianceScope, error) {
	target = target.normalized()
	if !target.valid() {
		return nil, ErrComplianceTargetRequired
	}
	where := []string{"1=1"}
	var args []any
	if target.ConversationID != "" {
		where = append(where, "id = ?")
		args = append(args, target.ConversationID)
	} else {
		if target.GroupOpenID != "" {
			where = append(where, "group_openid = ?")
			args = append(args, target.GroupOpenID)
		}
		if target.MemberOpenID != "" {
			where = append(where, "member_openid = ?")
			args = append(args, target.MemberOpenID)
		}
		if target.UserOpenID != "" && target.MemberOpenID == "" {
			where = append(where, "member_openid = ?")
			args = append(args, target.UserOpenID)
		}
	}
	rows, err := s.queryRowsMaps(ctx, "SELECT id, group_openid, member_openid FROM conversations WHERE "+strings.Join(where, " AND ")+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	scope := &complianceScope{target: target, group: target.GroupOpenID, user: target.UserOpenID}
	seenMember := map[string]bool{}
	addMember := func(v string) {
		v = strings.TrimSpace(v)
		if v != "" && !seenMember[v] {
			seenMember[v] = true
			scope.members = append(scope.members, v)
		}
	}
	if target.MemberOpenID != "" {
		addMember(target.MemberOpenID)
	}
	if target.UserOpenID != "" {
		addMember(target.UserOpenID)
	}
	for _, row := range rows {
		if id, ok := row["id"].(string); ok {
			scope.convIDs = append(scope.convIDs, id)
		}
		if scope.group == "" {
			if g, ok := row["group_openid"].(string); ok && g != "" {
				scope.group = g
			}
		}
		if m, ok := row["member_openid"].(string); ok {
			// Only derive members for a conversation-scoped export; a group
			// export should not turn into "every member in the group".
			if target.ConversationID != "" || target.MemberOpenID != "" || target.UserOpenID != "" {
				addMember(m)
			}
		}
	}
	return scope, nil
}

func conversationCondition(ids []string, withGroupMember bool, group string, members []string) (string, []any) {
	var parts []string
	var args []any
	if len(ids) > 0 {
		parts = append(parts, "conversation_id IN ("+sqlMarks(len(ids))+")")
		for _, id := range ids {
			args = append(args, id)
		}
	}
	if withGroupMember {
		if group != "" && len(members) == 0 {
			parts = append(parts, "group_openid = ?")
			args = append(args, group)
		}
		if len(members) > 0 {
			parts = append(parts, "member_openid IN ("+sqlMarks(len(members))+")")
			for _, m := range members {
				args = append(args, m)
			}
		}
	}
	if len(parts) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

func memberCondition(col string, members []string) (string, []any) {
	if len(members) == 0 {
		return "1=0", nil
	}
	args := make([]any, 0, len(members))
	for _, m := range members {
		args = append(args, m)
	}
	return col + " IN (" + sqlMarks(len(members)) + ")", args
}

// ExportComplianceData returns every stored row related to the target. Media
// blobs are referenced by id; the admin /api/media/{id} endpoint can download
// them if needed.
func (s *Store) ExportComplianceData(ctx context.Context, target ComplianceTarget) (map[string]any, error) {
	scope, err := s.complianceScope(ctx, target)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"target":      scope.target,
		"exported_at": nowRFC3339(),
	}
	convs := []map[string]any{}
	if len(scope.convIDs) > 0 {
		rows, err := s.queryRowsMaps(ctx, "SELECT * FROM conversations WHERE id IN ("+sqlMarks(len(scope.convIDs))+") ORDER BY id", stringArgs(scope.convIDs)...)
		if err != nil {
			return nil, err
		}
		convs = rows
	}
	out["conversations"] = convs

	convTable := func(table string, withGroupMember bool) error {
		clause, args := conversationCondition(scope.convIDs, withGroupMember, scope.group, scope.members)
		rows, err := s.queryRowsMaps(ctx, "SELECT * FROM "+table+" WHERE "+clause+" ORDER BY 1", args...)
		if err != nil {
			return fmt.Errorf("export %s: %w", table, err)
		}
		out[table] = rows
		return nil
	}
	for _, table := range []string{"messages", "records", "tool_calls", "scheduled_tasks", "commitments", "human_status", "affect_states", "affect_events", "affect_history", "join_decisions", "conversation_summaries"} {
		withGM := table == "records" || table == "tool_calls" || table == "scheduled_tasks" || table == "commitments" || table == "human_status"
		if err := convTable(table, withGM); err != nil {
			return nil, err
		}
	}
	// memories are not keyed by conversation; match the group/member scope.
	memParts := []string{}
	memArgs := []any{}
	if scope.group != "" && len(scope.members) == 0 {
		memParts = append(memParts, "group_openid = ?")
		memArgs = append(memArgs, scope.group)
	}
	if mc, ma := memberCondition("member_openid", scope.members); mc != "1=0" {
		memParts = append(memParts, mc)
		memArgs = append(memArgs, ma...)
	}
	memWhere := "1=0"
	if len(memParts) > 0 {
		memWhere = "(" + strings.Join(memParts, " OR ") + ")"
	}
	mems, err := s.queryRowsMaps(ctx, "SELECT * FROM memories WHERE "+memWhere+" ORDER BY id", memArgs...)
	if err != nil {
		return nil, err
	}
	out["memories"] = mems
	if scope.group != "" && len(scope.members) == 0 {
		for _, table := range []string{"expressions", "join_topics"} {
			rows, err := s.queryRowsMaps(ctx, "SELECT * FROM "+table+" WHERE group_openid = ? ORDER BY 1", scope.group)
			if err != nil {
				return nil, err
			}
			out[table] = rows
		}
	} else {
		out["expressions"] = []map[string]any{}
		out["join_topics"] = []map[string]any{}
	}
	// identities by openid; identity_names by identity_key.
	idParts := []string{}
	idArgs := []any{}
	if mc, ma := memberCondition("member_openid", scope.members); mc != "1=0" {
		idParts = append(idParts, mc)
		idArgs = append(idArgs, ma...)
	}
	if mc, ma := memberCondition("user_openid", scope.members); mc != "1=0" {
		idParts = append(idParts, mc)
		idArgs = append(idArgs, ma...)
	}
	if len(idParts) > 0 {
		ids, err := s.queryRowsMaps(ctx, "SELECT * FROM identities WHERE ("+strings.Join(idParts, " OR ")+") ORDER BY identity_key", idArgs...)
		if err != nil {
			return nil, err
		}
		out["identities"] = ids
		keys := make([]string, 0, len(ids))
		for _, row := range ids {
			if k, ok := row["identity_key"].(string); ok {
				keys = append(keys, k)
			}
		}
		names := []map[string]any{}
		if len(keys) > 0 {
			rows, err := s.queryRowsMaps(ctx, "SELECT * FROM identity_names WHERE identity_key IN ("+sqlMarks(len(keys))+") ORDER BY identity_key, name", stringArgs(keys)...)
			if err != nil {
				return nil, err
			}
			names = rows
		}
		out["identities"] = ids
		out["identity_names"] = names
	} else {
		out["identities"] = []map[string]any{}
		out["identity_names"] = []map[string]any{}
	}
	return out, nil
}

func stringArgs(items []string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

func attachmentMediaIDs(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var atts []struct {
		MediaID string `json:"media_id"`
	}
	if err := json.Unmarshal([]byte(raw), &atts); err != nil {
		return nil
	}
	out := make([]string, 0, len(atts))
	for _, a := range atts {
		if a.MediaID != "" {
			out = append(out, a.MediaID)
		}
	}
	return out
}

// DeleteComplianceData removes all stored rows related to the target and
// returns per-table affected counts. Audit logs are intentionally retained.
func (s *Store) DeleteComplianceData(ctx context.Context, target ComplianceTarget) (map[string]int64, error) {
	scope, err := s.complianceScope(ctx, target)
	if err != nil {
		return nil, err
	}
	if len(scope.convIDs) == 0 && scope.group == "" && len(scope.members) == 0 {
		return map[string]int64{}, nil
	}
	// Collect media ids referenced by the messages we are about to delete.
	mediaIDs := map[string]bool{}
	if len(scope.convIDs) > 0 {
		rows, err := s.queryRowsMaps(ctx, "SELECT attachments FROM messages WHERE conversation_id IN ("+sqlMarks(len(scope.convIDs))+")", stringArgs(scope.convIDs)...)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if raw, ok := row["attachments"].(string); ok {
				for _, id := range attachmentMediaIDs(raw) {
					mediaIDs[id] = true
				}
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	counts := map[string]int64{}
	exec := func(table, clause string, args ...any) error {
		res, err := s.txExecContext(ctx, tx, "DELETE FROM "+table+" WHERE "+clause, args...)
		if err != nil {
			return fmt.Errorf("delete %s: %w", table, err)
		}
		n, _ := res.RowsAffected()
		counts[table] += n
		return nil
	}
	for _, table := range []string{"messages", "records", "tool_calls", "scheduled_tasks", "commitments", "human_status", "affect_events", "affect_history", "affect_states", "join_decisions", "conversation_summaries"} {
		withGM := table == "records" || table == "tool_calls" || table == "scheduled_tasks" || table == "commitments" || table == "human_status"
		clause, args := conversationCondition(scope.convIDs, withGM, scope.group, scope.members)
		if err := exec(table, clause, args...); err != nil {
			return nil, err
		}
	}
	memParts := []string{}
	memArgs := []any{}
	if scope.group != "" && len(scope.members) == 0 {
		memParts = append(memParts, "group_openid = ?")
		memArgs = append(memArgs, scope.group)
	}
	if mc, ma := memberCondition("member_openid", scope.members); mc != "1=0" {
		memParts = append(memParts, mc)
		memArgs = append(memArgs, ma...)
	}
	if len(memParts) > 0 {
		if err := exec("memories", "("+strings.Join(memParts, " OR ")+")", memArgs...); err != nil {
			return nil, err
		}
	}
	if scope.group != "" && len(scope.members) == 0 {
		for _, table := range []string{"expressions", "join_topics"} {
			if err := exec(table, "group_openid = ?", scope.group); err != nil {
				return nil, err
			}
		}
	}
	// identities and their display-name history.
	idParts := []string{}
	idArgs := []any{}
	if mc, ma := memberCondition("member_openid", scope.members); mc != "1=0" {
		idParts = append(idParts, mc)
		idArgs = append(idArgs, ma...)
	}
	if mc, ma := memberCondition("user_openid", scope.members); mc != "1=0" {
		idParts = append(idParts, mc)
		idArgs = append(idArgs, ma...)
	}
	if len(idParts) > 0 {
		idRows, err := s.txQueryContext(ctx, tx, "SELECT identity_key FROM identities WHERE ("+strings.Join(idParts, " OR ")+")", idArgs...)
		if err != nil {
			return nil, err
		}
		var keys []string
		for idRows.Next() {
			var k string
			if err := idRows.Scan(&k); err != nil {
				_ = idRows.Close()
				return nil, err
			}
			keys = append(keys, k)
		}
		_ = idRows.Close()
		if len(keys) > 0 {
			if err := exec("identity_names", "identity_key IN ("+sqlMarks(len(keys))+")", stringArgs(keys)...); err != nil {
				return nil, err
			}
			if err := exec("identities", "identity_key IN ("+sqlMarks(len(keys))+")", stringArgs(keys)...); err != nil {
				return nil, err
			}
		}
	}
	if len(scope.convIDs) > 0 {
		if err := exec("conversations", "id IN ("+sqlMarks(len(scope.convIDs))+")", stringArgs(scope.convIDs)...); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	// Media blobs are cleaned by the caller after commit (the media store owns
	// that table); expose the candidate ids for diagnostics.
	if len(mediaIDs) > 0 {
		counts["media_candidates"] = int64(len(mediaIDs))
	}
	return counts, nil
}
