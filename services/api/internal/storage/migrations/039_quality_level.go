package migrations

import "gorm.io/gorm"

// Migration 039 adds the quality level of a voting configuration (#779): the author picks how
// demanding the event is with its evaluators (flexible, balanced or strict) instead of the two
// quality thresholds, and the configuration keeps the level with the thresholds it had in the
// deploy when the voting opened (DEC-61, DEC-63).
//
// The configurations with 0.70 and 0.45, the thresholds of the balanced level, become balanced;
// the rest (those opened before #655 with 0.60 and 0.30, for instance) stay without a level and
// keep their thresholds. No stored result changes (779-AC-01). valid_quality_thresholds stays.
func migration039Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`DO $$ BEGIN
			CREATE TYPE quality_level AS ENUM ('flexible', 'balanced', 'strict');
		EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
		`ALTER TABLE voting_configurations ADD COLUMN IF NOT EXISTS quality_level quality_level`,
		`COMMENT ON COLUMN voting_configurations.quality_level IS 'exigencia con los evaluadores; nula solo en configuraciones anteriores a #779 que no tenían 0,70 y 0,45'`,
		`UPDATE voting_configurations SET quality_level = 'balanced'
		  WHERE quality_level IS NULL AND quality_good_threshold = 0.70 AND quality_bad_threshold = 0.45`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration039Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE voting_configurations DROP COLUMN IF EXISTS quality_level`,
		`DROP TYPE IF EXISTS quality_level`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
