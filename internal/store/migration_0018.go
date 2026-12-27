package store

import "context"

// migrationMemorySubject records which person a group memory is about. Old
// rows keep an empty subject and are still shown as anonymous group memory;
// new facts carry the speaker's openid so injection can attribute them.
func (s *Store) migrationMemorySubject(ctx context.Context) error {
	have, err := s.tableColumns(ctx, "memories")
	if err != nil {
		return err
	}
	if have["subject_openid"] {
		return nil
	}
	_, err = s.execContext(ctx, "ALTER TABLE memories ADD COLUMN subject_openid TEXT NOT NULL DEFAULT ''")
	return err
}
