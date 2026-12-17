package migrations

import "gorm.io/gorm"

// Migration 037 adds the conflicts of interest an evaluator declares with a proposal of their
// assignment (VOT-15, #657), and makes the rules of the assignment and the votes follow them in
// the database too (DEC-T01):
//
//   - an assignment has m proposals minus its conflicts declared without a replacement, none of
//     them a proposal with a declared conflict (INV-02, INV-16, GAR-02, GAR-28);
//   - a conflict is on a proposal of the assignment, before the ranking is completed and within
//     max(1, ⌊m/4⌋) per assignment; declarations are final (INV-16, GAR-28);
//   - a vote's position goes up to the size of its assignment, and its score is computed with that
//     size (INV-03, GAR-03).
//
// In a declaration the conflict row is inserted before the assignment changes, so the assignment's
// trigger already counts it.
func migration037Up(db *gorm.DB) error {
	statements := []string{
		`DO $$ BEGIN
			CREATE TYPE conflict_reason AS ENUM ('institutional', 'personal');
		EXCEPTION WHEN duplicate_object THEN NULL; END $$`,

		`CREATE TABLE IF NOT EXISTS conflict_declarations (
			id uuid PRIMARY KEY DEFAULT uuid_generate_v4(),
			event_id uuid NOT NULL REFERENCES events(id) ON DELETE CASCADE,
			assignment_id uuid NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
			participant_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			attachment_id uuid NOT NULL REFERENCES attachments(id) ON DELETE CASCADE,
			reason conflict_reason NOT NULL,
			replacement_attachment_id uuid REFERENCES attachments(id) ON DELETE CASCADE,
			declared_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
			CONSTRAINT uq_conflict_declarations_assignment_attachment UNIQUE (assignment_id, attachment_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_conflict_declarations_event ON conflict_declarations(event_id)`,
		`COMMENT ON TABLE conflict_declarations IS 'conflictos de interés que un evaluador declaró con una propuesta de su asignación (VOT-15)'`,

		`CREATE OR REPLACE FUNCTION validate_conflict_declaration()
        RETURNS TRIGGER AS $$
        DECLARE
            assignment_record RECORD;
            m INTEGER;
            declared INTEGER;
        BEGIN
            IF TG_OP = 'UPDATE' THEN
                RAISE EXCEPTION 'A conflict of interest declaration is final';
            END IF;

            SELECT * INTO assignment_record FROM assignments WHERE id = NEW.assignment_id;
            IF NOT FOUND THEN
                RAISE EXCEPTION 'Assignment % does not exist', NEW.assignment_id;
            END IF;
            IF assignment_record.event_id <> NEW.event_id OR assignment_record.participant_id <> NEW.participant_id THEN
                RAISE EXCEPTION 'The conflict does not belong to the assignment''s event and evaluator';
            END IF;
            IF assignment_record.is_completed THEN
                RAISE EXCEPTION 'A conflict of interest cannot be declared after the ranking is completed';
            END IF;
            IF NOT (NEW.attachment_id = ANY(assignment_record.attachment_ids)) THEN
                RAISE EXCEPTION 'Attachment % is not in the assignment', NEW.attachment_id;
            END IF;

            SELECT attachments_per_evaluator INTO m FROM voting_configurations WHERE event_id = NEW.event_id;
            SELECT COUNT(*) INTO declared FROM conflict_declarations WHERE assignment_id = NEW.assignment_id;
            IF declared >= GREATEST(1, COALESCE(m, 0) / 4) THEN
                RAISE EXCEPTION 'The assignment already has the most conflicts of interest allowed (%)', GREATEST(1, COALESCE(m, 0) / 4);
            END IF;

            IF NEW.replacement_attachment_id IS NOT NULL THEN
                IF NEW.replacement_attachment_id = ANY(assignment_record.attachment_ids) THEN
                    RAISE EXCEPTION 'The replacement is already in the assignment';
                END IF;
                IF NOT EXISTS (SELECT 1 FROM attachments
                               WHERE id = NEW.replacement_attachment_id AND event_id = NEW.event_id
                                 AND participant_id <> NEW.participant_id) THEN
                    RAISE EXCEPTION 'The replacement must be a proposal of the event that is not the evaluator''s own';
                END IF;
            END IF;

            RETURN NEW;
        END;
        $$ LANGUAGE plpgsql`,

		`DROP TRIGGER IF EXISTS trigger_validate_conflict_declaration ON conflict_declarations`,
		`CREATE TRIGGER trigger_validate_conflict_declaration BEFORE INSERT OR UPDATE ON conflict_declarations
			FOR EACH ROW EXECUTE FUNCTION validate_conflict_declaration()`,

		`CREATE OR REPLACE FUNCTION validate_assignment_constraints()
        RETURNS TRIGGER AS $$
        DECLARE
            config_record RECORD;
            attachment_count INTEGER;
            expected_count INTEGER;
            valid_attachments INTEGER;
            self_assignments INTEGER;
            conflicted INTEGER;
        BEGIN
            -- Get voting configuration for this event
            SELECT * INTO config_record
            FROM voting_configurations
            WHERE event_id = NEW.event_id;

            IF FOUND THEN
                -- m proposals, minus the conflicts declared without a replacement (INV-02)
                attachment_count := COALESCE(array_length(NEW.attachment_ids, 1), 0);
                SELECT config_record.attachments_per_evaluator - COUNT(*) INTO expected_count
                FROM conflict_declarations
                WHERE assignment_id = NEW.id AND replacement_attachment_id IS NULL;
                IF attachment_count != expected_count THEN
                    RAISE EXCEPTION 'Assignment must have exactly % attachments, got %',
                        expected_count, attachment_count;
                END IF;

                -- Validate all attachment IDs exist and belong to this event
                SELECT COUNT(*) INTO valid_attachments
                FROM attachments
                WHERE id = ANY(NEW.attachment_ids) AND event_id = NEW.event_id;

                IF valid_attachments != attachment_count THEN
                    RAISE EXCEPTION 'Some attachment IDs are invalid or do not belong to this event';
                END IF;

                -- Check for self-assignment (conflict of interest)
                SELECT COUNT(*) INTO self_assignments
                FROM attachments
                WHERE id = ANY(NEW.attachment_ids)
                  AND event_id = NEW.event_id
                  AND participant_id = NEW.participant_id;

                IF self_assignments > 0 THEN
                    RAISE EXCEPTION 'Participant cannot be assigned to evaluate their own proposals (conflict of interest)';
                END IF;
            END IF;

            -- Never a proposal the evaluator declared a conflict with (INV-16)
            SELECT COUNT(*) INTO conflicted
            FROM conflict_declarations
            WHERE assignment_id = NEW.id AND attachment_id = ANY(NEW.attachment_ids);
            IF conflicted > 0 THEN
                RAISE EXCEPTION 'The assignment includes a proposal with a declared conflict of interest';
            END IF;

            RETURN NEW;
        END;
        $$ LANGUAGE plpgsql`,

		`CREATE OR REPLACE FUNCTION validate_vote_constraints()
        RETURNS TRIGGER AS $$
        DECLARE
            assignment_record RECORD;
            max_rank INTEGER;
        BEGIN
            -- Get assignment for this voter in this event
            SELECT * INTO assignment_record
            FROM assignments
            WHERE event_id = NEW.event_id AND participant_id = NEW.voter_id;

            IF NOT FOUND THEN
                RAISE EXCEPTION 'Voter % has no assignment for event %', NEW.voter_id, NEW.event_id;
            END IF;

            -- Check if attachment is in the voter's assignment
            IF NOT (NEW.attachment_id = ANY(assignment_record.attachment_ids)) THEN
                RAISE EXCEPTION 'Attachment % is not assigned to voter % for evaluation',
                    NEW.attachment_id, NEW.voter_id;
            END IF;

            -- The position goes up to the size of the assignment, m or fewer after a conflict
            -- declared without a replacement (INV-03), and the Borda score uses that size
            max_rank := array_length(assignment_record.attachment_ids, 1);
            IF NEW.rank_position > max_rank THEN
                RAISE EXCEPTION 'Rank position % exceeds maximum allowed rank % for this event',
                    NEW.rank_position, max_rank;
            END IF;

            IF NEW.score IS NULL THEN
                NEW.score := (max_rank - NEW.rank_position + 1.0) * 100.0 / max_rank;
            END IF;

            RETURN NEW;
        END;
        $$ LANGUAGE plpgsql`,
	}
	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func migration037Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS conflict_declarations`,
		`DROP FUNCTION IF EXISTS validate_conflict_declaration()`,
		`DROP TYPE IF EXISTS conflict_reason`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return replaceValidationFunctions(db, "")
}
