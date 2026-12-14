package migrations

import "gorm.io/gorm"

// migration034Up calibrates the voting parameters (#655). The database defaults of the quality
// thresholds become the api's, 0.70 and 0.45 (DEC-37); n and the penalty lose theirs, since they
// depend on k and on n and the api always writes them (DEC-36, DEC-38).
//
// The events in voting, paused or not, take the new values where they still hold the old
// default (DEC-39): n = 3 becomes the recommended n for their k and m, k being their number of
// assignments (one per evaluator); the thresholds 0.6 and 0.3, together, become 0.7 and 0.45; a
// penalty of 10 becomes max(10, 2n) with the n that stays. m, the assignments and the events in
// results are left as they are, and nobody is notified.
//
// The diagnostic view system_validation, which the code does not read, rates m against the new
// bounds: OPTIMAL from the recommended min(8, k − 1), ACCEPTABLE from the minimum min(3, k − 1).
//
// The recommended n is k / (4·√m) rounded half away from zero (numeric round, as Go's
// math.Round), between 1 and max(1, ⌊k/10⌋), never above 10: vote.RecommendedAdjustmentMagnitude.
func migration034Up(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE voting_configurations ALTER COLUMN quality_good_threshold SET DEFAULT 0.70`,
		`ALTER TABLE voting_configurations ALTER COLUMN quality_bad_threshold SET DEFAULT 0.45`,
		`ALTER TABLE voting_configurations ALTER COLUMN adjustment_magnitude DROP DEFAULT`,
		`ALTER TABLE voting_configurations ALTER COLUMN non_evaluator_penalty DROP DEFAULT`,
		`COMMENT ON COLUMN voting_configurations.attachments_per_evaluator IS 'm: propuestas que revisa cada evaluador; al abrir, de min(3, k − 1) a min(k − 1, 50), con min(8, k − 1) recomendado (VOT-04)'`,
		`COMMENT ON COLUMN voting_configurations.quality_good_threshold IS 'umbral de buen evaluador'`,
		`COMMENT ON COLUMN voting_configurations.quality_bad_threshold IS 'umbral de mal evaluador'`,
		`COMMENT ON COLUMN voting_configurations.adjustment_magnitude IS 'n: la api siempre la escribe, calculada o elegida; de 1 a max(1, ⌊k/10⌋) (VOT-04)'`,
		`COMMENT ON COLUMN voting_configurations.non_evaluator_penalty IS 'penalización: la api siempre la escribe; max(10, 2·n) por defecto (DEC-38)'`,
		`DROP VIEW IF EXISTS system_validation`,
		systemValidationView034,
		`UPDATE voting_configurations vc
		    SET adjustment_magnitude = LEAST(
		          GREATEST(round(k.total::numeric / (4 * sqrt(vc.attachments_per_evaluator)::numeric)), 1),
		          LEAST(GREATEST(k.total / 10, 1), 10))
		   FROM events e,
		        LATERAL (SELECT count(*)::integer AS total FROM assignments a WHERE a.event_id = e.id) k
		  WHERE e.id = vc.event_id AND e.stage = 'voting'
		    AND vc.adjustment_magnitude = 3 AND vc.attachments_per_evaluator > 0`,
		`UPDATE voting_configurations vc
		    SET quality_good_threshold = 0.70, quality_bad_threshold = 0.45
		   FROM events e
		  WHERE e.id = vc.event_id AND e.stage = 'voting'
		    AND vc.quality_good_threshold = 0.60 AND vc.quality_bad_threshold = 0.30`,
		`UPDATE voting_configurations vc
		    SET non_evaluator_penalty = LEAST(GREATEST(10, 2 * vc.adjustment_magnitude), 100)
		   FROM events e
		  WHERE e.id = vc.event_id AND e.stage = 'voting'
		    AND vc.non_evaluator_penalty = 10`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

// migration034Down restores the previous database defaults; the recalibrated events keep their
// new values.
func migration034Down(db *gorm.DB) error {
	for _, stmt := range []string{
		`ALTER TABLE voting_configurations ALTER COLUMN quality_good_threshold SET DEFAULT 0.65`,
		`ALTER TABLE voting_configurations ALTER COLUMN quality_bad_threshold SET DEFAULT 0.35`,
		`ALTER TABLE voting_configurations ALTER COLUMN adjustment_magnitude SET DEFAULT 3`,
		`ALTER TABLE voting_configurations ALTER COLUMN non_evaluator_penalty SET DEFAULT 10`,
		`DROP VIEW IF EXISTS system_validation`,
		systemValidationView012,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

// systemValidationView034 rates m against the bounds of VOT-04 (DEC-35).
var systemValidationView034 = `CREATE VIEW system_validation AS
        SELECT
            e.id as event_id,
            e.name as event_name,
            e.stage as current_stage,
            vc.attachments_per_evaluator as m_parameter,
            vc.quality_good_threshold as q_good,
            vc.quality_bad_threshold as q_bad,
            vc.adjustment_magnitude as n_parameter,
            COUNT(DISTINCT ep.user_id) as n_participants,
            COUNT(DISTINCT att.id) as k_attachments,
            CASE
                WHEN vc.attachments_per_evaluator >= LEAST(8, GREATEST(COUNT(DISTINCT att.id) - 1, 0))
                THEN 'OPTIMAL'
                WHEN vc.attachments_per_evaluator >= LEAST(3, GREATEST(COUNT(DISTINCT att.id) - 1, 0))
                THEN 'ACCEPTABLE'
                ELSE 'INSUFFICIENT'
            END as mathematical_validity,
            LEAST(8, GREATEST(COUNT(DISTINCT att.id) - 1, 0))::numeric as optimal_m,
            ROUND(
                (COUNT(DISTINCT ep.user_id) * vc.attachments_per_evaluator)::DECIMAL /
                GREATEST(COUNT(DISTINCT att.id), 1), 2
            ) as coverage_ratio,
            check_coverage_constraints(e.id) as coverage_sufficient
        FROM events e
        LEFT JOIN voting_configurations vc ON e.id = vc.event_id
        LEFT JOIN event_participants ep ON e.id = ep.event_id
        LEFT JOIN attachments att ON e.id = att.event_id
        GROUP BY e.id, e.name, e.stage, vc.attachments_per_evaluator, vc.quality_good_threshold,
                 vc.quality_bad_threshold, vc.adjustment_magnitude`

// systemValidationView012 is the view as migration 012 left it, with the bound m ≥ ⌈2·log₂k⌉.
var systemValidationView012 = `CREATE VIEW system_validation AS
        SELECT
            e.id as event_id,
            e.name as event_name,
            e.stage as current_stage,
            vc.attachments_per_evaluator as m_parameter,
            vc.quality_good_threshold as q_good,
            vc.quality_bad_threshold as q_bad,
            vc.adjustment_magnitude as n_parameter,
            COUNT(DISTINCT ep.user_id) as n_participants,
            COUNT(DISTINCT att.id) as k_attachments,
            CASE
                WHEN vc.attachments_per_evaluator >= CEIL(2 * LOG(2, GREATEST(COUNT(DISTINCT att.id), 2)))
                THEN 'OPTIMAL'
                WHEN vc.attachments_per_evaluator >= CEIL(LOG(2, GREATEST(COUNT(DISTINCT att.id), 2)))
                THEN 'ACCEPTABLE'
                ELSE 'INSUFFICIENT'
            END as mathematical_validity,
            CEIL(2 * LOG(2, GREATEST(COUNT(DISTINCT att.id), 2))) as optimal_m,
            ROUND(
                (COUNT(DISTINCT ep.user_id) * vc.attachments_per_evaluator)::DECIMAL /
                GREATEST(COUNT(DISTINCT att.id), 1), 2
            ) as coverage_ratio,
            check_coverage_constraints(e.id) as coverage_sufficient
        FROM events e
        LEFT JOIN voting_configurations vc ON e.id = vc.event_id
        LEFT JOIN event_participants ep ON e.id = ep.event_id
        LEFT JOIN attachments att ON e.id = att.event_id
        GROUP BY e.id, e.name, e.stage, vc.attachments_per_evaluator, vc.quality_good_threshold,
                 vc.quality_bad_threshold, vc.adjustment_magnitude`
