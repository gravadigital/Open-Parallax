//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

// maxProposalBytes is the maximum proposal size of the stack under test (MAX_FILE_SIZE).
const maxProposalBytes = 10 * 1024 * 1024

var pngProposal = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)

// The api recognizes the type of a proposal in its content, cuts an upload over the maximum size
// without receiving the rest, and serves every download as an attachment it cannot reinterpret.
func TestProposalFile(t *testing.T) {
	organizer := signUp(t, "Organizadora")
	eventID := createEvent(t, organizer)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	p := participantSignUp(t, "Participante")
	registerIn(t, eventID, p)

	t.Run("[INS-11][INS-E11] content that is not the declared type is rejected", func(t *testing.T) {
		r := send(t, fileUploadRequest(t, eventID, p, "informe.pdf", "application/pdf",
			bytes.NewReader([]byte("<html><script>alert(1)</script></html>"))), p.Token)
		expect(t, r, http.StatusBadRequest, "upload html declared as pdf")
		if code := str(r.Body, "code"); code != "INVALID_FILE_TYPE" {
			t.Fatalf("code %q, want INVALID_FILE_TYPE: %s", code, r.Raw)
		}
		if got := str(r.Body, "received_type"); got != "application/pdf" {
			t.Fatalf("received_type %q, want the declared application/pdf", got)
		}
		if got := str(r.Body, "detected_type"); got != "text/plain" {
			t.Fatalf("detected_type %q, want text/plain", got)
		}
	})

	t.Run("[INS-E10] a file over the maximum is rejected with its size", func(t *testing.T) {
		content := make([]byte, maxProposalBytes+1)
		copy(content, pngProposal)
		r := send(t, fileUploadRequest(t, eventID, p, "grande.png", "image/png", bytes.NewReader(content)), p.Token)
		expect(t, r, http.StatusBadRequest, "upload a file of the maximum plus one byte")
		if code := str(r.Body, "code"); code != "FILE_TOO_LARGE" {
			t.Fatalf("code %q, want FILE_TOO_LARGE: %s", code, r.Raw)
		}
		if got := field(r.Body, "received_size"); got != float64(maxProposalBytes+1) {
			t.Fatalf("received_size %v, want %d", got, maxProposalBytes+1)
		}
		if got := str(r.Body, "max_size"); got != fmt.Sprintf("%d bytes", maxProposalBytes) {
			t.Fatalf("max_size %q", got)
		}
	})

	t.Run("[INS-E10] an upload that announces more than the limit is rejected without receiving its body", func(t *testing.T) {
		announced := int64(50 * 1024 * 1024)
		body := &countingReader{r: io.LimitReader(zeros{}, announced)}
		req, err := http.NewRequest(http.MethodPost,
			fmt.Sprintf("%s/api/v1/events/%s/participant/%s/attachment", apiURL, eventID, p.ID), body)
		if err != nil {
			t.Fatal(err)
		}
		req.ContentLength = announced
		req.Header.Set("Content-Type", "multipart/form-data; boundary=e2e")
		// As curl does with a large body: the client waits for the server before sending it.
		req.Header.Set("Expect", "100-continue")
		r := send(t, req, p.Token)
		expect(t, r, http.StatusBadRequest, "upload announcing 50 MB")
		if code := str(r.Body, "code"); code != "FILE_TOO_LARGE" {
			t.Fatalf("code %q, want FILE_TOO_LARGE: %s", code, r.Raw)
		}
		if got := field(r.Body, "received_size"); got != float64(announced) {
			t.Fatalf("received_size %v, want the announced %d", got, announced)
		}
		if body.read > 0 {
			t.Fatalf("the client sent %d bytes of the body; the api should refuse it before", body.read)
		}
	})

	t.Run("[INS-E11] a name of more than 255 characters, or empty without its spaces, is rejected", func(t *testing.T) {
		for _, filename := range []string{strings.Repeat("ñ", 252) + ".png", strings.Repeat("a", 60*1024) + ".png", "   "} {
			r := send(t, fileUploadRequest(t, eventID, p, filename, "image/png", bytes.NewReader(pngProposal)), p.Token)
			expect(t, r, http.StatusBadRequest, fmt.Sprintf("upload with a name of %d characters", utf8.RuneCountInString(filename)))
			if code := str(r.Body, "code"); code != "INVALID_FILENAME" {
				t.Fatalf("code %q, want INVALID_FILENAME: %s", code, r.Raw)
			}
		}
	})

	t.Run("[INS-05] a name of 255 characters is stored without its surrounding spaces, and listed and downloaded with it", func(t *testing.T) {
		other := participantSignUp(t, "Otra participante")
		registerIn(t, eventID, other)
		trimmed := strings.Repeat("ñ", 251) + ".png"
		r := send(t, fileUploadRequest(t, eventID, other, "  "+trimmed+" ", "image/png", bytes.NewReader(pngProposal)), other.Token)
		expect(t, r, http.StatusCreated, "upload with a name of 255 characters and surrounding spaces")
		if got := str(r.Body, "data", "filename"); got != trimmed {
			t.Fatalf("filename %q, want the trimmed name", got)
		}
		id := str(r.Body, "data", "id")
		list := do(t, http.MethodGet, "/api/v1/events/"+eventID+"/attachments", other.Token, nil)
		expect(t, list, http.StatusOK, "list own proposal")
		if got := str(field(list.Body, "data").([]any)[0], "original_name"); got != trimmed {
			t.Fatalf("listed original_name %q, want the trimmed name", got)
		}
		dl := do(t, http.MethodGet, "/api/v1/attachments/"+id+"/download", other.Token, nil)
		expect(t, dl, http.StatusOK, "download own proposal")
		if _, params, err := mime.ParseMediaType(dl.Header.Get("Content-Disposition")); err != nil || params["filename"] != trimmed {
			t.Fatalf("Content-Disposition %q (%v), want the trimmed name", dl.Header.Get("Content-Disposition"), err)
		}
	})

	name := `informe "final"; año 2026.png`
	var id string
	t.Run("[INS-11] the recognized type is the one stored", func(t *testing.T) {
		r := send(t, fileUploadRequest(t, eventID, p, name, "image/png", bytes.NewReader(pngProposal)), p.Token)
		expect(t, r, http.StatusCreated, "upload a png")
		id = str(r.Body, "data", "id")
		if got := str(r.Body, "data", "mime_type"); got != "image/png" {
			t.Fatalf("mime_type %q, want image/png", got)
		}
	})

	t.Run("[INS-12] the download is an attachment with the stored type, nosniff and the escaped name", func(t *testing.T) {
		if id == "" {
			t.Skip("the upload failed")
		}
		for _, who := range []user{p, organizer} {
			dl := do(t, http.MethodGet, "/api/v1/attachments/"+id+"/download", who.Token, nil)
			expect(t, dl, http.StatusOK, "download as "+who.Email)
			if !bytes.Equal(dl.Raw, pngProposal) {
				t.Fatalf("downloaded content differs")
			}
			if got := dl.Header.Get("Content-Type"); got != "image/png" {
				t.Fatalf("Content-Type %q, want image/png", got)
			}
			if got := dl.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("X-Content-Type-Options %q, want nosniff", got)
			}
			disposition, params, err := mime.ParseMediaType(dl.Header.Get("Content-Disposition"))
			if err != nil {
				t.Fatalf("Content-Disposition %q: %v", dl.Header.Get("Content-Disposition"), err)
			}
			if disposition != "attachment" || params["filename"] != name {
				t.Fatalf("Content-Disposition %q: got %q %q, want attachment %q", dl.Header.Get("Content-Disposition"), disposition, params["filename"], name)
			}
		}
	})
}

// fileUploadRequest builds the multipart upload of a proposal with the declared type.
func fileUploadRequest(t *testing.T, eventID string, participant user, filename, contentType string, content io.Reader) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreatePart(map[string][]string{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="file"; filename=%q`, filename)},
		"Content-Type":        {contentType},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, content); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	req, _ := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/v1/events/%s/participant/%s/attachment", apiURL, eventID, participant.ID), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// countingReader counts how many bytes of a request body the client sent.
type countingReader struct {
	r    io.Reader
	read int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read += int64(n)
	return n, err
}
