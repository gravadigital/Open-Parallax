//go:build integration
// +build integration

package handlers

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// committedDB opens the test database with the migrations applied. Unlike migratedTx, what a test
// writes here is committed, so other connections see it: the race below needs one connection per
// request, as the api has. The test removes its own rows.
func committedDB(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.Load()
	if testDB := os.Getenv("TEST_DB_NAME"); testDB != "" {
		cfg.DB.Name = testDB
	}
	db, err := postgres.Connect(cfg)
	require.NoError(t, err)
	require.NoError(t, postgres.AutoMigrate(db, nil))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

// removeEvent deletes everything seedVotingEvent and the test wrote for the event.
func removeEvent(t *testing.T, db *gorm.DB, eventID uuid.UUID) {
	t.Helper()
	var users []uuid.UUID
	db.Raw(`SELECT author_id FROM events WHERE id = ? UNION SELECT user_id FROM event_participants WHERE event_id = ?`, eventID, eventID).Scan(&users)
	for _, table := range []string{"notifications", "voting_results", "votes", "vote_drafts", "assignments", "voting_configurations", "attachments", "event_participants"} {
		db.Exec(`DELETE FROM `+table+` WHERE event_id = ?`, eventID)
	}
	db.Exec(`DELETE FROM events WHERE id = ?`, eventID)
	if len(users) > 0 {
		db.Exec(`DELETE FROM users WHERE id IN ?`, users)
	}
}

// wholeRanking is the complete ranking of an assignment, in the order of the assignment.
func wholeRanking(e votingEvent, a *vote.Assignment) []*vote.Vote {
	ids := a.GetAttachmentUUIDs()
	votes := make([]*vote.Vote, 0, len(ids))
	for pos, id := range ids {
		votes = append(votes, &vote.Vote{
			ID: uuid.New(), EventID: e.id, AssignmentID: a.ID, VoterID: a.ParticipantID,
			AttachmentID: id, RankPosition: pos + 1,
		})
	}
	return votes
}

// waitUntilBlocked waits until a statement of this database that contains fragment is waiting for
// a lock held by another transaction, or until done is closed first (the statement did not wait).
// It polls the server's own view of the locks: no fixed sleep decides the outcome.
func waitUntilBlocked(t *testing.T, db *gorm.DB, fragment string, done <-chan struct{}) bool {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return false
		default:
		}
		var waiting int
		require.NoError(t, db.Raw(`SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND pid <> pg_backend_pid()
			  AND wait_event_type = 'Lock' AND cardinality(pg_blocking_pids(pid)) > 0
			  AND query LIKE ?`, "%"+fragment+"%").Scan(&waiting).Error)
		if waiting > 0 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no statement with %q waited for a lock within 10s", fragment)
	return false
}

type outcome struct {
	results *vote.VotingResults
	err     error
}

func storedVotes(t *testing.T, db *gorm.DB, assignmentID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, db.Raw(`SELECT count(*) FROM votes WHERE assignment_id = ?`, assignmentID).Scan(&n).Error)
	return n
}

func storedResults(t *testing.T, db *gorm.DB, eventID uuid.UUID) vote.VotingResults {
	t.Helper()
	var r vote.VotingResults
	require.NoError(t, db.Where("event_id = ?", eventID).First(&r).Error)
	return r
}

// A ranking sent while the author publishes is ordered against the publication on the event row
// (GAR-23): each test holds one side open with its lock taken, starts the other, waits until the
// database shows it waiting for that lock, and only then lets the first one finish.
func TestRankingSubmissionAgainstPublication(t *testing.T) {
	t.Run("[GAR-23][VOT-E10] a ranking sent while the publication holds the event is rejected after it commits and stores nothing", func(t *testing.T) {
		db := committedDB(t)
		e := seedVotingEvent(t, db)
		t.Cleanup(func() { removeEvent(t, db, e.id) })
		votes := postgres.NewPostgresVoteRepository(db)
		_, err := votes.ReplaceAssignmentVotes(e.assignments[0].ID.String(), wholeRanking(e, e.assignments[0]))
		require.NoError(t, err)

		// The publication calculates and then waits, inside its transaction, with the event row locked.
		calculated, release := make(chan struct{}), make(chan struct{})
		calculate := calculatorOn(db)
		held := func(repos postgres.ResultsRepositories, eventID string) (*vote.VotingResults, error) {
			r, err := calculate(repos, eventID)
			close(calculated)
			<-release
			return r, err
		}
		published := make(chan outcome, 1)
		go func() {
			r, err := postgres.NewPostgresVotingSetupRepository(db).PublishResults(e.id.String(), held)
			published <- outcome{r, err}
		}()
		<-calculated

		late := e.assignments[1]
		submitted := make(chan error, 1)
		submitDone := make(chan struct{})
		go func() {
			_, err := votes.ReplaceAssignmentVotes(late.ID.String(), wholeRanking(e, late))
			submitted <- err
			close(submitDone)
		}()
		// Any statement: the only other transaction is the publication, which is not waiting.
		blocked := waitUntilBlocked(t, db, "", submitDone)
		close(release)

		pub := <-published
		require.NoError(t, pub.err)
		assert.Equal(t, 2, pub.results.TotalVotes, "only the ranking stored before the publication counts")
		err = <-submitted
		assert.True(t, blocked, "the submission waits for the publication instead of going past it")
		require.Error(t, err, "a ranking that arrives while the event is published is rejected")
		var closed *postgres.NotInVotingError
		require.True(t, errors.As(err, &closed), "rejected as outside voting, got %v", err)
		assert.ErrorIs(t, err, postgres.ErrNotInVoting)
		assert.Equal(t, "results", closed.Stage.String())
		assert.Zero(t, storedVotes(t, db, late.ID), "nothing of the late ranking is stored")
		assert.Equal(t, 2, storedResults(t, db, e.id).TotalVotes)
	})

	t.Run("[GAR-23][RES-01] a ranking being stored when the author publishes is stored first and counts in the results", func(t *testing.T) {
		db := committedDB(t)
		e := seedVotingEvent(t, db)
		t.Cleanup(func() { removeEvent(t, db, e.id) })
		votes := postgres.NewPostgresVoteRepository(db)
		_, err := votes.ReplaceAssignmentVotes(e.assignments[0].ID.String(), wholeRanking(e, e.assignments[0]))
		require.NoError(t, err)

		// Another transaction holds the assignment, so the submission stops in the middle of its own
		// transaction, after it took the event.
		inFlight := e.assignments[1]
		holder := db.Begin()
		require.NoError(t, holder.Exec(`SELECT 1 FROM assignments WHERE id = ? FOR UPDATE`, inFlight.ID).Error)
		submitted := make(chan error, 1)
		submitDone := make(chan struct{})
		go func() {
			_, err := votes.ReplaceAssignmentVotes(inFlight.ID.String(), wholeRanking(e, inFlight))
			submitted <- err
			close(submitDone)
		}()
		require.True(t, waitUntilBlocked(t, db, "FROM assignments", submitDone), "the submission waits for the assignment")

		published := make(chan outcome, 1)
		publishDone := make(chan struct{})
		go func() {
			r, err := postgres.NewPostgresVotingSetupRepository(db).PublishResults(e.id.String(), calculatorOn(db))
			published <- outcome{r, err}
			close(publishDone)
		}()
		blocked := waitUntilBlocked(t, db, "FROM events", publishDone)
		require.NoError(t, holder.Commit().Error)

		require.NoError(t, <-submitted, "the ranking that was being stored is stored")
		pub := <-published
		require.NoError(t, pub.err)
		assert.True(t, blocked, "the publication waits for the ranking being stored")
		assert.Equal(t, 4, pub.results.TotalVotes, "the ranking stored before the calculation counts")
		assert.Equal(t, 2, storedVotes(t, db, inFlight.ID))
		assert.Equal(t, 4, storedResults(t, db, e.id).TotalVotes)
	})
}
