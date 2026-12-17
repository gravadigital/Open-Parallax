//go:build integration
// +build integration

package handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// votingEvent is an event in voting on the database: three evaluators, each with a proposal and an
// assignment of the other two.
type votingEvent struct {
	id          uuid.UUID
	deadline    time.Time
	assignments []*vote.Assignment
}

// seedVotingEvent opens the voting of a new event through OpenVoting, as the api does.
func seedVotingEvent(t *testing.T, tx *gorm.DB) votingEvent {
	t.Helper()
	e := votingEvent{id: uuid.New(), deadline: time.Now().UTC().AddDate(0, 0, 14).Truncate(24 * time.Hour)}
	author := uuid.New()
	require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Author', ?)`, author, author.String()+"@example.com").Error)
	require.NoError(t, tx.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
		 VALUES (?, ?, 'Test', ?, NOW(), NOW() + INTERVAL '30 days', 'participation', ?)`,
		e.id, "Results "+e.id.String(), author, e.id.String()).Error)

	participants := make([]uuid.UUID, 3)
	attachments := make([]uuid.UUID, 3)
	for i := range participants {
		participants[i], attachments[i] = uuid.New(), uuid.New()
		require.NoError(t, tx.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Evaluator', ?)`, participants[i], participants[i].String()+"@example.com").Error)
		require.NoError(t, tx.Exec(`INSERT INTO event_participants (event_id, user_id, role) VALUES (?, ?, 'participant')`, e.id, participants[i]).Error)
		require.NoError(t, tx.Exec(
			`INSERT INTO attachments (id, event_id, participant_id, filename, original_name, file_path, file_size, mime_type)
			 VALUES (?, ?, ?, ?, 'file.pdf', ?, 100, 'application/pdf')`,
			attachments[i], e.id, participants[i], attachments[i].String(), attachments[i].String()).Error)
	}
	for i, p := range participants {
		e.assignments = append(e.assignments, vote.NewAssignment(e.id, p, []uuid.UUID{attachments[(i+1)%3], attachments[(i+2)%3]}))
	}
	config := vote.NewVotingConfiguration(e.id, 2)
	config.MinEvaluationsPerFile = 1
	require.NoError(t, postgres.NewPostgresVotingSetupRepository(tx).OpenVoting(e.id.String(), &e.deadline, config, e.assignments))
	return e
}

// rank sends the ranking of the i-th evaluator: whole, or only its first proposal.
func (e votingEvent) rank(t *testing.T, tx *gorm.DB, i int, whole bool) {
	t.Helper()
	a := e.assignments[i]
	ids := a.GetAttachmentUUIDs()
	if !whole {
		ids = ids[:1]
	}
	votes := make([]*vote.Vote, 0, len(ids))
	for pos, id := range ids {
		votes = append(votes, &vote.Vote{
			ID: uuid.New(), EventID: e.id, AssignmentID: a.ID, VoterID: a.ParticipantID,
			AttachmentID: id, RankPosition: pos + 1,
		})
	}
	_, err := postgres.NewPostgresVoteRepository(tx).ReplaceAssignmentVotes(a.ID.String(), votes)
	require.NoError(t, err)
}

// calculatorOn is the real results calculation, built over the repositories of tx.
func calculatorOn(tx *gorm.DB) postgres.ResultsCalculator {
	return NewDistributedVoteHandler(
		postgres.NewPostgresVoteRepository(tx), postgres.NewPostgresEventRepository(tx),
		postgres.NewPostgresAttachmentRepository(tx), postgres.NewPostgresUserRepository(tx),
		postgres.NewPostgresVotingConfigurationRepository(tx), postgres.NewPostgresVotingResultsRepository(tx),
		&config.Config{}, nil,
	).CalculateAndStoreResults
}

type storedState struct {
	stage    string
	results  int
	notified int
	deadline time.Time
}

func stateOf(t *testing.T, tx *gorm.DB, eventID uuid.UUID) storedState {
	t.Helper()
	var s storedState
	require.NoError(t, tx.Raw(`SELECT stage FROM events WHERE id = ?`, eventID).Scan(&s.stage).Error)
	require.NoError(t, tx.Raw(`SELECT voting_estimated_end_date FROM events WHERE id = ?`, eventID).Scan(&s.deadline).Error)
	require.NoError(t, tx.Raw(`SELECT count(*) FROM voting_results WHERE event_id = ?`, eventID).Scan(&s.results).Error)
	require.NoError(t, tx.Raw(`SELECT count(*) FROM notifications WHERE event_id = ? AND type = 'stage_changed'`, eventID).Scan(&s.notified).Error)
	return s
}

func TestPublishResultsTransaction(t *testing.T) {
	t.Run("[GAR-17][RES-01] the stage and the results are stored together", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedVotingEvent(t, tx)
		e.rank(t, tx, 0, true)
		e.rank(t, tx, 1, false)

		results, err := postgres.NewPostgresVotingSetupRepository(tx).PublishResults(e.id.String(), calculatorOn(tx))

		require.NoError(t, err)
		require.NotNil(t, results)
		got := stateOf(t, tx, e.id)
		assert.Equal(t, "results", got.stage)
		assert.Equal(t, 1, got.results)
		assert.Equal(t, 2, results.TotalVotes, "the partial ranking is discarded")
	})

	t.Run("[GAR-17][RES-E6][DEC-12] with no completed ranking nothing is stored and the event stays in voting", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedVotingEvent(t, tx)
		e.rank(t, tx, 0, false)

		_, err := postgres.NewPostgresVotingSetupRepository(tx).PublishResults(e.id.String(), calculatorOn(tx))

		require.ErrorIs(t, err, vote.ErrNoCompletedRankings)
		got := stateOf(t, tx, e.id)
		assert.Equal(t, "voting", got.stage)
		assert.Zero(t, got.results)
	})

	t.Run("[GAR-17][RES-E7] a failure after the results were written undoes the results and the stage", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedVotingEvent(t, tx)
		e.rank(t, tx, 0, true)
		calculate := calculatorOn(tx)
		failing := func(repos postgres.ResultsRepositories, eventID string) (*vote.VotingResults, error) {
			if _, err := calculate(repos, eventID); err != nil {
				return nil, err
			}
			return nil, errors.New("failure after storing the results")
		}

		_, err := postgres.NewPostgresVotingSetupRepository(tx).PublishResults(e.id.String(), failing)

		require.Error(t, err)
		got := stateOf(t, tx, e.id)
		assert.Equal(t, "voting", got.stage)
		assert.Zero(t, got.results)
		assert.Equal(t, e.deadline, got.deadline.UTC(), "the estimated voting end date is kept")
	})

	t.Run("[GAR-17][EVE-E11] an event already published is not published again", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedVotingEvent(t, tx)
		e.rank(t, tx, 0, true)
		repo := postgres.NewPostgresVotingSetupRepository(tx)
		_, err := repo.PublishResults(e.id.String(), calculatorOn(tx))
		require.NoError(t, err)

		_, err = repo.PublishResults(e.id.String(), calculatorOn(tx))

		require.ErrorIs(t, err, postgres.ErrNotInVoting)
		assert.Equal(t, 1, stateOf(t, tx, e.id).results)
	})
}

func TestRepairResultsStage(t *testing.T) {
	t.Run("[658-AC-01] the events stuck in results are calculated or go back to voting, and nobody is notified", func(t *testing.T) {
		tx := migratedTx(t)
		stuck := func(e votingEvent) {
			require.NoError(t, tx.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, e.id).Error)
		}

		withRanking := seedVotingEvent(t, tx)
		withRanking.rank(t, tx, 0, true)
		stuck(withRanking)

		withoutRanking := seedVotingEvent(t, tx)
		withoutRanking.rank(t, tx, 0, false)
		stuck(withoutRanking)

		failing := seedVotingEvent(t, tx)
		failing.rank(t, tx, 0, true)
		require.NoError(t, tx.Exec(`DELETE FROM voting_configurations WHERE event_id = ?`, failing.id).Error)
		stuck(failing)

		// Already in results with a stored record, even an empty one: not touched.
		published := seedVotingEvent(t, tx)
		require.NoError(t, tx.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, published.id).Error)
		empty := &vote.VotingResults{ID: uuid.New(), EventID: published.id,
			GlobalRanking: []vote.AttachmentResult{}, AdjustedRanking: []vote.AttachmentResult{},
			ParticipantQualities: map[string]float64{}, TotalParticipants: 3, AttachmentsPerEvaluator: 2, CalculatedAt: time.Now()}
		require.NoError(t, postgres.NewPostgresVotingResultsRepository(tx).Create(empty))

		repaired, err := postgres.NewPostgresVotingSetupRepository(tx).RepairResultsStage(calculatorOn(tx))

		require.NoError(t, err)
		outcome := map[string]postgres.RepairedEvent{}
		for _, r := range repaired {
			outcome[r.EventID] = r
		}

		require.Contains(t, outcome, withRanking.id.String())
		assert.False(t, outcome[withRanking.id.String()].BackToVoting)
		got := stateOf(t, tx, withRanking.id)
		assert.Equal(t, "results", got.stage, "an event with a completed ranking stays in results")
		assert.Equal(t, 1, got.results)

		for name, e := range map[string]votingEvent{"no completed ranking": withoutRanking, "calculation fails": failing} {
			require.Contains(t, outcome, e.id.String(), name)
			assert.True(t, outcome[e.id.String()].BackToVoting, name)
			got := stateOf(t, tx, e.id)
			assert.Equal(t, "voting", got.stage, name)
			assert.Zero(t, got.results, name)
			assert.Equal(t, e.deadline, got.deadline.UTC(), "%s: the estimated voting end date is kept", name)
		}
		assert.ErrorIs(t, outcome[withoutRanking.id.String()].Reason, vote.ErrNoCompletedRankings)

		assert.NotContains(t, outcome, published.id.String())
		var stored vote.VotingResults
		require.NoError(t, tx.Where("event_id = ?", published.id).First(&stored).Error)
		assert.Equal(t, empty.ID, stored.ID, "the stored record is kept as it was")
		assert.Equal(t, "results", stateOf(t, tx, published.id).stage)

		for _, e := range []votingEvent{withRanking, withoutRanking, failing, published} {
			assert.Zero(t, stateOf(t, tx, e.id).notified, "nobody is notified")
		}

		again, err := postgres.NewPostgresVotingSetupRepository(tx).RepairResultsStage(calculatorOn(tx))
		require.NoError(t, err)
		for _, r := range again {
			assert.NotContains(t, []string{withRanking.id.String(), withoutRanking.id.String(), failing.id.String()}, r.EventID,
				"a repaired event is not repaired again")
		}
	})
}

func TestRecalculateOldEventWithoutCompletedRanking(t *testing.T) {
	t.Run("[RES-E5][DEC-12] recalculating an event that reached results before DEC-12 with only partial rankings answers 500 and keeps the stored result as it was", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedVotingEvent(t, tx)
		e.rank(t, tx, 0, false)
		// Published before DEC-12: in results, with the empty result the old calculation stored.
		require.NoError(t, tx.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, e.id).Error)
		calculatedAt := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Second)
		empty := &vote.VotingResults{ID: uuid.New(), EventID: e.id,
			GlobalRanking: []vote.AttachmentResult{}, AdjustedRanking: []vote.AttachmentResult{},
			ParticipantQualities: map[string]float64{}, TotalParticipants: 3, AttachmentsPerEvaluator: 2, CalculatedAt: calculatedAt}
		require.NoError(t, postgres.NewPostgresVotingResultsRepository(tx).Create(empty))
		h := NewDistributedVoteHandler(
			postgres.NewPostgresVoteRepository(tx), postgres.NewPostgresEventRepository(tx),
			postgres.NewPostgresAttachmentRepository(tx), postgres.NewPostgresUserRepository(tx),
			postgres.NewPostgresVotingConfigurationRepository(tx), postgres.NewPostgresVotingResultsRepository(tx),
			&config.Config{}, nil,
		)

		w := performRequest(t, http.MethodPost, h.GetDistributedResults, gin.Params{{Key: "event_id", Value: e.id.String()}}, "", nil)

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "Failed to calculate results", jsonBody(t, w)["error"])
		var stored []vote.VotingResults
		require.NoError(t, tx.Where("event_id = ?", e.id).Find(&stored).Error)
		require.Len(t, stored, 1)
		assert.Equal(t, empty.ID, stored[0].ID)
		assert.Equal(t, calculatedAt, stored[0].CalculatedAt.UTC(), "the stored result is not rewritten")
		assert.Empty(t, stored[0].AdjustedRanking)
		assert.Zero(t, stored[0].TotalVotes)
		assert.Equal(t, "results", stateOf(t, tx, e.id).stage)
	})
}

func TestStoredResultsAreKeptAndRecalculationUsesTheNewCalculation(t *testing.T) {
	t.Run("[656-AC-01][DEC-46] a stored result is served and kept as it was, and recalculating it applies the calculation of #656", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedVotingEvent(t, tx)
		// Each evaluator puts first the proposal the next one puts last: a cycle where every
		// proposal scores 1 point over 2 votes and, without her own votes, every evaluator ranked
		// against the rest (Q = 0).
		for i := range e.assignments {
			e.rank(t, tx, i, true)
		}
		require.NoError(t, tx.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, e.id).Error)

		// The result the calculation before #656 stored: the three tied proposals ordered by
		// identifier, in places 1, 2 and 3.
		proposals := []uuid.UUID{e.assignments[1].GetAttachmentUUIDs()[1], e.assignments[0].GetAttachmentUUIDs()[0], e.assignments[0].GetAttachmentUUIDs()[1]}
		var old []vote.AttachmentResult
		for i, id := range proposals {
			old = append(old, vote.AttachmentResult{AttachmentID: id, MBCScore: 0.5, GlobalRank: i + 1, AdjustedRank: i + 1, VoteCount: 2, AverageRank: 1.5})
		}
		calculatedAt := time.Now().UTC().Add(-72 * time.Hour).Truncate(time.Second)
		stored := &vote.VotingResults{ID: uuid.New(), EventID: e.id, GlobalRanking: old, AdjustedRanking: old,
			ParticipantQualities: map[string]float64{}, TotalParticipants: 3, TotalVotes: 6, AttachmentsPerEvaluator: 2, CalculatedAt: calculatedAt}
		require.NoError(t, postgres.NewPostgresVotingResultsRepository(tx).Create(stored))

		// Starting the api again (migrations, then the repair of events in results) leaves it alone.
		require.NoError(t, postgres.AutoMigrate(tx, nil))
		_, err := postgres.NewPostgresVotingSetupRepository(tx).RepairResultsStage(calculatorOn(tx))
		require.NoError(t, err)

		h := NewDistributedVoteHandler(
			postgres.NewPostgresVoteRepository(tx), postgres.NewPostgresEventRepository(tx),
			postgres.NewPostgresAttachmentRepository(tx), postgres.NewPostgresUserRepository(tx),
			postgres.NewPostgresVotingConfigurationRepository(tx), postgres.NewPostgresVotingResultsRepository(tx),
			&config.Config{}, nil,
		)
		params := gin.Params{{Key: "event_id", Value: e.id.String()}}
		places := func(body map[string]interface{}) []float64 {
			t.Helper()
			data, _ := body["data"].(map[string]interface{})
			ranking, _ := data["adjusted_ranking"].([]interface{})
			var out []float64
			for _, row := range ranking {
				out = append(out, row.(map[string]interface{})["adjusted_rank"].(float64))
			}
			return out
		}

		w := performRequest(t, http.MethodGet, h.GetStoredResults, params, "", nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, []float64{1, 2, 3}, places(jsonBody(t, w)), "the stored result is served as it was")
		var kept vote.VotingResults
		require.NoError(t, tx.Where("event_id = ?", e.id).First(&kept).Error)
		assert.Equal(t, stored.ID, kept.ID)
		assert.Equal(t, calculatedAt, kept.CalculatedAt.UTC(), "the stored result is not rewritten")

		// The author's or an admin's recalculation uses the new calculation: the tie is shared.
		w = performRequest(t, http.MethodPost, h.GetDistributedResults, params, "", nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, []float64{1, 1, 1}, places(jsonBody(t, w)))
		w = performRequest(t, http.MethodGet, h.GetStoredResults, params, "", nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, []float64{1, 1, 1}, places(jsonBody(t, w)), "and it is what is stored from then on")
	})
}
