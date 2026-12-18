package migrations

import "gorm.io/gorm"

// Migration 038 adds private events (#156): an event is public or private, chosen when it is
// created; a private one has an invitation code and a list of invited emails (EVE-01, EVE-16,
// EVE-18). Every existing event stays public, without a code (156-AC-01).
//
//   - events.visibility is public or private, public by default; it never changes (DEC-55);
//   - a private event has an invitation code and a public one does not (CHECK);
//   - event_invitations holds one row per invited email and event, in lower case; a removed one is
//     marked, never deleted, so the same email is never notified twice (NOT-13, DEC-57). Only a
//     private event has invitations (trigger).
func migration038Up(db *gorm.DB) error {
	statements := []string{
		`DO $$ BEGIN
			CREATE TYPE event_visibility AS ENUM ('public', 'private');
		EXCEPTION WHEN duplicate_object THEN NULL; END $$`,

		`ALTER TABLE events ADD COLUMN IF NOT EXISTS visibility event_visibility NOT NULL DEFAULT 'public'`,
		`ALTER TABLE events ADD COLUMN IF NOT EXISTS invitation_code varchar(64)`,
		`DO $$ BEGIN
			ALTER TABLE events ADD CONSTRAINT uq_events_invitation_code UNIQUE (invitation_code);
		EXCEPTION WHEN duplicate_object OR duplicate_table THEN NULL; END $$`,
		`DO $$ BEGIN
			ALTER TABLE events ADD CONSTRAINT chk_events_invitation_code_private
				CHECK ((visibility = 'private') = (invitation_code IS NOT NULL));
		EXCEPTION WHEN duplicate_object THEN NULL; END $$`,
		`COMMENT ON COLUMN events.visibility IS 'visibilidad: public o private; se fija al crear (DEC-55)'`,
		`COMMENT ON COLUMN events.invitation_code IS 'código de invitación (solo privados, DEC-T16)'`,

		`CREATE TABLE IF NOT EXISTS event_invitations (
			id uuid PRIMARY KEY DEFAULT uuid_generate_v4(),
			event_id uuid NOT NULL REFERENCES events(id) ON DELETE CASCADE,
			email varchar(255) NOT NULL,
			invited_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
			notified_at timestamptz,
			removed_at timestamptz,
			CONSTRAINT uq_event_invitations_event_email UNIQUE (event_id, email),
			CONSTRAINT chk_event_invitations_email_lower CHECK (email = lower(email))
		)`,
		`COMMENT ON TABLE event_invitations IS 'Entidad: Invitación. Emails invitados a un evento privado (EVE-18)'`,

		`CREATE OR REPLACE FUNCTION validate_event_invitation()
        RETURNS TRIGGER AS $$
        BEGIN
            IF NOT EXISTS (SELECT 1 FROM events WHERE id = NEW.event_id AND visibility = 'private') THEN
                RAISE EXCEPTION 'Only a private event has invitations';
            END IF;
            RETURN NEW;
        END;
        $$ LANGUAGE plpgsql`,
		`DROP TRIGGER IF EXISTS trg_validate_event_invitation ON event_invitations`,
		`CREATE TRIGGER trg_validate_event_invitation
			BEFORE INSERT ON event_invitations
			FOR EACH ROW EXECUTE FUNCTION validate_event_invitation()`,
	}
	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration038Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS event_invitations`,
		`DROP FUNCTION IF EXISTS validate_event_invitation()`,
		`ALTER TABLE events DROP CONSTRAINT IF EXISTS chk_events_invitation_code_private`,
		`ALTER TABLE events DROP CONSTRAINT IF EXISTS uq_events_invitation_code`,
		`ALTER TABLE events DROP COLUMN IF EXISTS invitation_code`,
		`ALTER TABLE events DROP COLUMN IF EXISTS visibility`,
		`DROP TYPE IF EXISTS event_visibility`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
