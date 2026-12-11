package migrations

import "gorm.io/gorm"

// migration033Up keeps the moment of the last recovery request that saved a link
// (password_reset_requested_at, GAR-24). Unlike the link and its expiry, it is not cleared when the
// link is used, so the link of an earlier request, saved in the background after the link of a
// later one was already used, is still refused. The links pending at the deploy get the moment of
// their request back from their expiry (1 hour after it, CRED-03).
func migration033Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS password_reset_requested_at TIMESTAMP WITH TIME ZONE`,
		`COMMENT ON COLUMN users.password_reset_requested_at IS 'último pedido de recuperación que guardó un enlace (GAR-24)'`,
		`UPDATE users SET password_reset_requested_at = password_reset_expires_at - interval '1 hour' WHERE password_reset_expires_at IS NOT NULL`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration033Down(db *gorm.DB) error {
	return db.Exec(`ALTER TABLE users DROP COLUMN IF EXISTS password_reset_requested_at`).Error
}
