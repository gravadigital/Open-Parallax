package handlers

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Contents of each allowed type, built the way the real formats start (INS-11).
var (
	pngContent  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	jpegContent = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("JFIF image bytes")...)
	pdfContent  = []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj\n<<>>\nendobj\n")
)

// webpContent is a WebP of the given size.
func webpContent(size int) []byte {
	out := make([]byte, size)
	copy(out, "RIFF\x24\x00\x00\x00WEBPVP8 ")
	return out
}

// docxContent is a minimal Word package: a ZIP whose content index declares a Word document.
func docxContent(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("[Content_Types].xml")
	require.NoError(t, err)
	_, err = f.Write([]byte(`<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

// uploadScenario is an event in participation with one registered participant.
func uploadScenario() (*testAttachmentHandlerSet, gin.Params, *event.Event) {
	s := newTestAttachmentHandlerSet()
	e, _ := newParticipationStageEvent()
	s.eventRepo.addEvent(e)
	p := participant.NewParticipant("P", "One", "p@example.com")
	s.userRepo.addUser(p)
	s.eventRepo.byParticipant[p.ID.String()] = []*event.Event{e}
	return s, gin.Params{{Key: "event_id", Value: e.ID.String()}, {Key: "participant_id", Value: p.ID.String()}}, e
}

// countingReader counts how many bytes of the request body the server read.
type countingReader struct {
	r    io.Reader
	read int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += int64(n)
	return n, err
}

func TestUploadAttachment_TypeByContent(t *testing.T) {
	t.Run("[INS-11] the type is recognized in the content, and it is the one stored and answered", func(t *testing.T) {
		s, params, e := uploadScenario()
		w, c := buildMultipartUpload(t, params, "propuesta.docx", attachment.TypeDOCX, docxContent(t))

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		assert.Equal(t, attachment.TypeDOCX, jsonBody(t, w)["data"].(map[string]interface{})["mime_type"])
		stored, _ := s.attachmentRepo.GetByEventID(e.ID.String())
		require.Len(t, stored, 1)
		assert.Equal(t, attachment.TypeDOCX, stored[0].MimeType)
		assert.Equal(t, attachment.TypeDOCX, s.fileStorage.contentTypes[stored[0].FilePath], "the storage gets the recognized type")
	})

	t.Run("[INS-11][INS-E11] content that is not the declared type is rejected and nothing is stored", func(t *testing.T) {
		s, params, e := uploadScenario()
		w, c := buildMultipartUpload(t, params, "informe.pdf", attachment.TypePDF, []byte("<html><script>alert(1)</script></html>"))

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "INVALID_FILE_TYPE", body["code"])
		assert.Equal(t, attachment.TypePDF, body["received_type"])
		assert.Equal(t, attachment.TypeTXT, body["detected_type"])
		assert.Len(t, body["allowed_types"], 8)
		assert.Empty(t, s.fileStorage.files)
		stored, _ := s.attachmentRepo.GetByEventID(e.ID.String())
		assert.Empty(t, stored)
	})

	t.Run("[INS-11][INS-E11] an image declared as another image is rejected", func(t *testing.T) {
		s, params, _ := uploadScenario()
		w, c := buildMultipartUpload(t, params, "foto.jpg", attachment.TypeJPEG, pngContent)

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Equal(t, "INVALID_FILE_TYPE", jsonBody(t, w)["code"])
		assert.Equal(t, attachment.TypePNG, jsonBody(t, w)["detected_type"])
	})

	t.Run("[INS-11][INS-E11] content of no allowed type is rejected even when an allowed type is declared", func(t *testing.T) {
		s, params, _ := uploadScenario()
		w, c := buildMultipartUpload(t, params, "foto.png", attachment.TypePNG, []byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00"))

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "INVALID_FILE_TYPE", body["code"])
		assert.Nil(t, body["detected_type"], "unrecognized content has no detected type")
		assert.Empty(t, s.fileStorage.files)
	})

	t.Run("[INS-11][INS-E20] an empty file has no content to recognize: only the declared type is checked", func(t *testing.T) {
		s, params, _ := uploadScenario()
		w, c := buildMultipartUpload(t, params, "vacio.pdf", attachment.TypePDF, []byte{})

		s.handler.UploadAttachment(c)

		assert.NotEqual(t, "INVALID_FILE_TYPE", jsonBody(t, w)["code"], w.Body.String())
	})
}

func TestUploadAttachment_SizeCut(t *testing.T) {
	t.Run("[INS-E10] a file over the maximum answers its size when the request fits", func(t *testing.T) {
		s, params, _ := uploadScenario()
		s.handler.config.Upload.MaxFileSize = 1024
		w, c := buildMultipartUpload(t, params, "foto.webp", attachment.TypeWebP, webpContent(1025))

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		body := jsonBody(t, w)
		assert.Equal(t, "FILE_TOO_LARGE", body["code"])
		assert.Equal(t, "1024 bytes", body["max_size"])
		assert.Equal(t, float64(1025), body["received_size"])
		assert.Empty(t, s.fileStorage.files)
	})

	t.Run("[INS-E10] a request that announces more than the maximum plus the form allowance is rejected without reading its body", func(t *testing.T) {
		s, params, _ := uploadScenario()
		s.handler.config.Upload.MaxFileSize = 1024
		announced := int64(1024 + multipartFormAllowance + 1)
		body := &countingReader{r: bytes.NewReader(make([]byte, announced))}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/test", body)
		c.Request.ContentLength = announced
		c.Request.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		c.Params = params

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "FILE_TOO_LARGE", resp["code"])
		assert.Equal(t, float64(announced), resp["received_size"], "it answers the size the request announces")
		assert.Zero(t, body.read, "nothing of the body is read")
	})

	t.Run("[INS-E10] a request that does not announce its size stops being read once it passes the limit", func(t *testing.T) {
		s, params, _ := uploadScenario()
		s.handler.config.Upload.MaxFileSize = 1024
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, err := mw.CreateFormFile("file", "foto.webp")
		require.NoError(t, err)
		_, _ = part.Write(webpContent(4 * 1024 * 1024))
		require.NoError(t, mw.Close())
		body := &countingReader{r: &buf}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/test", body)
		c.Request.ContentLength = -1 // chunked: no announced size
		c.Request.Header.Set("Content-Type", mw.FormDataContentType())
		c.Params = params

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		resp := jsonBody(t, w)
		assert.Equal(t, "FILE_TOO_LARGE", resp["code"])
		_, hasSize := resp["received_size"]
		assert.False(t, hasSize, "no size is announced, so none is answered")
		assert.LessOrEqual(t, body.read, int64(1024+multipartFormAllowance+64*1024), "the rest of the body is not received")
		assert.Empty(t, s.fileStorage.files)
	})

	t.Run("[INS-05][INS-E10] a file of exactly the maximum with the longest description is accepted", func(t *testing.T) {
		s, params, _ := uploadScenario()
		s.handler.config.Upload.MaxFileSize = 64 * 1024
		w, c := buildMultipartUploadWithFields(t, params, strings.Repeat("n", 200)+".webp", attachment.TypeWebP, webpContent(64*1024),
			map[string]string{"description": strings.Repeat("é", 500)})

		s.handler.UploadAttachment(c)

		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	})
}

// downloadOf stores an attachment with the given original name and stored type, and downloads it
// as its owner.
func downloadOf(t *testing.T, originalName, storedType string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	s := newTestAttachmentHandlerSet()
	e, _ := newParticipationStageEvent()
	s.eventRepo.addEvent(e)
	owner := uuid.New()
	att := attachment.NewAttachment(e.ID, owner, "stored", originalName, "storage-key", storedType, int64(len(content)), "")
	s.attachmentRepo.addAttachment(att)
	s.fileStorage.files["storage-key"] = content
	w, c := newDownloadTestContext(gin.Params{{Key: "attachment_id", Value: att.ID.String()}}, owner, participant.RoleParticipant)
	s.handler.DownloadAttachment(c)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return w
}

func TestDownloadAttachment_SafeHeaders(t *testing.T) {
	t.Run("[INS-12] a proposal is served as an attachment, with its stored type and nosniff", func(t *testing.T) {
		w := downloadOf(t, "propuesta.pdf", attachment.TypePDF, pdfContent)

		assert.Equal(t, `attachment; filename="propuesta.pdf"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, attachment.TypePDF, w.Header().Get("Content-Type"))
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	})

	t.Run("[INS-12] every character of the original name arrives as part of the name, without altering the response", func(t *testing.T) {
		for _, name := range []string{
			`informe "final"; año 2026.txt`,
			`a\b.txt`,
			"línea\r\nX-Injected: 1.txt",
			"100% útil;filename=otro.exe.txt",
			"提案.txt",
		} {
			w := downloadOf(t, name, attachment.TypeTXT, []byte("texto"))

			values := w.Header().Values("Content-Disposition")
			require.Len(t, values, 1, name)
			assert.NotContains(t, values[0], "\r", name)
			assert.NotContains(t, values[0], "\n", name)
			assert.Empty(t, w.Header().Get("X-Injected"), name)
			disposition, params, err := mime.ParseMediaType(values[0])
			require.NoError(t, err, name)
			assert.Equal(t, "attachment", disposition, name)
			assert.Equal(t, name, params["filename"], name)
			for _, r := range strings.TrimPrefix(values[0], "attachment") {
				assert.Less(t, r, rune(0x7F), "the header is plain ASCII: %q", values[0])
			}
		}
	})

	t.Run("[INS-12][648-AC-01] a stored type that is not an allowed one is served as generic binary", func(t *testing.T) {
		w := downloadOf(t, "pagina.html", "text/html", []byte("<script>alert(1)</script>"))

		assert.Equal(t, "application/octet-stream", w.Header().Get("Content-Type"))
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
		assert.True(t, strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;"))
	})
}

func TestDownloadAttachment_ProposalsStoredBefore(t *testing.T) {
	t.Run("[648-AC-01] a proposal stored before keeps being downloaded as an attachment with the type it was stored with", func(t *testing.T) {
		// Before #648 the declared type was stored without looking at the content.
		for _, storedType := range []string{attachment.TypePDF, attachment.TypeJPEG, attachment.TypeTXT, attachment.TypeDOCX} {
			content := []byte("contenido subido antes de reconocer el tipo")
			w := downloadOf(t, fmt.Sprintf("vieja.%s", neutralExtensions[storedType]), storedType, content)

			assert.Equal(t, string(content), w.Body.String())
			assert.Equal(t, storedType, w.Header().Get("Content-Type"))
			assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
			assert.True(t, strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;"))
		}
	})
}
