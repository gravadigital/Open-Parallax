package migrations

import (
	"context"
	"fmt"

	"github.com/charmbracelet/log"
	"github.com/gravadigital/openparallax/api/internal/logger"
	"gorm.io/gorm"
)

// Migration represents a database migration
type Migration struct {
	ID   string
	Name string
	Up   func(*gorm.DB) error
	// UpRemovingFiles is set instead of Up by a migration that deletes records with a stored file:
	// it returns their storage keys, and the files are deleted once the migration commits.
	UpRemovingFiles func(*gorm.DB) ([]string, error)
	Down            func(*gorm.DB) error
}

// FileRemover deletes stored files; storage.FileStorage satisfies it.
type FileRemover interface {
	Delete(ctx context.Context, key string) error
}

// GetMigrations returns all available migrations in order
func GetMigrations() []Migration {
	return []Migration{
		{
			ID:   "001",
			Name: "create_extensions_and_types",
			Up:   migration001Up,
			Down: migration001Down,
		},
		{
			ID:   "002",
			Name: "create_core_tables",
			Up:   migration002Up,
			Down: migration002Down,
		},
		{
			ID:   "003",
			Name: "create_indexes",
			Up:   migration003Up,
			Down: migration003Down,
		},
		{
			ID:   "004",
			Name: "create_constraints_and_triggers",
			Up:   migration004Up,
			Down: migration004Down,
		},
		{
			ID:   "005",
			Name: "create_views_and_functions",
			Up:   migration005Up,
			Down: migration005Down,
		},
		{
			ID:   "006",
			Name: "insert_sample_data", // no-op since 026; the name stays as recorded in schema_migrations
			Up:   migration006Up,
			Down: migration006Down,
		},
		{
			ID:   "007",
			Name: "add_organizer_to_events",
			Up:   migration007Up,
			Down: migration007Down,
		},
		{
			ID:   "008",
			Name: "fix_assignment_constraints",
			Up:   migration008Up,
			Down: migration008Down,
		},
		{
			ID:   "009",
			Name: "fix_attachment_ids_type",
			Up:   migration009Up,
			Down: migration009Down,
		},
		{
			ID:   "010",
			Name: "event_participant_roles_and_shareable_links",
			Up:   migration010Up,
			Down: migration010Down,
		},
		{
			ID:   "011",
			Name: "shareable_link_constraints",
			Up:   migration011Up,
			Down: migration011Down,
		},
		{
			ID:   "012",
			Name: "unify_participation_stages",
			Up:   migration012Up,
			Down: migration012Down,
		},
		{
			ID:   "013",
			Name: "add_max_participants_to_events",
			Up:   migration013Up,
			Down: migration013Down,
		},
		{
			ID:   "014",
			Name: "add_estimated_end_dates_to_events",
			Up:   migration014Up,
			Down: migration014Down,
		},
		{
			ID:   "015",
			Name: "add_password_hash_to_users",
			Up:   migration015Up,
			Down: migration015Down,
		},
		{
			ID:   "016",
			Name: "add_vote_drafts",
			Up:   migration016Up,
			Down: migration016Down,
		},
		{
			ID:   "017",
			Name: "add_google_oauth_support",
			Up:   migration017Up,
			Down: migration017Down,
		},
		{
			ID:   "018",
			Name: "add_is_cancelled_to_events",
			Up:   migration018Up,
			Down: migration018Down,
		},
		{
			ID:   "019",
			Name: "add_password_reset_to_users",
			Up:   migration019Up,
			Down: migration019Down,
		},
		{
			ID:   "020",
			Name: "add_is_paused_to_events",
			Up:   migration020Up,
			Down: migration020Down,
		},
		{
			ID:   "021",
			Name: "add_description_to_attachments",
			Up:   migration021Up,
			Down: migration021Down,
		},
		{
			ID:   "022",
			Name: "fix_uuid_comparison_in_triggers",
			Up:   migration022Up,
			Down: migration022Down,
		},
		{
			ID:   "023",
			Name: "relax_voting_results_vote_count",
			Up:   migration023Up,
			Down: migration023Down,
		},
		{
			ID:   "024",
			Name: "add_notifications",
			Up:   migration024Up,
			Down: migration024Down,
		},
		{
			ID:   "025",
			Name: "add_cover_color_and_start_date_trigger",
			Up:   migration025Up,
			Down: migration025Down,
		},
		{
			ID:   "026",
			Name: "remove_sample_data",
			Up:   migration026Up,
			Down: migration026Down,
		},
		{
			ID:   "027",
			Name: "unique_vote_per_assignment_attachment",
			Up:   migration027Up,
			Down: migration027Down,
		},
		{
			ID:   "028",
			Name: "non_evaluator_sanction",
			Up:   migration028Up,
			Down: migration028Down,
		},
		{
			ID:              "029",
			Name:            "unique_attachment_per_participant",
			UpRemovingFiles: migration029Up,
			Down:            migration029Down,
		},
		{
			ID:   "030",
			Name: "email_verification_and_session_validity",
			Up:   migration030Up,
			Down: migration030Down,
		},
		{
			ID:   "031",
			Name: "remove_global_organizer_role",
			Up:   migration031Up,
			Down: migration031Down,
		},
		{
			ID:   "032",
			Name: "hash_password_reset_token",
			Up:   migration032Up,
			Down: migration032Down,
		},
		{
			ID:   "033",
			Name: "password_reset_requested_at",
			Up:   migration033Up,
			Down: migration033Down,
		},
		{
			ID:   "034",
			Name: "calibrate_voting_parameters",
			Up:   migration034Up,
			Down: migration034Down,
		},
		{
			ID:   "035",
			Name: "user_name_pending",
			Up:   migration035Up,
			Down: migration035Down,
		},
		{
			ID:   "036",
			Name: "user_link_removed_password",
			Up:   migration036Up,
			Down: migration036Down,
		},
		{
			ID:   "037",
			Name: "conflict_declarations",
			Up:   migration037Up,
			Down: migration037Down,
		},
		{
			ID:   "038",
			Name: "private_events",
			Up:   migration038Up,
			Down: migration038Down,
		},
		{
			ID:   "039",
			Name: "quality_level",
			Up:   migration039Up,
			Down: migration039Down,
		},
		{
			ID:   "040",
			Name: "event_category",
			Up:   migration040Up,
			Down: migration040Down,
		},
	}
}

// RunMigrations executes all pending migrations. files deletes the stored files of the records a
// migration removes; with nil, or when a deletion fails, the file is logged and the run goes on
// (DEC-10).
func RunMigrations(db *gorm.DB, files FileRemover) error {
	log := logger.Migration()

	if err := createMigrationsTable(db); err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	migrations := GetMigrations()

	for _, migration := range migrations {
		if hasBeenRun(db, migration.ID) {
			log.Debug("Migration already applied, skipping", "id", migration.ID, "name", migration.Name)
			continue
		}

		log.Info("Running migration", "id", migration.ID, "name", migration.Name)

		if err := applyMigration(db, migration, files, log); err != nil {
			return err
		}

		log.Info("Successfully applied migration", "id", migration.ID)
	}

	log.Info("All migrations completed successfully")
	return nil
}

// applyMigration runs one migration and records it in a transaction, then deletes the files of
// the records it removed. A file that cannot be deleted is logged and does not fail the migration.
func applyMigration(db *gorm.DB, migration Migration, files FileRemover, log *log.Logger) error {
	var removedFiles []string
	err := db.Transaction(func(tx *gorm.DB) error {
		if migration.UpRemovingFiles != nil {
			keys, err := migration.UpRemovingFiles(tx)
			if err != nil {
				return fmt.Errorf("failed to run migration %s: %w", migration.ID, err)
			}
			removedFiles = keys
		} else if err := migration.Up(tx); err != nil {
			return fmt.Errorf("failed to run migration %s: %w", migration.ID, err)
		}

		return recordMigration(tx, migration.ID, migration.Name)
	})
	if err != nil {
		return err
	}

	for _, key := range removedFiles {
		if files == nil {
			log.Error("file of a removed record not deleted: no file storage configured", "migration", migration.ID, "key", key)
			continue
		}
		if err := files.Delete(context.Background(), key); err != nil {
			log.Error("file of a removed record could not be deleted", "migration", migration.ID, "key", key, "error", err)
			continue
		}
		log.Info("deleted the file of a removed record", "migration", migration.ID, "key", key)
	}
	return nil
}

// createMigrationsTable creates the migrations tracking table
func createMigrationsTable(db *gorm.DB) error {
	return db.Exec(`
        CREATE TABLE IF NOT EXISTS schema_migrations (
            id VARCHAR(10) PRIMARY KEY,
            name VARCHAR(255) NOT NULL,
            applied_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
        )
    `).Error
}

// hasBeenRun checks if a migration has already been applied
func hasBeenRun(db *gorm.DB, migrationID string) bool {
	var count int64
	db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE id = ?", migrationID).Scan(&count)
	return count > 0
}

// recordMigration records that a migration has been applied
func recordMigration(db *gorm.DB, migrationID, name string) error {
	return db.Exec("INSERT INTO schema_migrations (id, name) VALUES (?, ?)", migrationID, name).Error
}

// RollbackMigration rolls back the last applied migration
func RollbackMigration(db *gorm.DB) error {
	log := logger.Migration()

	var lastMigration struct {
		ID   string
		Name string
	}

	err := db.Raw(`
        SELECT id, name FROM schema_migrations 
        ORDER BY applied_at DESC 
        LIMIT 1
    `).Scan(&lastMigration).Error
	if err != nil {
		return fmt.Errorf("failed to get last migration: %w", err)
	}

	if lastMigration.ID == "" {
		return fmt.Errorf("no migrations to rollback")
	}

	migrations := GetMigrations()
	var targetMigration *Migration

	for _, migration := range migrations {
		if migration.ID == lastMigration.ID {
			targetMigration = &migration
			break
		}
	}

	if targetMigration == nil {
		return fmt.Errorf("migration %s not found", lastMigration.ID)
	}

	log.Info("Rolling back migration", "id", targetMigration.ID, "name", targetMigration.Name)

	err = db.Transaction(func(tx *gorm.DB) error {
		if err = targetMigration.Down(tx); err != nil {
			return fmt.Errorf("failed to rollback migration %s: %w", targetMigration.ID, err)
		}

		return tx.Exec("DELETE FROM schema_migrations WHERE id = ?", targetMigration.ID).Error
	})
	if err != nil {
		return err
	}

	log.Info("Successfully rolled back migration", "id", targetMigration.ID)
	return nil
}
