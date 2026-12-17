package migrations

import "gorm.io/gorm"

// migration036Up adds link_removed_password: the link with Google (ACC-04) removed the password of
// an account whose name is still to choose (ACC-16). The notice of ACC-12 goes after the name, so a
// later Google sign-in that chooses it still has to know the link removed the password. Cleared
// when the name is chosen. False in every account at the deploy.
func migration036Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS link_removed_password BOOLEAN NOT NULL DEFAULT FALSE`,
		`COMMENT ON COLUMN users.link_removed_password IS 'la vinculación con Google borró la contraseña y el nombre sigue por elegir (ACC-12, ACC-16)'`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration036Down(db *gorm.DB) error {
	return db.Exec(`ALTER TABLE users DROP COLUMN IF EXISTS link_removed_password`).Error
}
