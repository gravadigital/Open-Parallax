package migrations

import "gorm.io/gorm"

// migration032Up stores the password reset token hashed (#651, GAR-22): the column that held the
// token in clear becomes password_reset_token_hash (the SHA-256 of the token, in hex, unique) and
// the reset links pending at the deploy stop working: they were exposed in clear and live at most
// one hour, so whoever needs one asks for another (DEC-22, 651-AC-01).
func migration032Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`UPDATE users SET password_reset_token = NULL, password_reset_expires_at = NULL WHERE password_reset_token IS NOT NULL OR password_reset_expires_at IS NOT NULL`,
		`ALTER TABLE users RENAME COLUMN password_reset_token TO password_reset_token_hash`,
		`COMMENT ON COLUMN users.password_reset_token_hash IS 'token de recuperación (hash SHA-256, GAR-22)'`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

// migration032Down puts the column name back. The links cleared by Up are not restored.
func migration032Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`UPDATE users SET password_reset_token_hash = NULL, password_reset_expires_at = NULL WHERE password_reset_token_hash IS NOT NULL OR password_reset_expires_at IS NOT NULL`,
		`ALTER TABLE users RENAME COLUMN password_reset_token_hash TO password_reset_token`,
		`COMMENT ON COLUMN users.password_reset_token IS NULL`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
