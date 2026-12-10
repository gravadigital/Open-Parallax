package handlers

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// publicUnrankedKeys are the only fields a proposal without a position in G′ carries for whoever does not
// see the detail of the adjustments: nothing tells an excluded proposal from an unevaluated one.
var publicUnrankedKeys = []string{"attachment_id", "filename", "participant_id", "participant_name", "adjusted_rank"}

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

func TestGetStoredResults_ExcludedLooksUnevaluatedToWhoeverDoesNotSeeTheDetail(t *testing.T) {
	t.Run("[RES-05][DEC-28][DEC-27] a visitor and another participant get only G′, and an excluded proposal comes last exactly like an unevaluated one, only without position", func(t *testing.T) {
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

				assert.NotContains(t, data, "global_ranking", "G is not public (DEC-27)")
				for _, word := range []string{"excluded", "unevaluated", "non_evaluator", "adjustment", "global_rank"} {
					assert.NotContains(t, raw, `"`+word, "the public results carry %q", word)
				}
				assert.EqualValues(t, 4, data["total_participants"], "the totals stay")
				assert.EqualValues(t, 6, data["total_votes"], "the totals stay")

				ranking := data["adjusted_ranking"].([]interface{})
				require.Len(t, ranking, 4)
				first := ranking[0].(map[string]interface{})
				second := ranking[1].(map[string]interface{})
				assert.Equal(t, sc.good.AttachmentID.String(), first["attachment_id"])
				assert.EqualValues(t, 1, first["adjusted_rank"])
				assert.EqualValues(t, 0.75, first["mbc_score"])
				assert.EqualValues(t, 2, first["vote_count"])
				assert.EqualValues(t, 1.5, first["average_rank"])
				assert.Equal(t, sc.other.AttachmentID.String(), second["attachment_id"])
				assert.EqualValues(t, 2, second["adjusted_rank"])

				// Without position, in an order that does not depend on why: by proposal.
				third := ranking[2].(map[string]interface{})
				fourth := ranking[3].(map[string]interface{})
				assert.Equal(t, sc.excluded.AttachmentID.String(), third["attachment_id"])
				assert.Equal(t, sc.unv.AttachmentID.String(), fourth["attachment_id"])
				for _, row := range []map[string]interface{}{third, fourth} {
					assert.ElementsMatch(t, publicUnrankedKeys, keysOf(row))
					assert.EqualValues(t, 0, row["adjusted_rank"])
				}
				assert.Equal(t, "Diego", third["participant_name"])
				assert.Equal(t, "salar.pdf", third["filename"])
			})
		}
	})

	t.Run("[RES-05] the owner of an excluded proposal sees theirs complete, and the rest like the public", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newResultsEvent()
		s.eventRepo.addEvent(e)
		sc := storedWithExclusion(s, e.ID)

		data, _ := storedResultsAs(t, s, e.ID, sc.excluded.ParticipantID, participant.RoleParticipant)

		assert.NotContains(t, data, "global_ranking")
		ranking := data["adjusted_ranking"].([]interface{})
		require.Len(t, ranking, 4)
		own := ranking[2].(map[string]interface{})
		assert.Equal(t, sc.excluded.AttachmentID.String(), own["attachment_id"])
		assert.Equal(t, true, own["excluded"])
		assert.Equal(t, true, own["non_evaluator"])
		assert.Equal(t, "non_evaluator", own["adjustment_reason"])
		assert.EqualValues(t, 3, own["global_rank"])
		assert.EqualValues(t, 2, own["vote_count"])
		assert.ElementsMatch(t, publicUnrankedKeys, keysOf(ranking[3].(map[string]interface{})))
		assert.NotContains(t, ranking[0].(map[string]interface{}), "adjustment")
	})

	t.Run("[RES-05] the event author and the admins see G and why each proposal has no position", func(t *testing.T) {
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

func TestGetVotingStatistics_WhoSentTheirRankingOnlyForTheAuthorAndAdmins(t *testing.T) {
	t.Run("[VOT-10][DEC-27] who sent their ranking is seen only by the event author and the admins; everyone else gets the progress without it", func(t *testing.T) {
		s := newTestHandlerSet()
		e := newVotingEvent()
		s.eventRepo.addEvent(e)
		users := addParticipants(s, e.ID, 2)
		sent := vote.NewAssignment(e.ID, users[0].ID, []uuid.UUID{uuid.New()})
		sent.MarkCompleted()
		pending := vote.NewAssignment(e.ID, users[1].ID, []uuid.UUID{uuid.New()})
		s.voteRepo.assignments[sent.ID.String()] = sent
		s.voteRepo.assignments[pending.ID.String()] = pending

		viewers := []struct {
			name  string
			id    uuid.UUID
			role  participant.Role
			shown bool
		}{
			{"visitor", uuid.Nil, "", false},
			{"another account", uuid.New(), participant.RoleParticipant, false},
			{"a participant of the event", users[0].ID, participant.RoleParticipant, false},
			{"author", e.AuthorID, participant.RoleParticipant, true},
			{"admin", uuid.New(), participant.RoleAdmin, true},
		}
		for _, v := range viewers {
			t.Run(v.name, func(t *testing.T) {
				w := performAs(t, http.MethodGet, s.handler.GetVotingStatistics, eventParamsByID(e.ID), "", nil, v.id, v.role)
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())
				data := jsonBody(t, w)["data"].(map[string]interface{})
				assert.EqualValues(t, 2, data["total_assignments"])
				assert.EqualValues(t, 1, data["completed_assignments"])
				assert.InDelta(t, 0.5, data["completion_rate"], 1e-9)
				if !v.shown {
					assert.NotContains(t, data, "participant_voting_status")
					return
				}
				status := data["participant_voting_status"].(map[string]interface{})
				assert.Equal(t, true, status[users[0].ID.String()])
				assert.Equal(t, false, status[users[1].ID.String()])
			})
		}
	})
}
