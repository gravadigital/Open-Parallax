package handlers

import (
	"mime"
	"net/http"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// nameOfLength builds a name of exactly n characters (runes) ending in ".txt", made of a
// two-byte letter so that characters and bytes differ.
func nameOfLength(n int) string {
	return strings.Repeat("ñ", n-len(".txt")) + ".txt"
}

func TestUploadAttachment_Filename(t *testing.T) {
	t.Run("[INS-05] the name is stored without its leading and trailing spaces, and that name is answered, listed and downloaded", func(t *testing.T) {
		s, params, e := uploadScenario()
		w, c := buildMultipartUpload(t, params, "  propuesta final.pdf \t", attachment.TypePDF, pdfContent)

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Equal(t, "propuesta final.pdf", jsonBody(t, w)["data"].(map[string]interface{})["filename"])
		stored, _ := s.attachmentRepo.GetByEventID(e.ID.String())
		require.Len(t, stored, 1)
		assert.Equal(t, "propuesta final.pdf", stored[0].OriginalName)
		assert.True(t, strings.HasSuffix(stored[0].Filename, ".pdf"), "the storage name keeps the trimmed extension: %q", stored[0].Filename)

		owner := stored[0].ParticipantID
		lw, lc := newAuthedTestContext(http.MethodGet, gin.Params{{Key: "event_id", Value: e.ID.String()}}, owner, participant.RoleParticipant)
		s.handler.GetEventAttachments(lc)
		require.Equal(t, http.StatusOK, lw.Code, lw.Body.String())
		listed := jsonBody(t, lw)["data"].([]interface{})
		require.Len(t, listed, 1)
		assert.Equal(t, "propuesta final.pdf", listed[0].(map[string]interface{})["original_name"])

		s.fileStorage.files[stored[0].FilePath] = pdfContent
		dw, dc := newDownloadTestContext(gin.Params{{Key: "attachment_id", Value: stored[0].ID.String()}}, owner, participant.RoleParticipant)
		s.handler.DownloadAttachment(dc)
		require.Equal(t, http.StatusOK, dw.Code, dw.Body.String())
		assert.Equal(t, `attachment; filename="propuesta final.pdf"`, dw.Header().Get("Content-Disposition"))
	})

	t.Run("[INS-05] a name of 255 characters is accepted, counting characters and not bytes", func(t *testing.T) {
		s, params, e := uploadScenario()
		name := nameOfLength(255)
		require.Greater(t, len(name), 255, "the name has more bytes than characters")
		w, c := buildMultipartUpload(t, params, " "+name+" ", attachment.TypeTXT, []byte("texto"))

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		stored, _ := s.attachmentRepo.GetByEventID(e.ID.String())
		require.Len(t, stored, 1)
		assert.Equal(t, name, stored[0].OriginalName)
	})

	for _, tc := range []struct {
		title, name string
	}{
		{"[INS-E11] a name of more than 255 characters is rejected and nothing is stored", nameOfLength(256)},
		{"[INS-E11] a name of about 60 KB is rejected and nothing is stored", strings.Repeat("a", 60*1024) + ".txt"},
		{"[INS-E11] a name that is empty without its leading and trailing spaces is rejected and nothing is stored", "   "},
		{"[INS-E11] a name that contains .. is rejected and nothing is stored", "informe..txt"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			s, params, e := uploadScenario()
			w, c := buildMultipartUpload(t, params, tc.name, attachment.TypeTXT, []byte("texto"))

			s.handler.UploadAttachment(c)

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Equal(t, "INVALID_FILENAME", jsonBody(t, w)["code"])
			assert.Empty(t, s.fileStorage.files)
			stored, _ := s.attachmentRepo.GetByEventID(e.ID.String())
			assert.Empty(t, stored)
		})
	}
}

func TestUploadAttachment_DebugLogCarriesNoFilename(t *testing.T) {
	t.Run("[INS-E11] at debug level the received file is logged by the length of its name, not the name", func(t *testing.T) {
		s, params, _ := uploadScenario()
		logs := &logCapture{}
		s.handler.log = log.New(logs)
		s.handler.log.SetLevel(log.DebugLevel)
		name := strings.Repeat("x", 60*1024) + ".txt"
		w, c := buildMultipartUpload(t, params, name, attachment.TypeTXT, []byte("texto"))

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Contains(t, logs.String(), "file received")
		assert.Contains(t, logs.String(), "filename_length=61444")
		assert.NotContains(t, logs.String(), "xxxxxxxxxx")
	})
}

func TestProposalsStoredBefore_Filename(t *testing.T) {
	for _, name := range []string{" con espacios.txt  ", strings.Repeat("a", 60*1024) + ".txt"} {
		t.Run("[742-AC-01] a proposal stored before with a long name or with surrounding spaces is listed and downloaded with the name it was stored with", func(t *testing.T) {
			s := newTestAttachmentHandlerSet()
			e, _ := newParticipationStageEvent()
			s.eventRepo.addEvent(e)
			owner := uuid.New()
			att := attachment.NewAttachment(e.ID, owner, "stored", name, "storage-key", attachment.TypeTXT, 5, "")
			s.attachmentRepo.addAttachment(att)
			s.fileStorage.files["storage-key"] = []byte("texto")

			lw, lc := newAuthedTestContext(http.MethodGet, gin.Params{{Key: "event_id", Value: e.ID.String()}}, owner, participant.RoleParticipant)
			s.handler.GetEventAttachments(lc)
			require.Equal(t, http.StatusOK, lw.Code, lw.Body.String())
			listed := jsonBody(t, lw)["data"].([]interface{})
			require.Len(t, listed, 1)
			assert.Equal(t, name, listed[0].(map[string]interface{})["original_name"])

			dw, dc := newDownloadTestContext(gin.Params{{Key: "attachment_id", Value: att.ID.String()}}, owner, participant.RoleParticipant)
			s.handler.DownloadAttachment(dc)
			require.Equal(t, http.StatusOK, dw.Code, dw.Body.String())
			assert.Equal(t, "texto", dw.Body.String())
			_, params, err := mime.ParseMediaType(dw.Header().Get("Content-Disposition"))
			require.NoError(t, err)
			assert.Equal(t, name, params["filename"])
		})
	}
}
