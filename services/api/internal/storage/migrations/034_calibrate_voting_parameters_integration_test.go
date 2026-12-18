//go:build integration
// +build integration

package migrations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type votingConfigRow struct {
	AttachmentsPerEvaluator int
	QualityGoodThreshold    float64
	QualityBadThreshold     float64
	AdjustmentMagnitude     int
	NonEvaluatorPenalty     int
}

// seedVotingEvent inserts an event in stage with k evaluators (one assignment each) and its
// voting configuration. The assignment triggers are disabled inside the test transaction: they
// check the proposals of each assignment, which the recalibration does not read.
func seedVotingEvent(t *testing.T, tx *gorm.DB, stage string, paused bool, k int, cfg votingConfigRow) uuid.UUID {
	t.Helper()
	eventID, author := uuid.New(), uuid.New()
	require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Author', ?, 'participant')`,
		author, author.String()+"@example.com").Error)
	require.NoError(t, tx.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link, is_paused)
		 VALUES (?, 'Event', 'An event to recalibrate', ?, NOW(), NOW() + INTERVAL '7 days', ?, ?, ?)`,
		eventID, author, stage, eventID.String(), paused).Error)
	require.NoError(t, tx.Exec(`ALTER TABLE assignments DISABLE TRIGGER USER`).Error)
	for i := 0; i < k; i++ {
		evaluator := uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Evaluator', ?, 'participant')`,
			evaluator, evaluator.String()+"@example.com").Error)
		require.NoError(t, tx.Exec(`INSERT INTO assignments (event_id, participant_id, attachment_ids) VALUES (?, ?, '{}')`,
			eventID, evaluator).Error)
	}
	require.NoError(t, tx.Exec(`ALTER TABLE assignments ENABLE TRIGGER USER`).Error)
	require.NoError(t, tx.Exec(
		`INSERT INTO voting_configurations (event_id, attachments_per_evaluator, min_evaluations_per_file,
		   quality_good_threshold, quality_bad_threshold, adjustment_magnitude, non_evaluator_penalty)
		 VALUES (?, ?, 3, ?, ?, ?, ?)`,
		eventID, cfg.AttachmentsPerEvaluator, cfg.QualityGoodThreshold, cfg.QualityBadThreshold,
		cfg.AdjustmentMagnitude, cfg.NonEvaluatorPenalty).Error)
	return eventID
}

func configOf(t *testing.T, tx *gorm.DB, eventID uuid.UUID) votingConfigRow {
	t.Helper()
	var row votingConfigRow
	require.NoError(t, tx.Raw(`SELECT attachments_per_evaluator, quality_good_threshold, quality_bad_threshold,
		adjustment_magnitude, non_evaluator_penalty FROM voting_configurations WHERE event_id = ?`, eventID).Scan(&row).Error)
	return row
}

func TestMigration034_RecalibratesTheEventsInVoting(t *testing.T) {
	tx := migratedTx(t)
	require.NoError(t, migration034Down(tx)) // a database from before 034

	oldDefaults := func(m int) votingConfigRow {
		return votingConfigRow{AttachmentsPerEvaluator: m, QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, NonEvaluatorPenalty: 10}
	}
	voting := seedVotingEvent(t, tx, "voting", false, 100, oldDefaults(8))
	paused := seedVotingEvent(t, tx, "voting", true, 50, oldDefaults(8))
	chosen := seedVotingEvent(t, tx, "voting", false, 100, votingConfigRow{
		AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.6, QualityBadThreshold: 0.35, AdjustmentMagnitude: 5, NonEvaluatorPenalty: 12,
	})
	chosenN := seedVotingEvent(t, tx, "voting", false, 100, votingConfigRow{
		AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.65, QualityBadThreshold: 0.3, AdjustmentMagnitude: 7, NonEvaluatorPenalty: 10,
	})
	results := seedVotingEvent(t, tx, "results", false, 100, oldDefaults(8))
	notificationsBefore := count(t, tx, `SELECT count(*) FROM notifications`)

	require.NoError(t, migration034Up(tx))

	t.Run("[655-AC-01] an event in voting with the old defaults takes the recommended n, 0.7 and 0.45, and max(10, 2n)", func(t *testing.T) {
		assert.Equal(t, votingConfigRow{AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 9, NonEvaluatorPenalty: 18},
			configOf(t, tx, voting), "k=100, m=8")
	})
	t.Run("[655-AC-01] a paused event in voting is recalibrated too", func(t *testing.T) {
		assert.Equal(t, votingConfigRow{AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 4, NonEvaluatorPenalty: 10},
			configOf(t, tx, paused), "k=50, m=8: n=4 and max(10, 8) = 10")
	})
	t.Run("[655-AC-01] values other than the old defaults stay as they were", func(t *testing.T) {
		assert.Equal(t, votingConfigRow{AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.6, QualityBadThreshold: 0.35, AdjustmentMagnitude: 5, NonEvaluatorPenalty: 12},
			configOf(t, tx, chosen), "the thresholds change only when both are 0.6 and 0.3")
	})
	t.Run("[655-AC-01] a penalty of 10 follows the n the event keeps", func(t *testing.T) {
		assert.Equal(t, votingConfigRow{AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.65, QualityBadThreshold: 0.3, AdjustmentMagnitude: 7, NonEvaluatorPenalty: 14},
			configOf(t, tx, chosenN))
	})
	t.Run("[655-AC-01] an event in results keeps its configuration", func(t *testing.T) {
		assert.Equal(t, oldDefaults(8), configOf(t, tx, results))
	})
	t.Run("[655-AC-01] m and the assignments do not change, and nobody is notified", func(t *testing.T) {
		assert.Equal(t, int64(100), count(t, tx, `SELECT count(*) FROM assignments WHERE event_id = ?`, voting))
		assert.Equal(t, int64(50), count(t, tx, `SELECT count(*) FROM assignments WHERE event_id = ?`, paused))
		assert.Equal(t, notificationsBefore, count(t, tx, `SELECT count(*) FROM notifications`))
	})
}

func TestMigration034_DefaultThresholdsMatchTheApi(t *testing.T) {
	t.Run("[655-AC-02] a configuration saved without thresholds takes 0.7 and 0.45 in the database", func(t *testing.T) {
		tx := migratedTx(t)
		eventID, author := uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Author', ?, 'participant')`,
			author, author.String()+"@example.com").Error)
		require.NoError(t, tx.Exec(
			`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
			 VALUES (?, 'Event', 'An event without thresholds', ?, NOW(), NOW() + INTERVAL '7 days', 'participation', ?)`,
			eventID, author, eventID.String()).Error)

		require.NoError(t, tx.Exec(`INSERT INTO voting_configurations (event_id, attachments_per_evaluator, adjustment_magnitude, non_evaluator_penalty)
			VALUES (?, 2, 1, 10)`, eventID).Error)

		row := configOf(t, tx, eventID)
		assert.Equal(t, 0.7, row.QualityGoodThreshold)
		assert.Equal(t, 0.45, row.QualityBadThreshold)
	})

	t.Run("[655-AC-02] n and the penalty have no default in the database: the api always writes them", func(t *testing.T) {
		tx := migratedTx(t)
		eventID, author := uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Author', ?, 'participant')`,
			author, author.String()+"@example.com").Error)
		require.NoError(t, tx.Exec(
			`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
			 VALUES (?, 'Event', 'An event without n', ?, NOW(), NOW() + INTERVAL '7 days', 'participation', ?)`,
			eventID, author, eventID.String()).Error)

		assert.Error(t, tx.Transaction(func(sp *gorm.DB) error {
			return sp.Exec(`INSERT INTO voting_configurations (event_id, attachments_per_evaluator) VALUES (?, 2)`, eventID).Error
		}))
	})
}

func TestMigration034_DiagnosticViewUsesTheNewBounds(t *testing.T) {
	t.Run("[VOT-04] system_validation rates m against min(8, k - 1) and min(3, k - 1), not 2·log₂k", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration034Down(tx)) // the view as 012 left it
		require.NoError(t, migration034Up(tx))
		eventID, author := uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Author', ?, 'participant')`,
			author, author.String()+"@example.com").Error)
		require.NoError(t, tx.Exec(
			`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
			 VALUES (?, 'Event', 'An event to diagnose', ?, NOW(), NOW() + INTERVAL '7 days', 'participation', ?)`,
			eventID, author, eventID.String()).Error)
		for i := 0; i < 20; i++ {
			owner := uuid.New()
			require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email, role) VALUES (?, 'Owner', ?, 'participant')`,
				owner, owner.String()+"@example.com").Error)
			key := uuid.NewString()
			require.NoError(t, tx.Exec(
				`INSERT INTO attachments (event_id, participant_id, filename, original_name, file_path, file_size, mime_type)
				 VALUES (?, ?, ?, 'file.pdf', ?, 100, 'application/pdf')`, eventID, owner, key, key).Error)
		}
		require.NoError(t, tx.Exec(`INSERT INTO voting_configurations (event_id, attachments_per_evaluator, adjustment_magnitude, non_evaluator_penalty)
			VALUES (?, 3, 2, 10)`, eventID).Error)

		var row struct {
			MathematicalValidity string
			OptimalM             float64
		}
		require.NoError(t, tx.Raw(`SELECT mathematical_validity, optimal_m FROM system_validation WHERE event_id = ?`, eventID).Scan(&row).Error)
		// With k = 20 the old view wanted m >= 9 and called m = 3 INSUFFICIENT.
		assert.Equal(t, "ACCEPTABLE", row.MathematicalValidity)
		assert.Equal(t, float64(8), row.OptimalM)
	})
}
