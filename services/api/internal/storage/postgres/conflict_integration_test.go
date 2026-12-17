//go:build integration
// +build integration

package postgres

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/gravadigital/openparallax/api/internal/domain/vote"
)

// conflictEvent is an event in voting with k evaluators, each the author of one proposal, and a
// regular circular assignment: evaluator i reviews the proposals of the next m evaluators, so
// every proposal has m evaluators, as right after opening the voting.
type conflictEvent struct {
	eventID     uuid.UUID
	evaluators  []uuid.UUID
	proposals   []uuid.UUID // proposals[i] is evaluators[i]'s
	assignments []*vote.Assignment
	m           int
}

func seedConflictEvent(t *testing.T, db *gorm.DB, k, m int) conflictEvent {
	t.Helper()
	e := conflictEvent{eventID: uuid.New(), m: m}
	var users []uuid.UUID
	newUser := func() uuid.UUID {
		id := uuid.New()
		require.NoError(t, db.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Test', ?)`, id, id.String()+"@example.com").Error)
		users = append(users, id)
		return id
	}
	author := newUser()
	t.Cleanup(func() {
		db.Exec(`DELETE FROM conflict_declarations WHERE event_id = ?`, e.eventID)
		for _, table := range []string{"votes", "vote_drafts", "assignments", "voting_configurations", "attachments"} {
			db.Exec(`DELETE FROM `+table+` WHERE event_id = ?`, e.eventID)
		}
		db.Exec(`DELETE FROM events WHERE id = ?`, e.eventID)
		db.Exec(`DELETE FROM users WHERE id IN ?`, users)
	})
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
		 VALUES (?, ?, 'Test', ?, NOW(), NOW() + INTERVAL '7 days', 'voting', ?)`,
		e.eventID, "Conflict event "+e.eventID.String(), author, e.eventID.String()).Error)
	for range k {
		owner := newUser()
		id := uuid.New()
		require.NoError(t, db.Exec(
			`INSERT INTO attachments (id, event_id, participant_id, filename, original_name, file_path, file_size, mime_type)
			 VALUES (?, ?, ?, 'file.pdf', 'file.pdf', 'events/file.pdf', 100, 'application/pdf')`,
			id, e.eventID, owner).Error)
		e.evaluators = append(e.evaluators, owner)
		e.proposals = append(e.proposals, id)
	}
	require.NoError(t, db.Exec(
		`INSERT INTO voting_configurations (event_id, attachments_per_evaluator, adjustment_magnitude, non_evaluator_penalty) VALUES (?, ?, 1, 10)`,
		e.eventID, m).Error)
	repo := NewPostgresVoteRepository(db)
	for i := range k {
		assigned := make([]uuid.UUID, m)
		for d := 1; d <= m; d++ {
			assigned[d-1] = e.proposals[(i+d)%k]
		}
		a := &vote.Assignment{ID: uuid.New(), EventID: e.eventID, ParticipantID: e.evaluators[i], AttachmentIDs: toStringArray(assigned)}
		require.NoError(t, repo.CreateAssignment(a))
		e.assignments = append(e.assignments, a)
	}
	return e
}

func assignedTo(t *testing.T, db *gorm.DB, a *vote.Assignment) []uuid.UUID {
	t.Helper()
	var got vote.Assignment
	require.NoError(t, db.First(&got, "id = ?", a.ID).Error)
	return got.GetAttachmentUUIDs()
}

func evaluatorsOf(t *testing.T, db *gorm.DB, e conflictEvent, proposal uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, db.Raw(`SELECT COUNT(*) FROM assignments WHERE event_id = ? AND ? = ANY(attachment_ids)`, e.eventID, proposal).Scan(&n).Error)
	return n
}

func TestDeclareConflict_Integration(t *testing.T) {
	t.Run("[VOT-05][VOT-15][VOT-16][GAR-28] after opening, a conflict moves an evaluation: the conflicted proposal is replaced in its place by one with the fewest evaluators, and the conflict is stored", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 8, 4) // limit 1
		repo := NewPostgresVoteRepository(tx)
		// Evaluator 0 reviews 1, 2, 3 and 4; 5, 6 and 7 are free. Proposal 6 loses an evaluator
		// (as if by an earlier conflict) and becomes the only one with the fewest.
		a6 := e.assignments[2] // reviews 3, 4, 5, 6
		require.NoError(t, tx.Exec(`INSERT INTO conflict_declarations (event_id, assignment_id, participant_id, attachment_id, reason, replacement_attachment_id)
			VALUES (?, ?, ?, ?, 'personal', ?)`, e.eventID, a6.ID, e.evaluators[2], e.proposals[6], e.proposals[0]).Error)
		require.NoError(t, tx.Exec(`UPDATE assignments SET attachment_ids = ?::uuid[] WHERE id = ?`,
			toStringArray([]uuid.UUID{e.proposals[3], e.proposals[4], e.proposals[5], e.proposals[0]}), a6.ID).Error)

		outcome, err := repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[2], vote.ConflictReasonInstitutional)
		require.NoError(t, err)

		require.NotNil(t, outcome.Replacement)
		assert.Equal(t, e.proposals[6], *outcome.Replacement)
		assert.Equal(t, 1, outcome.Declared)
		assert.Equal(t, 1, outcome.Limit)
		want := []uuid.UUID{e.proposals[1], e.proposals[6], e.proposals[3], e.proposals[4]}
		assert.Equal(t, want, assignedTo(t, tx, e.assignments[0]), "«Propuesta 2» is now the replacement")
		assert.Equal(t, want, outcome.Assignment.GetAttachmentUUIDs())
		assert.Equal(t, 3, evaluatorsOf(t, tx, e, e.proposals[2]), "the conflicted proposal lost the evaluation")
		assert.Equal(t, 4, evaluatorsOf(t, tx, e, e.proposals[6]), "the replacement gained it")

		var stored vote.ConflictDeclaration
		require.NoError(t, tx.Where("assignment_id = ?", e.assignments[0].ID).First(&stored).Error)
		assert.Equal(t, e.proposals[2], stored.AttachmentID)
		assert.Equal(t, vote.ConflictReasonInstitutional, stored.Reason)
		require.NotNil(t, stored.ReplacementAttachmentID)
		assert.Equal(t, e.proposals[6], *stored.ReplacementAttachmentID)
	})

	t.Run("[VOT-16] the draft drops the conflicted proposal and adds the replacement last", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)
		drafts := NewPostgresVoteDraftRepository(tx)
		a := e.assignments[0] // 1, 2, 3
		require.NoError(t, drafts.Upsert(&vote.VoteDraft{EventID: e.eventID, AssignmentID: a.ID, ParticipantID: e.evaluators[0],
			Rankings: vote.DraftRankings{{AttachmentID: e.proposals[3], Rank: 1}, {AttachmentID: e.proposals[1], Rank: 2}, {AttachmentID: e.proposals[2], Rank: 3}}}))

		outcome, err := NewPostgresVoteRepository(tx).DeclareConflict(e.eventID, e.evaluators[0], e.proposals[1], vote.ConflictReasonPersonal)
		require.NoError(t, err)
		require.NotNil(t, outcome.Replacement)

		draft, err := drafts.GetByAssignmentAndParticipant(a.ID, e.evaluators[0])
		require.NoError(t, err)
		assert.Equal(t, vote.DraftRankings{
			{AttachmentID: e.proposals[3], Rank: 1}, {AttachmentID: e.proposals[2], Rank: 2}, {AttachmentID: *outcome.Replacement, Rank: 3},
		}, draft.Rankings)
	})

	t.Run("[VOT-15][INV-02][GAR-02] without a replacement the assignment keeps one fewer proposal", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 4, 3) // m = k − 1: no replacement
		outcome, err := NewPostgresVoteRepository(tx).DeclareConflict(e.eventID, e.evaluators[0], e.proposals[2], vote.ConflictReasonPersonal)
		require.NoError(t, err)
		assert.Nil(t, outcome.Replacement)
		assert.Equal(t, []uuid.UUID{e.proposals[1], e.proposals[3]}, assignedTo(t, tx, e.assignments[0]))
	})

	t.Run("[VOT-E23][VOT-E24][VOT-E25][VOT-E26] the rules refuse the declaration and nothing changes", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)
		repo := NewPostgresVoteRepository(tx)

		_, err := repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[5], vote.ConflictReasonPersonal)
		require.ErrorIs(t, err, vote.ErrConflictNotAssigned)

		_, err = repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[1], vote.ConflictReasonPersonal)
		require.NoError(t, err)
		_, err = repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[2], vote.ConflictReasonPersonal)
		require.ErrorIs(t, err, vote.ErrConflictLimitReached)

		// Evaluator 1 submits a ranking of 2, 3, 4: the assignment is completed.
		votes := make([]*vote.Vote, 0, 3)
		for i, j := range []int{2, 3, 4} {
			v := vote.NewVote(e.eventID, e.evaluators[1], e.proposals[j], i+1)
			v.AssignmentID = e.assignments[1].ID
			votes = append(votes, v)
		}
		_, err = repo.ReplaceAssignmentVotes(e.assignments[1].ID.String(), votes)
		require.NoError(t, err)
		_, err = repo.DeclareConflict(e.eventID, e.evaluators[1], e.proposals[2], vote.ConflictReasonPersonal)
		require.ErrorIs(t, err, vote.ErrRankingAlreadySubmitted)

		small := seedConflictEvent(t, tx, 3, 2)
		_, err = repo.DeclareConflict(small.eventID, small.evaluators[0], small.proposals[1], vote.ConflictReasonPersonal)
		require.ErrorIs(t, err, vote.ErrConflictNotAllowed)

		var n int
		require.NoError(t, tx.Raw(`SELECT COUNT(*) FROM conflict_declarations WHERE event_id IN ?`, []uuid.UUID{e.eventID, small.eventID}).Scan(&n).Error)
		assert.Equal(t, 1, n)
	})

	t.Run("[VOT-15] with the event paused the declaration is accepted, like the ranking", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)
		require.NoError(t, tx.Exec(`UPDATE events SET is_paused = TRUE WHERE id = ?`, e.eventID).Error)
		outcome, err := NewPostgresVoteRepository(tx).DeclareConflict(e.eventID, e.evaluators[0], e.proposals[1], vote.ConflictReasonPersonal)
		require.NoError(t, err)
		require.NotNil(t, outcome.Replacement)
	})

	t.Run("[VOT-E22] outside voting the declaration is refused with the stage", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)
		require.NoError(t, tx.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, e.eventID).Error)
		_, err := NewPostgresVoteRepository(tx).DeclareConflict(e.eventID, e.evaluators[0], e.proposals[1], vote.ConflictReasonPersonal)
		var closed *NotInVotingError
		require.ErrorAs(t, err, &closed)
	})
}

// attempt runs f in a savepoint of tx, so a statement the database refuses does not abort the
// test's transaction.
func attempt(tx *gorm.DB, f func() error) error {
	tx.Exec("SAVEPOINT attempt")
	if err := f(); err != nil {
		tx.Exec("ROLLBACK TO SAVEPOINT attempt")
		return err
	}
	tx.Exec("RELEASE SAVEPOINT attempt")
	return nil
}

func TestConflictTriggers_Integration(t *testing.T) {
	insertConflict := func(tx *gorm.DB, e conflictEvent, i int, attachment uuid.UUID, replacement *uuid.UUID) error {
		return attempt(tx, func() error {
			return tx.Exec(`INSERT INTO conflict_declarations (event_id, assignment_id, participant_id, attachment_id, reason, replacement_attachment_id)
			VALUES (?, ?, ?, ?, 'personal', ?)`, e.eventID, e.assignments[i].ID, e.evaluators[i], attachment, replacement).Error
		})
	}
	setAssigned := func(tx *gorm.DB, a *vote.Assignment, ids ...uuid.UUID) error {
		return attempt(tx, func() error {
			return tx.Exec(`UPDATE assignments SET attachment_ids = ?::uuid[] WHERE id = ?`, toStringArray(ids), a.ID).Error
		})
	}

	t.Run("[GAR-02][INV-02] an assignment with m minus its conflicts without replacement is saved, any other size is not", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)
		a := e.assignments[0] // 1, 2, 3
		require.ErrorContains(t, setAssigned(tx, a, e.proposals[1], e.proposals[3]), "exactly 3 attachments")
		require.NoError(t, insertConflict(tx, e, 0, e.proposals[2], nil))
		require.NoError(t, setAssigned(tx, a, e.proposals[1], e.proposals[3]))
		require.ErrorContains(t, setAssigned(tx, a, e.proposals[1], e.proposals[3], e.proposals[4]), "exactly 2 attachments")
	})

	t.Run("[GAR-28][INV-16] the assignment never takes back a proposal with a declared conflict", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)
		r := e.proposals[4]
		require.NoError(t, insertConflict(tx, e, 0, e.proposals[2], &r))
		require.ErrorContains(t, setAssigned(tx, e.assignments[0], e.proposals[1], e.proposals[2], e.proposals[3]), "declared conflict of interest")
		require.NoError(t, setAssigned(tx, e.assignments[0], e.proposals[1], e.proposals[4], e.proposals[3]))
	})

	t.Run("[GAR-28][INV-16] a conflict outside the assignment, over the limit, on a completed assignment, with an invalid replacement or changed later is refused", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 6, 3)

		require.ErrorContains(t, insertConflict(tx, e, 0, e.proposals[5], nil), "not in the assignment")
		own := e.proposals[0]
		require.ErrorContains(t, insertConflict(tx, e, 0, e.proposals[1], &own), "not the evaluator's own")
		assigned := e.proposals[2]
		require.ErrorContains(t, insertConflict(tx, e, 0, e.proposals[1], &assigned), "already in the assignment")

		require.NoError(t, insertConflict(tx, e, 0, e.proposals[1], nil))
		require.ErrorContains(t, insertConflict(tx, e, 0, e.proposals[2], nil), "most conflicts of interest allowed (1)")
		require.ErrorContains(t, attempt(tx, func() error {
			return tx.Exec(`UPDATE conflict_declarations SET reason = 'institutional' WHERE assignment_id = ?`, e.assignments[0].ID).Error
		}), "final")

		require.NoError(t, tx.Exec(`UPDATE assignments SET is_completed = TRUE WHERE id = ?`, e.assignments[1].ID).Error)
		require.ErrorContains(t, insertConflict(tx, e, 1, e.proposals[2], nil), "after the ranking is completed")
	})

	t.Run("[GAR-03][INV-03] a vote's position goes up to the size of the assignment, and its score uses that size", func(t *testing.T) {
		tx := migratedTx(t)
		e := seedConflictEvent(t, tx, 4, 3)
		require.NoError(t, insertConflict(tx, e, 0, e.proposals[2], nil))
		require.NoError(t, setAssigned(tx, e.assignments[0], e.proposals[1], e.proposals[3]))
		repo := NewPostgresVoteRepository(tx)
		vote3 := &vote.Vote{EventID: e.eventID, AssignmentID: e.assignments[0].ID, VoterID: e.evaluators[0], AttachmentID: e.proposals[1], RankPosition: 3}
		require.ErrorContains(t, attempt(tx, func() error { return repo.Create(vote3) }), "exceeds maximum allowed rank 2")

		second := &vote.Vote{EventID: e.eventID, AssignmentID: e.assignments[0].ID, VoterID: e.evaluators[0], AttachmentID: e.proposals[3], RankPosition: 2}
		require.NoError(t, repo.Create(second))
		var score float64
		require.NoError(t, tx.Raw(`SELECT score FROM votes WHERE id = ?`, second.ID).Scan(&score).Error)
		assert.InDelta(t, 50.0, score, 1e-9, "(2 − 2 + 1) · 100 / 2")
	})
}

func TestDeclareConflict_Concurrency(t *testing.T) {
	t.Run("[GAR-29][VOT-E11][VOT-E24] a declaration and a ranking of the same evaluator never mix: one of them wins and the other is refused", func(t *testing.T) {
		db := committedVotingDB(t)
		for round := range 8 {
			e := seedConflictEvent(t, db, 6, 3)
			repo := NewPostgresVoteRepository(db)
			a := e.assignments[0]
			votes := make([]*vote.Vote, 0, 3)
			for i, j := range []int{1, 2, 3} {
				v := vote.NewVote(e.eventID, e.evaluators[0], e.proposals[j], i+1)
				v.AssignmentID = a.ID
				votes = append(votes, v)
			}

			var wg sync.WaitGroup
			var rankErr, conflictErr error
			start := make(chan struct{})
			wg.Add(2)
			go func() { defer wg.Done(); <-start; _, rankErr = repo.ReplaceAssignmentVotes(a.ID.String(), votes) }()
			go func() {
				defer wg.Done()
				<-start
				_, conflictErr = repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[2], vote.ConflictReasonPersonal)
			}()
			close(start)
			wg.Wait()

			var conflicts, stored int
			require.NoError(t, db.Raw(`SELECT COUNT(*) FROM conflict_declarations WHERE assignment_id = ?`, a.ID).Scan(&conflicts).Error)
			require.NoError(t, db.Raw(`SELECT COUNT(*) FROM votes WHERE assignment_id = ?`, a.ID).Scan(&stored).Error)
			switch {
			case conflictErr == nil:
				require.ErrorIs(t, rankErr, ErrRankingNotAssignment, "round %d: the ranking built before the conflict is refused", round)
				assert.Equal(t, 1, conflicts)
				assert.Equal(t, 0, stored)
			case rankErr == nil:
				require.ErrorIs(t, conflictErr, vote.ErrRankingAlreadySubmitted, "round %d: once submitted, no conflict", round)
				assert.Equal(t, 0, conflicts)
				assert.Equal(t, 3, stored)
			default:
				t.Fatalf("round %d: both failed: ranking %v, conflict %v", round, rankErr, conflictErr)
			}
		}
	})

	t.Run("[GAR-29][VOT-15] two declarations sent at once each choose among the fewest evaluators the other left", func(t *testing.T) {
		db := committedVotingDB(t)
		for round := range 20 {
			// k = 8, m = 3, evaluator i reviews i+1..i+3. Four earlier conflicts without replacement
			// leave proposals 6 and 0 with one evaluator each and the rest with three. Evaluator 0
			// (free: 4, 5, 6, 7) can only take 6; evaluator 1 (free: 5, 6, 7, 0) takes 6 or 0. If
			// evaluator 0 goes first, 6 then has two evaluators and evaluator 1 must take 0: two
			// declarations reading the counts before either is saved could both take 6.
			e := seedConflictEvent(t, db, 8, 3)
			for _, drop := range []struct{ evaluator, proposal int }{{3, 6}, {4, 6}, {6, 0}, {7, 0}} {
				a := e.assignments[drop.evaluator]
				require.NoError(t, db.Exec(`INSERT INTO conflict_declarations (event_id, assignment_id, participant_id, attachment_id, reason)
					VALUES (?, ?, ?, ?, 'personal')`, e.eventID, a.ID, e.evaluators[drop.evaluator], e.proposals[drop.proposal]).Error)
				var kept []uuid.UUID
				for _, id := range a.GetAttachmentUUIDs() {
					if id != e.proposals[drop.proposal] {
						kept = append(kept, id)
					}
				}
				require.NoError(t, db.Exec(`UPDATE assignments SET attachment_ids = ?::uuid[] WHERE id = ?`, toStringArray(kept), a.ID).Error)
			}
			counts := map[uuid.UUID]int{}
			for _, p := range e.proposals {
				counts[p] = evaluatorsOf(t, db, e, p)
			}
			require.Equal(t, 1, counts[e.proposals[6]])
			require.Equal(t, 1, counts[e.proposals[0]])

			repo := NewPostgresVoteRepository(db)
			conflicted := map[int]int{0: 2, 1: 3}
			var wg sync.WaitGroup
			errs := make([]error, 2)
			start := make(chan struct{})
			for i := range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					_, errs[i] = repo.DeclareConflict(e.eventID, e.evaluators[i], e.proposals[conflicted[i]], vote.ConflictReasonPersonal)
				}()
			}
			close(start)
			wg.Wait()
			require.NoError(t, errs[0])
			require.NoError(t, errs[1])

			// Replay both declarations in the order they were saved: each replacement must be one
			// of the candidates with the fewest evaluators after the earlier one.
			var saved []struct {
				ParticipantID           uuid.UUID
				AttachmentID            uuid.UUID
				ReplacementAttachmentID uuid.UUID
			}
			require.NoError(t, db.Raw(`SELECT participant_id, attachment_id, replacement_attachment_id FROM conflict_declarations
				WHERE event_id = ? AND replacement_attachment_id IS NOT NULL ORDER BY declared_at`, e.eventID).Scan(&saved).Error)
			require.Len(t, saved, 2)
			free := map[uuid.UUID][]uuid.UUID{
				e.evaluators[0]: {e.proposals[4], e.proposals[5], e.proposals[6], e.proposals[7]},
				e.evaluators[1]: {e.proposals[5], e.proposals[6], e.proposals[7], e.proposals[0]},
			}
			for _, d := range saved {
				fewest := -1
				for _, c := range free[d.ParticipantID] {
					if fewest < 0 || counts[c] < fewest {
						fewest = counts[c]
					}
				}
				assert.Equal(t, fewest, counts[d.ReplacementAttachmentID], "round %d: %s took a proposal with %d evaluators, but one had %d",
					round, d.ParticipantID, counts[d.ReplacementAttachmentID], fewest)
				counts[d.ReplacementAttachmentID]++
				counts[d.AttachmentID]--
			}
		}
	})

	t.Run("[GAR-29] two declarations of the same event choose their replacements one after the other", func(t *testing.T) {
		db := committedVotingDB(t)
		e := seedConflictEvent(t, db, 6, 3)
		repo := NewPostgresVoteRepository(db)

		// Another transaction holds the event's lock for conflicts: the declaration waits for it.
		holder := db.Begin()
		require.NoError(t, holder.Error)
		defer holder.Rollback()
		require.NoError(t, holder.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, "conflicts:"+e.eventID.String()).Error)

		done := make(chan error, 1)
		go func() {
			_, err := repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[1], vote.ConflictReasonPersonal)
			done <- err
		}()
		select {
		case err := <-done:
			t.Fatalf("the declaration did not wait for the event's lock for conflicts: %v", err)
		case <-time.After(300 * time.Millisecond):
		}
		require.NoError(t, holder.Rollback().Error)
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Fatal("the declaration did not finish once the lock was released")
		}
	})

	t.Run("[GAR-29][VOT-E22] a declaration arriving while the author publishes waits and is refused", func(t *testing.T) {
		db := committedVotingDB(t)
		e := seedConflictEvent(t, db, 6, 3)
		repo := NewPostgresVoteRepository(db)

		publishing := db.Begin()
		require.NoError(t, publishing.Error)
		defer publishing.Rollback()
		require.NoError(t, publishing.Exec(`SELECT 1 FROM events WHERE id = ? FOR UPDATE`, e.eventID).Error)

		done := make(chan error, 1)
		go func() {
			_, err := repo.DeclareConflict(e.eventID, e.evaluators[0], e.proposals[1], vote.ConflictReasonPersonal)
			done <- err
		}()
		select {
		case err := <-done:
			t.Fatalf("the declaration did not wait for the publication: %v", err)
		case <-time.After(300 * time.Millisecond):
		}
		require.NoError(t, publishing.Exec(`UPDATE events SET stage = 'results' WHERE id = ?`, e.eventID).Error)
		require.NoError(t, publishing.Commit().Error)

		select {
		case err := <-done:
			var closed *NotInVotingError
			require.True(t, errors.As(err, &closed), "got %v", err)
		case <-time.After(10 * time.Second):
			t.Fatal("the declaration did not finish once the publication committed")
		}
		var n int
		require.NoError(t, db.Raw(`SELECT COUNT(*) FROM conflict_declarations WHERE event_id = ?`, e.eventID).Scan(&n).Error)
		assert.Equal(t, 0, n)
	})
}
