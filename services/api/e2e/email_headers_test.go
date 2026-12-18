//go:build e2e

package e2e

import (
	"io"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// The emails that reach the mail server carry Date and Message-ID and are ASCII: the subject
// travels as encoded words and reads as it was written (#716).
func TestEmailsFollowTheEmailStandard(t *testing.T) {
	t.Run("[716-AC-01] the cancellation email carries Date and Message-ID and its accented subject travels encoded", testEmailsFollowTheEmailStandard)
}

func testEmailsFollowTheEmailStandard(t *testing.T) {
	organizer := signUp(t, "Organizadora")
	base := unique("Semana de la Ciencia y la Tecnología")
	eventID := createEventNamed(t, organizer, base)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")

	p := participantSignUp(t, "Participante")
	registerIn(t, eventID, p)

	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/cancel", organizer.Token, nil)
	expect(t, r, http.StatusOK, "cancel the event")

	id, _ := mailMessage(t, p.Email, base)
	raw := mailRaw(t, id)
	for _, line := range strings.Split(raw, "\r\n") {
		for _, c := range []byte(line) {
			if c >= 0x80 {
				t.Fatalf("non ASCII line in the email as sent: %q", line)
			}
		}
	}
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("the email does not parse: %v", err)
	}
	sent, err := msg.Header.Date()
	if err != nil {
		t.Fatalf("Date %q: %v", msg.Header.Get("Date"), err)
	}
	if d := time.Since(sent); d < -time.Minute || d > 5*time.Minute {
		t.Fatalf("Date %v is not when the email was sent", sent)
	}
	if mid := msg.Header.Get("Message-Id"); !strings.HasPrefix(mid, "<") || !strings.HasSuffix(mid, ">") || !strings.Contains(mid, "@") {
		t.Fatalf("Message-ID %q", mid)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("Subject %q: %v", msg.Header.Get("Subject"), err)
	}
	if want := "[OpenParallax] El evento «" + base + "» fue cancelado"; subject != want {
		t.Fatalf("Subject %q, want %q", subject, want)
	}
}

// mailRaw returns the Mailpit message id as the api sent it.
func mailRaw(t *testing.T, id string) string {
	t.Helper()
	res, err := httpClient.Get(mailpitURL + "/api/v1/message/" + id + "/raw")
	if err != nil {
		t.Fatalf("mailpit raw: %v", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("mailpit raw: %v", err)
	}
	return string(raw)
}
