package migrations

import "gorm.io/gorm"

// migration030Up adds the verification of the email (ACC-13, DEC-16) and the moment from which the
// sessions of an account are valid (INV-15, GAR-20).
//
// Accounts with a Google identity are verified at the moment of the deploy: Google already proved
// their email. Every other account stays unverified, and sessions_valid_from stays empty everywhere,
// so no open session stops being valid (DEC-17, 639-AC-01). Registrations are not touched (639-AC-02).
func migration030Up(db *gorm.DB) error {
	if err := db.Exec(`
		ALTER TABLE users
		ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMP WITH TIME ZONE,
		ADD COLUMN IF NOT EXISTS email_verification_token_hash VARCHAR(64) UNIQUE,
		ADD COLUMN IF NOT EXISTS email_verification_expires_at TIMESTAMP WITH TIME ZONE,
		ADD COLUMN IF NOT EXISTS email_verification_sent_at TIMESTAMP WITH TIME ZONE,
		ADD COLUMN IF NOT EXISTS sessions_valid_from TIMESTAMP WITH TIME ZONE
	`).Error; err != nil {
		return err
	}
	return db.Exec(`UPDATE users SET email_verified_at = NOW() WHERE google_id IS NOT NULL AND email_verified_at IS NULL`).Error
}

func migration030Down(db *gorm.DB) error {
	return db.Exec(`
		ALTER TABLE users
		DROP COLUMN IF EXISTS email_verified_at,
		DROP COLUMN IF EXISTS email_verification_token_hash,
		DROP COLUMN IF EXISTS email_verification_expires_at,
		DROP COLUMN IF EXISTS email_verification_sent_at,
		DROP COLUMN IF EXISTS sessions_valid_from
	`).Error
}
