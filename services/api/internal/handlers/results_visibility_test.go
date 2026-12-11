package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type excludedScenario struct {
	stored                     *vote.VotingResults
	good, other, excluded, unv vote.AttachmentResult
}

// storedWithExclusion stores results with two ranked proposals, one excluded because its owner did
// not evaluate (it received votes and keeps its place in G) and one nobody voted on. The excluded
// one sorts first by id, but is stored after the unevaluated one, as the calculation lists them.
func storedWithExclusion(s *testHandlerSet, eventID uuid.UUID) excludedScenario {
	sc := excludedScenario{
		good: vote.AttachmentResult{
			AttachmentID: uuid.New(), Filename: "andes.pdf", ParticipantID: uuid.New(), ParticipantName: "Ana",
			MBCScore: 0.75, GlobalRank: 2, AdjustedRank: 1, VoteCount: 2, AverageRank: 1.5,
			Adjustment: 3, AdjustmentReason: vote.AdjustmentGoodEvaluator,
		},
		other: vote.AttachmentResult{
			AttachmentID: uuid.New(), Filename: "atacama.pdf", ParticipantID: uuid.New(), ParticipantName: "Bruno",
			MBCScore: 1, GlobalRank: 1, AdjustedRank: 2, VoteCount: 2, AverageRank: 1,
		},
		unv: vote.AttachmentResult{
			AttachmentID: uuid.MustParse("ffffffff-ffff-4fff-bfff-ffffffffffff"), Filename: "puna.pdf",
			ParticipantID: uuid.New(), ParticipantName: "Carla", Unevaluated: true,
		},
		excluded: vote.AttachmentResult{
			AttachmentID: uuid.MustParse("00000000-0000-4000-8000-000000000001"), Filename: "salar.pdf",
			ParticipantID: uuid.New(), ParticipantName: "Diego",
			MBCScore: 0.5, GlobalRank: 3, VoteCount: 2, AverageRank: 1.5,
			NonEvaluator: true, Excluded: true, AdjustmentReason: vote.AdjustmentNonEvaluator,
		},
	}
	sc.stored = &vote.VotingResults{
		ID:                uuid.New(),
		EventID:           eventID,
		GlobalRanking:     vote.AttachmentResultSlice{sc.other, sc.good, sc.excluded, sc.unv},
		AdjustedRanking:   vote.AttachmentResultSlice{sc.good, sc.other, sc.unv, sc.excluded},
		TotalParticipants: 4,
		TotalVotes:        6,
	}
	s.resultsRepo.byEvent[eventID.String()] = sc.stored
	return sc
}

func storedResultsAs(t *testing.T, s *testHandlerSet, eventID uuid.UUID, userID uuid.UUID, role participant.Role) (map[string]interface{}, string) {
	t.Helper()
	w := performAs(t, http.MethodGet, s.handler.GetStoredResults, eventParamsByID(eventID), "", nil, userID, role)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return jsonBody(t, w)["data"].(map[string]interface{}), w.Body.String()
}

func eventParamsByID(id uuid.UUID) gin.Params {
	return gin.Params{{Key: "event_id", Value: id.String()}}
}

func keysOf(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestGetStoredResults_ProposalsWithoutPositionOnlyForWhoeverSeesTheDetail(t *testing.T) {
	t.Run("[RES-05][DEC-30][DEC-29] a visitor and another participant get only the proposals with a position in G′ and the number of participants", func(t *testing.T) {
		for name, viewer := range map[string]struct {
			id   uuid.UUID
			role participant.Role
		}{
			"visitor":           {uuid.Nil, ""},
			"other participant": {uuid.New(), participant.RoleParticipant},
		} {
			t.Run(name, func(t *testing.T) {
				s := newTestHandlerSet()
				e := newResultsEvent()
				s.eventRepo.addEvent(e)
				sc := storedWithExclusion(s, e.ID)

				data, raw := storedResultsAs(t, s, e.ID, viewer.id, viewer.role)

				assert.NotContains(t, data, "global_ranking", "G is not public (DEC-29)")
				for _, word := range []string{"excluded", "unevaluated", "non_evaluator", "adjustment", "global_rank"} {
					assert.NotContains(t, raw, `"`+word, "the public results carry %q", word)
				}
				assert.EqualValues(t, 4, data["total_participants"], "the number of participants stays public")
				assert.NotContains(t, data, "total_votes", "the total of evaluations is not public (DEC-29)")

				// Only the proposals with a position: neither the excluded one nor the unevaluated one.
				ranking := data["adjusted_ranking"].([]interface{})
				require.Len(t, ranking, 2)
				assert.NotContains(t, raw, sc.excluded.AttachmentID.String())
				assert.NotContains(t, raw, sc.unv.AttachmentID.String())
				assert.NotContains(t, raw, "salar.pdf")
				assert.NotContains(t, raw, "Diego")
				first := ranking[0].(map[string]interface{})
				second := ranking[1].(map[string]interface{})
				assert.Equal(t, sc.good.AttachmentID.String(), first["attachment_id"])
				assert.EqualValues(t, 1, first["adjusted_rank"])
				assert.EqualValues(t, 0.75, first["mbc_score"])
				assert.EqualValues(t, 2, first["vote_count"])
				assert.EqualValues(t, 1.5, first["average_rank"])
				assert.Equal(t, sc.other.AttachmentID.String(), second["attachment_id"])
				assert.EqualValues(t, 2, second["adjusted_rank"])
			})
		}
	})

	t.Run("[RES-05][DEC-30] the owner of an excluded proposal sees the ranked proposals and theirs complete, and no other proposal without position", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newResultsEvent()
		s.eventRepo.addEvent(e)
		sc := storedWithExclusion(s, e.ID)

		data, raw := storedResultsAs(t, s, e.ID, sc.excluded.ParticipantID, participant.RoleParticipant)

		assert.NotContains(t, data, "global_ranking")
		assert.NotContains(t, data, "total_votes")
		assert.NotContains(t, raw, sc.unv.AttachmentID.String())
		ranking := data["adjusted_ranking"].([]interface{})
		require.Len(t, ranking, 3)
		own := ranking[2].(map[string]interface{})
		assert.Equal(t, sc.excluded.AttachmentID.String(), own["attachment_id"])
		assert.Equal(t, true, own["excluded"])
		assert.Equal(t, true, own["non_evaluator"])
		assert.Equal(t, "non_evaluator", own["adjustment_reason"])
		assert.EqualValues(t, 3, own["global_rank"])
		assert.EqualValues(t, 2, own["vote_count"])
		assert.NotContains(t, ranking[0].(map[string]interface{}), "adjustment")
	})

	t.Run("[RES-05][DEC-30] the owner of a proposal nobody voted on sees the ranked proposals and theirs complete, and no other proposal without position", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newResultsEvent()
		s.eventRepo.addEvent(e)
		sc := storedWithExclusion(s, e.ID)

		data, raw := storedResultsAs(t, s, e.ID, sc.unv.ParticipantID, participant.RoleParticipant)

		assert.NotContains(t, data, "global_ranking")
		assert.NotContains(t, data, "total_votes")
		assert.NotContains(t, raw, sc.excluded.AttachmentID.String())
		ranking := data["adjusted_ranking"].([]interface{})
		require.Len(t, ranking, 3)
		own := ranking[2].(map[string]interface{})
		assert.Equal(t, sc.unv.AttachmentID.String(), own["attachment_id"])
		assert.Equal(t, true, own["unevaluated"])
		assert.EqualValues(t, 0, own["adjusted_rank"])
		assert.NotContains(t, own, "excluded")
	})

	t.Run("[RES-05][DEC-30] when no proposal has a position, whoever does not see the detail gets an empty G′, not a missing one", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newResultsEvent()
		s.eventRepo.addEvent(e)
		sc := storedWithExclusion(s, e.ID)
		sc.stored.AdjustedRanking = vote.AttachmentResultSlice{sc.unv, sc.excluded}

		data, _ := storedResultsAs(t, s, e.ID, uuid.Nil, "")

		ranking, ok := data["adjusted_ranking"].([]interface{})
		require.True(t, ok, "adjusted_ranking must be a list: %v", data["adjusted_ranking"])
		assert.Empty(t, ranking)
		assert.EqualValues(t, 4, data["total_participants"])
	})

	t.Run("[RES-05] the event author and the admins see G, the total of evaluations and why each proposal has no position", func(t *testing.T) {
		for name, viewer := range map[string]struct {
			author bool
			role   participant.Role
		}{"author": {true, participant.RoleParticipant}, "admin": {false, participant.RoleAdmin}} {
			t.Run(name, func(t *testing.T) {
				s := newTestHandlerSet()
				e := newResultsEvent()
				s.eventRepo.addEvent(e)
				sc := storedWithExclusion(s, e.ID)
				id := uuid.New()
				if viewer.author {
					id = e.AuthorID
				}

				data, _ := storedResultsAs(t, s, e.ID, id, viewer.role)

				assert.EqualValues(t, 6, data["total_votes"])
				global := data["global_ranking"].([]interface{})
				require.Len(t, global, 4)
				assert.EqualValues(t, 3, global[2].(map[string]interface{})["global_rank"])
				ranking := data["adjusted_ranking"].([]interface{})
				require.Len(t, ranking, 4)
				assert.Equal(t, true, ranking[2].(map[string]interface{})["unevaluated"])
				assert.Equal(t, sc.unv.AttachmentID.String(), ranking[2].(map[string]interface{})["attachment_id"])
				assert.Equal(t, true, ranking[3].(map[string]interface{})["excluded"])
				assert.Equal(t, "non_evaluator", ranking[3].(map[string]interface{})["adjustment_reason"])
				assert.EqualValues(t, 3, ranking[0].(map[string]interface{})["adjustment"])
			})
		}
	})
}

func TestGetVotingStatistics_OnlyTheAuthorAndAdmins(t *testing.T) {
	t.Run("[VOT-10][DEC-29][EVE-E20][ACC-E13] the voting progress, its counts and who sent their ranking are only for the event author and the admins", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newVotingEvent()
		s.eventRepo.addEvent(e)
		users := addParticipants(s, e.ID, 2)
		sent := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{uuid.New()})
		sent.MarkCompleted()
		pending := vote.NewAssignment(e.ID, users[1].ID, []uuid.UUID{uuid.New()})
		s.voteRepo.assignments[sent.ID.String()] = sent
		s.voteRepo.assignments[pending.ID.String()] = pending

		// The route as cmd/api mounts it: session required, then the event's owner or an admin.
		serve := func(userID uuid.UUID, role participant.Role) *httptest.ResponseRecorder {
			router := gin.New()
			router.GET("/events/:event_id/voting-statistics",
				func(c *gin.Context) {
					if userID != uuid.Nil {
						c.Set("user_id", userID.String())
						c.Set("user_role", role)
					}
				},
				auth.RequireEventOwner(s.eventRepo),
				s.handler.GetVotingStatistics)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events/"+e.ID.String()+"/voting-statistics", nil))
			return w
		}

		for name, v := range map[string]struct {
			id   uuid.UUID
			role participant.Role
			code int
		}{
			"visitor without a session":  {uuid.Nil, "", http.StatusUnauthorized},
			"another account":            {uuid.New(), participant.RoleParticipant, http.StatusForbidden},
			"a participant of the event": {users[0].ID, participant.RoleParticipant, http.StatusForbidden},
		} {
			t.Run(name, func(t *testing.T) {
				w := serve(v.id, v.role)
				require.Equal(t, v.code, w.Code, w.Body.String())
				for _, key := range []string{"total_votes", "completed_assignments", "participant_voting_status", "completion_rate"} {
					assert.NotContains(t, w.Body.String(), key)
				}
			})
		}
		for name, v := range map[string]struct {
			id   uuid.UUID
			role participant.Role
		}{"author": {e.AuthorID, participant.RoleParticipant}, "admin": {uuid.New(), participant.RoleAdmin}} {
			t.Run(name, func(t *testing.T) {
				w := serve(v.id, v.role)
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())
				data := jsonBody(t, w)["data"].(map[string]interface{})
				assert.EqualValues(t, 2, data["total_assignments"])
				assert.EqualValues(t, 1, data["completed_assignments"])
				assert.InDelta(t, 0.5, data["completion_rate"], 1e-9)
				status := data["participant_voting_status"].(map[string]interface{})
				assert.Equal(t, true, status[users[0].ID.String()])
				assert.Equal(t, false, status[users[1].ID.String()])
			})
		}
	})
}
