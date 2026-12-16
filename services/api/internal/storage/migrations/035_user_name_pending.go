package migrations

import "gorm.io/gorm"

// migration035Up adds name_pending: an account linked to Google by its email while the email was
// not verified has to choose its name, since whoever registered the email chose the one it has
// (ACC-16). Every account at the deploy starts without it, also those already linked (DEC-41): it
// cannot be known whether their email was verified before the link.
func migration035Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS name_pending BOOLEAN NOT NULL DEFAULT FALSE`,
		`COMMENT ON COLUMN users.name_pending IS 'nombre por elegir (ACC-16)'`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration035Down(db *gorm.DB) error {
	return db.Exec(`ALTER TABLE users DROP COLUMN IF EXISTS name_pending`).Error
}
