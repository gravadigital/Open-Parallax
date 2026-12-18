package migrations

import "gorm.io/gorm"

// migration031Up removes the global role organizer (#642, DEC-21, ACC-07). Every account with it
// becomes participant, keeping everything it owns (642-AC-01), and the user_role enum is rebuilt
// without the value, so the database rejects any later write with it. PostgreSQL cannot drop a
// value from an enum: the type is replaced and the column converted.
func migration031Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`UPDATE users SET role = 'participant' WHERE role = 'organizer'`,
		`ALTER TYPE user_role RENAME TO user_role_with_organizer`,
		`CREATE TYPE user_role AS ENUM ('admin', 'participant')`,
		`ALTER TABLE users ALTER COLUMN role TYPE user_role USING role::text::user_role`,
		`DROP TYPE user_role_with_organizer`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

// migration031Down puts the value back in the enum. The accounts that had the role stay participant:
// which ones they were is not kept.
func migration031Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TYPE user_role RENAME TO user_role_without_organizer`,
		`CREATE TYPE user_role AS ENUM ('admin', 'participant', 'organizer')`,
		`ALTER TABLE users ALTER COLUMN role TYPE user_role USING role::text::user_role`,
		`DROP TYPE user_role_without_organizer`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
