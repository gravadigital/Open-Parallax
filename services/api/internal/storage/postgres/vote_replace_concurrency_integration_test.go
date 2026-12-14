//go:build integration
// +build integration

package postgres

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// sharedProposalsEvent is an event in voting with two evaluators whose assignments share the
// proposals x and y. Each evaluator also has one proposal of its own assignment, za and zb, that
// the other does not have: the test holds them locked to line both submissions up.
type sharedProposalsEvent struct {
	eventID              uuid.UUID
	users                []uuid.UUID
	x, y, za, zb         uuid.UUID
	reviewerA, reviewerB uuid.UUID
	assignmentA          *vote.Assignment
	assignmentB          *vote.Assignment
}

// committedVotingDB opens the test database with the migrations applied. What a test writes here is
// committed, so each submission runs on its own connection as two requests do; the test removes
// its own rows.
func committedVotingDB(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.Load()
	if testDB := os.Getenv("TEST_DB_NAME"); testDB != "" {
		cfg.DB.Name = testDB
	}
	db, err := Connect(cfg)
	require.NoError(t, err)
	require.NoError(t, AutoMigrate(db, nil))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	return db
}

func seedSharedProposals(t *testing.T, db *gorm.DB) sharedProposalsEvent {
	t.Helper()
	e := sharedProposalsEvent{eventID: uuid.New()}
	newUser := func() uuid.UUID {
		id := uuid.New()
		require.NoError(t, db.Exec(`INSERT INTO users (id, name, email) VALUES (?, 'Test', ?)`, id, id.String()+"@example.com").Error)
		e.users = append(e.users, id)
		return id
	}
	author := newUser()
	t.Cleanup(func() {
		for _, table := range []string{"votes", "assignments", "voting_configurations", "attachments"} {
			db.Exec(`DELETE FROM `+table+` WHERE event_id = ?`, e.eventID)
		}
		db.Exec(`DELETE FROM events WHERE id = ?`, e.eventID)
		db.Exec(`DELETE FROM users WHERE id IN ?`, e.users)
	})
	require.NoError(t, db.Exec(
		`INSERT INTO events (id, name, description, author_id, start_date, end_date, stage, shareable_link)
		 VALUES (?, 'Test event', 'Test', ?, NOW(), NOW() + INTERVAL '7 days', 'voting', ?)`,
		e.eventID, author, e.eventID.String()).Error)
	proposal := func() uuid.UUID {
		id := uuid.New()
		require.NoError(t, db.Exec(
			`INSERT INTO attachments (id, event_id, participant_id, filename, original_name, file_path, file_size, mime_type)
			 VALUES (?, ?, ?, 'file.pdf', 'file.pdf', 'events/file.pdf', 100, 'application/pdf')`,
			id, e.eventID, newUser()).Error)
		return id
	}
	e.x, e.y, e.za, e.zb = proposal(), proposal(), proposal(), proposal()
	e.reviewerA, e.reviewerB = newUser(), newUser()
	require.NoError(t, db.Exec(
		`INSERT INTO voting_configurations (event_id, attachments_per_evaluator, adjustment_magnitude, non_evaluator_penalty) VALUES (?, 3, 1, 10)`, e.eventID).Error)

	repo := NewPostgresVoteRepository(db)
	assign := func(reviewer uuid.UUID, ids ...uuid.UUID) *vote.Assignment {
		a := &vote.Assignment{ID: uuid.New(), EventID: e.eventID, ParticipantID: reviewer, AttachmentIDs: toStringArray(ids)}
		require.NoError(t, repo.CreateAssignment(a))
		return a
	}
	e.assignmentA = assign(e.reviewerA, e.x, e.za, e.y)
	e.assignmentB = assign(e.reviewerB, e.y, e.zb, e.x)
	return e
}

// rankingOf is the ranking of the assignment with the proposals in the given order, 1 the best.
func rankingOf(e sharedProposalsEvent, a *vote.Assignment, ids ...uuid.UUID) []*vote.Vote {
	votes := make([]*vote.Vote, len(ids))
	for i, id := range ids {
		v := vote.NewVote(e.eventID, a.ParticipantID, id, i+1)
		v.AssignmentID = a.ID
		votes[i] = v
	}
	return votes
}

// waitUntilBothWait waits until two backends are waiting, directly or through one another, on the
// transaction blocker: both submissions have taken the locks they take before blocker's rows and
// are stopped there. It polls the server's own view of the locks; no fixed sleep decides it.
func waitUntilBothWait(t *testing.T, db *gorm.DB, blocker int, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("a submission returned before both were waiting: %v", err)
		default:
		}
		var waiting int
		require.NoError(t, db.Raw(`WITH RECURSIVE blocked(pid) AS (
				SELECT pid FROM pg_stat_activity WHERE ? = ANY(pg_blocking_pids(pid))
				UNION
				SELECT a.pid FROM pg_stat_activity a JOIN blocked b ON b.pid = ANY(pg_blocking_pids(a.pid))
			) SELECT count(*) FROM blocked`, blocker).Scan(&waiting).Error)
		if waiting >= 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the two submissions were not both waiting within 10s")
}

// submitCrossed sends the two rankings at the same time, each on its own connection, lined up so
// that, if the proposals' rows were locked in ranking order, each would hold a proposal the other
// needs: a transaction holds za and zb locked until both submissions are waiting behind it.
func submitCrossed(t *testing.T, db *gorm.DB, e sharedProposalsEvent, rankingA, rankingB []*vote.Vote) (errA, errB error) {
	t.Helper()
	blocker := db.Begin()
	require.NoError(t, blocker.Error)
	defer blocker.Rollback()
	var pid int
	require.NoError(t, blocker.Raw(`SELECT pg_backend_pid()`).Scan(&pid).Error)
	var held []uuid.UUID
	require.NoError(t, blocker.Raw(`SELECT id FROM attachments WHERE id IN ? FOR NO KEY UPDATE`,
		[]uuid.UUID{e.za, e.zb}).Scan(&held).Error)
	require.Len(t, held, 2)

	repo := NewPostgresVoteRepository(db)
	doneA, doneB := make(chan error, 1), make(chan error, 1)
	go func() { _, err := repo.ReplaceAssignmentVotes(e.assignmentA.ID.String(), rankingA); doneA <- err }()
	go func() { _, err := repo.ReplaceAssignmentVotes(e.assignmentB.ID.String(), rankingB); doneB <- err }()

	waitUntilBothWait(t, db, pid, merge(doneA, doneB))
	require.NoError(t, blocker.Rollback().Error)

	for _, done := range []chan error{doneA, doneB} {
		select {
		case err := <-done:
			if done == doneA {
				errA = err
			} else {
				errB = err
			}
		case <-time.After(15 * time.Second):
			t.Fatal("a submission did not return after the proposals were released")
		}
	}
	return errA, errB
}

// merge reports the first error of either channel, putting it back so the caller still reads it.
func merge(a, b chan error) <-chan error {
	out := make(chan error, 1)
	go func() {
		select {
		case err := <-a:
			a <- err
			out <- err
		case err := <-b:
			b <- err
			out <- err
		}
	}()
	return out
}

func TestReplaceAssignmentVotes_SharedProposalsInOppositeOrder(t *testing.T) {
	t.Run("[VOT-08][GAR-14] two evaluators that send at the same time rankings with their shared proposals in opposite order both save them, and the counters follow the votes", func(t *testing.T) {
		db := committedVotingDB(t)
		e := seedSharedProposals(t, db)

		errA, errB := submitCrossed(t, db, e,
			rankingOf(e, e.assignmentA, e.x, e.za, e.y),
			rankingOf(e, e.assignmentB, e.y, e.zb, e.x))
		require.NoError(t, errA)
		require.NoError(t, errB)

		assert.Equal(t, 3, count(t, db, "SELECT COUNT(*) FROM votes WHERE assignment_id = ?", e.assignmentA.ID))
		assert.Equal(t, 3, count(t, db, "SELECT COUNT(*) FROM votes WHERE assignment_id = ?", e.assignmentB.ID))
		assert.Equal(t, 2, voteCount(t, db, e.x))
		assert.Equal(t, 2, voteCount(t, db, e.y))
		assert.Equal(t, 1, voteCount(t, db, e.za))
		assert.Equal(t, 1, voteCount(t, db, e.zb))
	})

	t.Run("[VOT-08][GAR-08][GAR-14] a resubmission whose removal of the previous votes crosses another evaluator's ranking replaces it, and the counters follow the votes", func(t *testing.T) {
		db := committedVotingDB(t)
		e := seedSharedProposals(t, db)
		// A previous ranking of A with only x: replacing it first removes x's vote, which locks x.
		_, err := NewPostgresVoteRepository(db).ReplaceAssignmentVotes(e.assignmentA.ID.String(), rankingOf(e, e.assignmentA, e.x))
		require.NoError(t, err)
		require.Equal(t, 1, voteCount(t, db, e.x))

		errA, errB := submitCrossed(t, db, e,
			rankingOf(e, e.assignmentA, e.za, e.y, e.x),
			rankingOf(e, e.assignmentB, e.y, e.zb, e.x))
		require.NoError(t, errA)
		require.NoError(t, errB)

		assert.Equal(t, 3, count(t, db, "SELECT COUNT(*) FROM votes WHERE assignment_id = ?", e.assignmentA.ID))
		assert.Equal(t, 1, rankOf(t, db, e.assignmentA.ID, e.za))
		assert.Equal(t, 3, rankOf(t, db, e.assignmentA.ID, e.x))
		assert.Equal(t, 3, count(t, db, "SELECT COUNT(*) FROM votes WHERE assignment_id = ?", e.assignmentB.ID))
		assert.Equal(t, 2, voteCount(t, db, e.x))
		assert.Equal(t, 2, voteCount(t, db, e.y))
		assert.Equal(t, 1, voteCount(t, db, e.za))
		assert.Equal(t, 1, voteCount(t, db, e.zb))
	})
}
