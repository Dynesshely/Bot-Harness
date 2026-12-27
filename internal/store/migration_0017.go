package store

import "context"

// migrationMessagesIdentityContext stores the parts of a message that let the
// model and the audit trail reconstruct attribution later: the platform msg id,
// the reference index of the quoted message, the formatted quote block (with
// the quoted author's stable tag), and the mention labels of the sender.
//
// All four columns are additive text columns so old rows keep working; the
// quote text is captured at ingest because the platform only sends msg_elements
// once and historical ref_msg_idx values cannot be turned back into text.
func (s *Store) migrationMessagesIdentityContext(ctx context.Context) error {
	have, err := s.tableColumns(ctx, "messages")
	if err != nil {
		return err
	}
	columns := []struct{ name, ddl string }{
		{"msg_id", "TEXT NOT NULL DEFAULT ''"},
		{"ref_msg_idx", "TEXT NOT NULL DEFAULT ''"},
		{"quoted_text", "TEXT NOT NULL DEFAULT ''"},
		{"mentions", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, col := range columns {
		if have[col.name] {
			continue
		}
		if _, err := s.execContext(ctx, "ALTER TABLE messages ADD COLUMN "+col.name+" "+col.ddl); err != nil {
			return err
		}
	}
	return nil
}
