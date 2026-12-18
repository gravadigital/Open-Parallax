//go:build integration
// +build integration

package migrations

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func qualityLevelOf(t *testing.T, tx *gorm.DB, eventID uuid.UUID) sql.NullString {
	t.Helper()
	var level sql.NullString
	require.NoError(t, tx.Raw(`SELECT quality_level::text FROM voting_configurations WHERE event_id = ?`, eventID).Row().Scan(&level))
	return level
}

func TestMigration039_LabelsTheBalancedConfigurations(t *testing.T) {
	t.Run("[779-AC-01] configurations with 0.7 and 0.45 become balanced, the rest keep their thresholds without a level, and no result changes", func(t *testing.T) {
		tx := migratedTx(t)
		require.NoError(t, migration039Down(tx)) // a database from before 039

		balanced := seedVotingEvent(t, tx, "voting", false, 10, votingConfigRow{
			AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 1, NonEvaluatorPenalty: 10,
		})
		balancedInResults := seedVotingEvent(t, tx, "results", false, 10, votingConfigRow{
			AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 1, NonEvaluatorPenalty: 10,
		})
		before655 := seedVotingEvent(t, tx, "results", false, 10, votingConfigRow{
			AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, NonEvaluatorPenalty: 10,
		})
		halfDefault := seedVotingEvent(t, tx, "voting", false, 10, votingConfigRow{
			AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.5, AdjustmentMagnitude: 1, NonEvaluatorPenalty: 10,
		})
		require.NoError(t, tx.Exec(
			`INSERT INTO voting_results (event_id, global_ranking, participant_qualities, adjusted_ranking, total_participants, total_votes, attachments_per_evaluator)
			 VALUES (?, '[{"attachment_id":"x","global_rank":1}]', '{"p":0.5}', '[{"attachment_id":"x","adjusted_rank":1}]', 10, 80, 8)`,
			before655).Error)
		resultsBefore := resultsOf(t, tx, before655)

		require.NoError(t, migration039Up(tx))

		assert.Equal(t, sql.NullString{String: "balanced", Valid: true}, qualityLevelOf(t, tx, balanced))
		assert.Equal(t, sql.NullString{String: "balanced", Valid: true}, qualityLevelOf(t, tx, balancedInResults))
		assert.False(t, qualityLevelOf(t, tx, before655).Valid, "0.6 and 0.3 is no level")
		assert.False(t, qualityLevelOf(t, tx, halfDefault).Valid, "0.7 and 0.5 is no level")
		assert.Equal(t, votingConfigRow{AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.6, QualityBadThreshold: 0.3, AdjustmentMagnitude: 3, NonEvaluatorPenalty: 10},
			configOf(t, tx, before655), "the thresholds are kept")
		assert.Equal(t, votingConfigRow{AttachmentsPerEvaluator: 8, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 1, NonEvaluatorPenalty: 10},
			configOf(t, tx, balanced))
		assert.Equal(t, resultsBefore, resultsOf(t, tx, before655), "a stored result does not change")
	})

	t.Run("[VOT-02] a level outside flexible, balanced and strict is not stored", func(t *testing.T) {
		tx := migratedTx(t)
		eventID := seedVotingEvent(t, tx, "voting", false, 4, votingConfigRow{
			AttachmentsPerEvaluator: 3, QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 1, NonEvaluatorPenalty: 10,
		})
		require.Error(t, tx.Transaction(func(sp *gorm.DB) error {
			return sp.Exec(`UPDATE voting_configurations SET quality_level = 'extreme' WHERE event_id = ?`, eventID).Error
		}))
		require.NoError(t, tx.Exec(`UPDATE voting_configurations SET quality_level = 'strict' WHERE event_id = ?`, eventID).Error)
	})
}

type storedResults struct {
	GlobalRanking        string
	ParticipantQualities string
	AdjustedRanking      string
	TotalVotes           int
}

func resultsOf(t *testing.T, tx *gorm.DB, eventID uuid.UUID) storedResults {
	t.Helper()
	var r storedResults
	require.NoError(t, tx.Raw(`SELECT global_ranking::text, participant_qualities::text, adjusted_ranking::text, total_votes
		FROM voting_results WHERE event_id = ?`, eventID).Scan(&r).Error)
	return r
}
