package handlers

import (
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
)

func declareBody(attachmentID uuid.UUID, reason string) map[string]any {
	return map[string]any{"attachment_id": attachmentID.String(), "reason": reason}
}

func TestDeclareConflict(t *testing.T) {
	t.Run("[VOT-15][VOT-16] the declared conflict answers the new assignment, whether it was replaced and the evaluator's conflicts", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		// The mock repository answers an assignment whose «Propuesta 2» is the replacement.
		replacement := sc.a[1].ID
		next := vote.NewAssignment(sc.e.ID, sc.p[0].ID, []uuid.UUID{sc.a[2].ID, replacement})
		next.ID = sc.assignment.ID
		s.voteRepo.declareOutcome = &postgres.ConflictOutcome{Assignment: next, Replacement: &replacement, Declared: 1, Limit: 1}

		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
			declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		require.Len(t, s.voteRepo.declareCalls, 1)
		call := s.voteRepo.declareCalls[0]
		assert.Equal(t, sc.e.ID, call.eventID)
		assert.Equal(t, sc.p[0].ID, call.participantID)
		assert.Equal(t, sc.a[1].ID, call.attachmentID)
		assert.Equal(t, vote.ConflictReasonPersonal, call.reason)

		resp := jsonBody(t, w)
		assert.Equal(t, true, resp["replaced"])
		assert.EqualValues(t, 1, resp["conflicts_declared"])
		assert.EqualValues(t, 1, resp["conflict_limit"])
		a := resp["assignment"].(map[string]any)
		items := a["attachments"].([]any)
		require.Len(t, items, 2)
		assert.Equal(t, "Propuesta 2", items[1].(map[string]any)["label"])
		for _, leaked := range []string{"juan-perez.png", "notas.docx", sc.p[1].ID.String(), sc.p[2].ID.String()} {
			assert.NotContains(t, w.Body.String(), leaked, "the answer stays anonymous")
		}
	})

	t.Run("[VOT-15] without a replacement the answer says so", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		next := vote.NewAssignment(sc.e.ID, sc.p[0].ID, []uuid.UUID{sc.a[2].ID, sc.a[1].ID})
		s.voteRepo.declareOutcome = &postgres.ConflictOutcome{Assignment: next, Declared: 1, Limit: 1}

		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
			declareBody(sc.a[1].ID, vote.ConflictReasonInstitutional))

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Equal(t, false, jsonBody(t, w)["replaced"])
	})

	t.Run("[VOT-15] the api accepts the declaration with the event paused, like the ranking", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newVotingEvent()
		e.IsPaused = true
		sc := setupAnonymityScenario(s, e)
		next := vote.NewAssignment(sc.e.ID, sc.p[0].ID, []uuid.UUID{sc.a[2].ID, sc.a[1].ID})
		s.voteRepo.declareOutcome = &postgres.ConflictOutcome{Assignment: next, Declared: 1, Limit: 1}
		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
			declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		require.Len(t, s.voteRepo.declareCalls, 1)
	})

	t.Run("[VOT-15] the reason must be institutional or personal, and the proposal a UUID", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		for _, body := range []any{
			declareBody(sc.a[1].ID, "other"),
			map[string]any{"attachment_id": "not-a-uuid", "reason": vote.ConflictReasonPersonal},
			map[string]any{"attachment_id": sc.a[1].ID.String()},
		} {
			w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "", body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Equal(t, "INVALID_PAYLOAD", jsonBody(t, w)["code"])
		}
		assert.Empty(t, s.voteRepo.declareCalls)
	})

	t.Run("[VOT-E22] outside the voting stage it is refused with the current stage", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newResultsEvent())
		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
			declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))
		require.Equal(t, http.StatusBadRequest, w.Code)
		resp := jsonBody(t, w)
		assert.Equal(t, "INVALID_EVENT_STAGE", resp["code"])
		assert.Equal(t, "results", resp["current_stage"])
		assert.Empty(t, s.voteRepo.declareCalls)
	})

	t.Run("[VOT-E22][GAR-29] when the author published meanwhile, the stage checked with the event locked refuses it", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		s.voteRepo.declareErr = &postgres.NotInVotingError{Stage: event.StageResult}
		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
			declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))
		require.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "INVALID_EVENT_STAGE", jsonBody(t, w)["code"])
	})

	refusals := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"[VOT-E9] a participant without an assignment gets 404 NO_ASSIGNMENT", postgres.ErrAssignmentNotFound, http.StatusNotFound, "NO_ASSIGNMENT"},
		{"[VOT-E23] the evaluator who reached the limit gets 409 CONFLICT_LIMIT_REACHED", vote.ErrConflictLimitReached, http.StatusConflict, "CONFLICT_LIMIT_REACHED"},
		{"[VOT-E24] after submitting the ranking, 409 RANKING_ALREADY_SUBMITTED", vote.ErrRankingAlreadySubmitted, http.StatusConflict, "RANKING_ALREADY_SUBMITTED"},
		{"[VOT-E25] a proposal outside the assignment gets 400 ATTACHMENT_NOT_ASSIGNED", vote.ErrConflictNotAssigned, http.StatusBadRequest, "ATTACHMENT_NOT_ASSIGNED"},
		{"[VOT-E26] without a replacement that keeps two proposals and an evaluator, 409 CONFLICT_NOT_ALLOWED", vote.ErrConflictNotAllowed, http.StatusConflict, "CONFLICT_NOT_ALLOWED"},
		{"[VOT-E20] an internal failure answers 500 CONFLICT_SAVE_ERROR without its detail", errors.New("pq: deadlock detected"), http.StatusInternalServerError, "CONFLICT_SAVE_ERROR"},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestHandlerSet()
			sc := setupAnonymityScenario(s, newVotingEvent())
			s.voteRepo.declareErr = tc.err
			w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
				declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))
			require.Equal(t, tc.status, w.Code, w.Body.String())
			assert.Equal(t, tc.code, jsonBody(t, w)["code"])
			assert.NotContains(t, w.Body.String(), "deadlock")
		})
	}

	t.Run("[VOT-E23] the refusal carries the limit", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		s.configRepo.byEvent[sc.e.ID.String()] = vote.NewVotingConfiguration(sc.e.ID, 8)
		s.voteRepo.declareErr = vote.ErrConflictLimitReached
		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict, assignmentParams(sc.e, sc.p[0]), "",
			declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))
		require.Equal(t, http.StatusConflict, w.Code)
		assert.EqualValues(t, 2, jsonBody(t, w)["limit"])
	})

	t.Run("[VOT-E8] a participant not registered in the event is refused", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		stranger := uuid.New()
		w := performRequest(t, http.MethodPost, s.handler.DeclareConflict,
			gin.Params{{Key: "event_id", Value: sc.e.ID.String()}, {Key: "participant_id", Value: stranger.String()}}, "",
			declareBody(sc.a[1].ID, vote.ConflictReasonPersonal))
		require.Equal(t, http.StatusForbidden, w.Code)
		assert.Empty(t, s.voteRepo.declareCalls)
	})
}

func TestGetParticipantAssignment_ConflictCounts(t *testing.T) {
	t.Run("[VOT-06] the assignment says how many conflicts the evaluator declared and may declare", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		s.configRepo.byEvent[sc.e.ID.String()] = vote.NewVotingConfiguration(sc.e.ID, 8)
		s.voteRepo.conflicts = []*vote.ConflictDeclaration{
			{EventID: sc.e.ID, AssignmentID: sc.assignment.ID, AttachmentID: uuid.New(), Reason: vote.ConflictReasonPersonal},
		}
		w := performRequest(t, http.MethodGet, s.handler.GetParticipantAssignment, assignmentParams(sc.e, sc.p[0]), "", nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		a := jsonBody(t, w)["assignment"].(map[string]any)
		assert.EqualValues(t, 1, a["conflicts_declared"])
		assert.EqualValues(t, 2, a["conflict_limit"])
	})
}

func TestGetVotingStatistics_Conflicts(t *testing.T) {
	t.Run("[VOT-17] the progress counts the conflicts per proposal and reason, never who declared them", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		mk := func(by int, attachment uuid.UUID, reason string) *vote.ConflictDeclaration {
			return &vote.ConflictDeclaration{ID: uuid.New(), EventID: sc.e.ID, AssignmentID: uuid.New(),
				ParticipantID: sc.p[by].ID, AttachmentID: attachment, Reason: reason}
		}
		s.voteRepo.conflicts = []*vote.ConflictDeclaration{
			mk(0, sc.a[1].ID, vote.ConflictReasonPersonal),
			mk(2, sc.a[1].ID, vote.ConflictReasonInstitutional),
			mk(1, sc.a[2].ID, vote.ConflictReasonPersonal),
		}

		w := performRequest(t, http.MethodGet, s.handler.GetVotingStatistics,
			gin.Params{{Key: "event_id", Value: sc.e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		data := jsonBody(t, w)["data"].(map[string]any)
		assert.EqualValues(t, 3, data["conflicts_declared"])
		byProposal := data["conflicts_by_proposal"].([]any)
		require.Len(t, byProposal, 2)
		first := byProposal[0].(map[string]any)
		assert.ElementsMatch(t, []string{"attachment_id", "count", "institutional", "personal"}, keys(first))
		assert.Equal(t, sc.a[1].ID.String(), first["attachment_id"])
		assert.EqualValues(t, 2, first["count"])
		assert.EqualValues(t, 1, first["institutional"])
		assert.EqualValues(t, 1, first["personal"])
		for _, p := range sc.p {
			if _, voted := data["participant_voting_status"].(map[string]any)[p.ID.String()]; voted {
				continue
			}
			assert.NotContains(t, w.Body.String(), p.ID.String(), "who declared a conflict is never said")
		}
	})
}

func TestGetVotingStatistics_ConflictsReadFailure(t *testing.T) {
	t.Run("[VOT-E20] when the conflicts cannot be read the progress answers 500 «Failed to get conflicts» without the internal text", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		s.voteRepo.conflictsErr = errors.New("pq: relation does not exist")
		w := performRequest(t, http.MethodGet, s.handler.GetVotingStatistics,
			gin.Params{{Key: "event_id", Value: sc.e.ID.String()}}, "", nil)
		require.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "Failed to get conflicts", jsonBody(t, w)["error"])
		assert.NotContains(t, w.Body.String(), "relation")
	})
}

func TestSubmitRankingVotes_AssignmentChangedByConflict(t *testing.T) {
	t.Run("[VOT-E11][GAR-29] a ranking built before a conflict changed the assignment is refused as including an unassigned proposal", func(t *testing.T) {
		s := newTestHandlerSet()
		sc := setupAnonymityScenario(s, newVotingEvent())
		s.voteRepo.replaceVotesErr = postgres.ErrRankingNotAssignment
		w := performRequest(t, http.MethodPost, s.handler.SubmitRankingVotes, assignmentParams(sc.e, sc.p[0]), "", map[string]any{
			"assignment_id": sc.assignment.ID.String(),
			"rankings": []map[string]any{
				{"attachment_id": sc.a[1].ID.String(), "rank": 1},
				{"attachment_id": sc.a[2].ID.String(), "rank": 2},
			},
		})
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Contains(t, jsonBody(t, w)["error"], "no longer assigned")
	})
}
