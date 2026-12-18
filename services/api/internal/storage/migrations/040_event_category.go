package migrations

import "gorm.io/gorm"

// eventCategories is the closed list of events.category. It repeats event.Categories(): the
// CHECK is the second barrier behind the validation in Go.
const eventCategories = `'science','technology','health','education','arts',` +
	`'environment','business','society','engineering','other'`

// Migration 040 adds the category of an event (#782, DEC-64). Every existing event gets the
// default, 'other' (782-AC-01); the cover color does not change.
func migration040Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE events ADD COLUMN IF NOT EXISTS category VARCHAR(32) NOT NULL DEFAULT 'other'`,
		`COMMENT ON COLUMN events.category IS 'categoría del evento (DEC-64)'`,
		`ALTER TABLE events DROP CONSTRAINT IF EXISTS valid_category`,
		`ALTER TABLE events ADD CONSTRAINT valid_category CHECK (category IN (` + eventCategories + `))`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration040Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE events DROP CONSTRAINT IF EXISTS valid_category`,
		`ALTER TABLE events DROP COLUMN IF EXISTS category`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
