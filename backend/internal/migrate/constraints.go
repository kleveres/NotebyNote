package migrate

import (
	"context"
	"strings"

	"gorm.io/gorm"
)

// applyConstraints доводит схему до требований ТЗ: CHECK/FK/UNIQUE-констрейнты и индексы.
//
// Каждый стейтмент выполняется в собственной транзакции, чтобы ошибка одного
// (например, «констрейнт уже существует» при повторном запуске или гонке двух
// процессов) не абортила общую транзакцию (SQLSTATE 25P02).
// Ошибки «объект уже существует» проглатываются — миграция идемпотентна.
func applyConstraints(ctx context.Context, db *gorm.DB) error {
	statements := []string{
		// users
		`ALTER TABLE users ADD CONSTRAINT users_email_lower_chk CHECK (email = lower(email))`,
		`ALTER TABLE users ADD CONSTRAINT users_role_chk CHECK (role IN ('user','moderator'))`,
		`ALTER TABLE users ADD CONSTRAINT users_strikes_chk CHECK (strikes_count >= 0)`,
		`CREATE INDEX IF NOT EXISTS users_registration_ip_idx ON users (registration_ip, created_at)`,

		// folders
		`ALTER TABLE folders ADD CONSTRAINT folders_owner_fk FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE CASCADE`,
		`CREATE UNIQUE INDEX IF NOT EXISTS folders_owner_name_uq ON folders (owner_id, lower(name))`,

		// notes
		`ALTER TABLE notes ADD CONSTRAINT notes_author_fk FOREIGN KEY (author_id) REFERENCES users(id) ON DELETE CASCADE`,
		`ALTER TABLE notes ADD CONSTRAINT notes_folder_fk FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE CASCADE`,
		`ALTER TABLE notes ADD CONSTRAINT notes_status_chk CHECK (status IN ('private','shared','blocked'))`,
		`ALTER TABLE notes ADD CONSTRAINT notes_title_chk CHECK (length(btrim(title)) > 0)`,
		`ALTER TABLE notes ADD CONSTRAINT notes_content_len_chk CHECK (char_length(content) <= 50000)`,
		`ALTER TABLE notes ADD CONSTRAINT notes_version_chk CHECK (current_version >= 1)`,
		`ALTER TABLE notes ADD CONSTRAINT notes_block_reason_chk CHECK (block_reason IS NULL OR status = 'blocked')`,
		`ALTER TABLE notes ADD CONSTRAINT notes_updated_chk CHECK (updated_at >= created_at)`,
		`CREATE INDEX IF NOT EXISTS notes_author_folder_idx ON notes (author_id, folder_id)`,
		`CREATE INDEX IF NOT EXISTS notes_moderation_queue_idx ON notes (updated_at) WHERE status = 'shared' AND is_verified = FALSE`,

		// note_versions
		`ALTER TABLE note_versions ADD CONSTRAINT note_versions_note_fk FOREIGN KEY (note_id) REFERENCES notes(id) ON DELETE CASCADE`,
		`ALTER TABLE note_versions ADD CONSTRAINT note_versions_editor_fk FOREIGN KEY (editor_id) REFERENCES users(id) ON DELETE SET NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS note_versions_note_ver_uq ON note_versions (note_id, version_number)`,

		// note_collaborators
		`ALTER TABLE note_collaborators ADD CONSTRAINT note_collab_note_fk FOREIGN KEY (note_id) REFERENCES notes(id) ON DELETE CASCADE`,
		`ALTER TABLE note_collaborators ADD CONSTRAINT note_collab_user_fk FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`,
		`ALTER TABLE note_collaborators ADD CONSTRAINT note_collab_perm_chk CHECK (permission IN ('read','edit'))`,

		// note_tags
		`ALTER TABLE note_tags ADD CONSTRAINT note_tags_note_fk FOREIGN KEY (note_id) REFERENCES notes(id) ON DELETE CASCADE`,
		`ALTER TABLE note_tags ADD CONSTRAINT note_tags_tag_fk FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE`,

		// sessions
		`ALTER TABLE sessions ADD CONSTRAINT sessions_user_fk FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE`,
	}

	tx := db.WithContext(ctx)
	for _, stmt := range statements {
		if err := tx.Exec(stmt).Error; err != nil {
			if isDuplicateObject(err) {
				continue
			}
			return err
		}
	}
	return nil
}

// isDuplicateObject определяет, что объект схемы уже существует.
func isDuplicateObject(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "already exists") ||
		strings.Contains(msg, "duplicate_object") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "multiple primary keys")
}