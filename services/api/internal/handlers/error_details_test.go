package handlers

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Error responses never carry the text of an internal error (NFR-04): the database, the
// storage, the libraries. The text goes to the log; the client gets the code and a fixed
// message. The validation detail of the request (ACC-E1) stays.

// internalText is what a database or a library says when it fails: it must never reach a
// response.
const internalText = `pq: insert or update on table "assignments" violates foreign key constraint`

func assertNoInternalText(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	body := jsonBody(t, w)
	assert.NotContains(t, body, "details", "an internal failure answers without details: %s", w.Body.String())
	assert.NotContains(t, w.Body.String(), internalText)
}

func leakVotingSetup(t *testing.T, stage event.Stage) (*testHandlerSet, *event.Event) {
	t.Helper()
	s := newTestHandlerSet()
	e := newParticipationEvent()
	e.Stage = stage
	s.eventRepo.addEvent(e)
	users := addParticipants(s, e.ID, 3)
	addAttachments(s, e.ID, users)
	s.configRepo.byEvent[e.ID.String()] = &vote.VotingConfiguration{
		ID: uuid.New(), EventID: e.ID, AttachmentsPerEvaluator: 2,
		QualityGoodThreshold: 0.7, QualityBadThreshold: 0.45, AdjustmentMagnitude: 1, MinEvaluationsPerFile: 1,
	}
	return s, e
}

func TestInternalFailures_AnswerWithoutTheInternalText(t *testing.T) {
	t.Run("[NFR-04][652-AC-01][VOT-E20] saving the voting configuration fails: DB_SAVE_ERROR without the database text", func(t *testing.T) {
		s, e := leakVotingSetup(t, event.StageParticipation)
		delete(s.configRepo.byEvent, e.ID.String())
		s.configRepo.createErr = errors.New(internalText)

		w := performRequest(t, http.MethodPost, s.handler.CreateVotingConfiguration,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "",
			map[string]interface{}{"attachments_per_evaluator": 2, "min_evaluations_per_file": 1, "adjustment_magnitude": 1})

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "DB_SAVE_ERROR", jsonBody(t, w)["code"])
		assertNoInternalText(t, w)
	})

	t.Run("[NFR-04][652-AC-01][VOT-E20] saving an assignment fails: DB_SAVE_ERROR without the database text", func(t *testing.T) {
		s, e := leakVotingSetup(t, event.StageVoting)
		s.voteRepo.createAssignmentErr = errors.New(internalText)

		w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "DB_SAVE_ERROR", jsonBody(t, w)["code"])
		assertNoInternalText(t, w)
	})

	t.Run("[NFR-04][652-AC-01][VOT-E20] generating the assignments fails reading a proposal: GENERATION_FAILED without the database text", func(t *testing.T) {
		s, e := leakVotingSetup(t, event.StageVoting)
		s.attachmentRepo.getByIDErr = errors.New(internalText)

		w := performRequest(t, http.MethodPost, s.handler.GenerateAssignments,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "GENERATION_FAILED", jsonBody(t, w)["code"])
		assertNoInternalText(t, w)
	})

	t.Run("[NFR-04][652-AC-01][RES-E5] recalculating the results fails: 500 without the database text", func(t *testing.T) {
		s, e := leakVotingSetup(t, event.StageResult)
		s.voteRepo.getAssignmentsErr = errors.New(internalText)

		w := performRequest(t, http.MethodPost, s.handler.GetDistributedResults,
			gin.Params{{Key: "event_id", Value: e.ID.String()}}, "", nil)

		require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
		assert.Equal(t, "Failed to calculate results", jsonBody(t, w)["error"])
		assertNoInternalText(t, w)
	})

	t.Run("[NFR-04][652-AC-01][INS-E8] an upload without a file: NO_FILE without the library text", func(t *testing.T) {
		s := newTestAttachmentHandlerSet()
		e, _ := newParticipationStageEvent()
		s.eventRepo.addEvent(e)
		p := participant.NewParticipant("P", "One", "p@example.com")
		s.userRepo.addUser(p)
		s.eventRepo.byParticipant[p.ID.String()] = []*event.Event{e}

		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		require.NoError(t, writer.WriteField("description", "no file part"))
		require.NoError(t, writer.Close())
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/test", body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		c.Request = req
		c.Params = gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "NO_FILE", jsonBody(t, w)["code"])
		assert.NotContains(t, jsonBody(t, w), "details")
		assert.NotContains(t, w.Body.String(), "http: no such file")
	})
}

func TestInvalidPassword_AnswersWithAFixedMessage(t *testing.T) {
	tooLong := strings.Repeat("p", 73)

	t.Run("[NFR-04][652-AC-01][ACC-E2] creating the account with a password over 72 bytes: INVALID_PASSWORD without the library text", func(t *testing.T) {
		s := newTestUserHandlerSet()
		w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
			map[string]interface{}{"name": "Ana", "email": "ana@example.com", "password": tooLong})

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "INVALID_PASSWORD", body["code"])
		assert.Equal(t, invalidPasswordMessage, body["error"])
		assert.NotContains(t, w.Body.String(), "bcrypt")
	})

	t.Run("[NFR-04][652-AC-01][ACC-E2] defining the password with the link, over 72 bytes: INVALID_PASSWORD without the library text", func(t *testing.T) {
		s := newTestUserHandlerSet()
		u := participant.NewParticipant("Ana", "User", "ana@example.com")
		token, err := u.GeneratePasswordResetToken()
		require.NoError(t, err)
		s.userRepo.addUser(u)
		s.userRepo.resetTokenIndex[participant.HashPasswordResetToken(token)] = u

		w := performRequest(t, http.MethodPost, s.handler.ResetPassword, nil, "",
			map[string]interface{}{"token": token, "password": tooLong})

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "INVALID_PASSWORD", body["code"])
		assert.Equal(t, invalidPasswordMessage, body["error"])
		assert.NotContains(t, w.Body.String(), "bcrypt")
	})
}

func TestValidationDetail_Stays(t *testing.T) {
	t.Run("[NFR-04][652-AC-01][ACC-E1] a payload that fails validation still answers the detail of each field", func(t *testing.T) {
		s := newTestUserHandlerSet()
		w := performRequest(t, http.MethodPost, s.handler.CreateUser, nil, "",
			map[string]interface{}{"name": "Ana", "email": "not-an-email", "password": "short"})

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "INVALID_PAYLOAD", body["code"])
		details, _ := body["details"].(string)
		assert.Contains(t, details, "Email")
		assert.Contains(t, details, "Password")
	})
}
