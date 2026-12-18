//go:build e2e

package e2e

import (
	"mime"
	"net/http"
	"strings"
	"testing"
)

// An event name with line breaks stays inside the Subject of the emails the participants
// receive: it adds no header and no body of its own (#647).
func TestEventNameCannotInjectEmailHeaders(t *testing.T) {
	t.Run("[NOT-02] the cancellation email keeps an event name with line breaks inside its Subject", testEventNameCannotInjectEmailHeaders)
}

func testEventNameCannotInjectEmailHeaders(t *testing.T) {
	organizer := signUp(t, "Organizadora")
	base := unique("Feria e2e")
	eventID := createEventNamed(t, organizer, base+"\r\nX-Injected: yes\r\n\r\nCuerpo falso")
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")

	p := participantSignUp(t, "Participante")
	r = registerIn(t, eventID, p)

	r = do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/cancel", organizer.Token, nil)
	expect(t, r, http.StatusOK, "cancel the event")

	id, text := mailMessage(t, p.Email, base)
	headers := mailHeaders(t, id)
	if got, ok := headers["X-Injected"]; ok {
		t.Fatalf("the event name added a header: X-Injected %q", got)
	}
	want := "[OpenParallax] El evento «" + base + " X-Injected: yes Cuerpo falso» fue cancelado"
	got := headers["Subject"]
	if len(got) != 1 {
		t.Fatalf("Subject %q, want one", got)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(got[0]); err != nil || subject != want {
		t.Fatalf("Subject %q (decoded %q, %v), want %q", got[0], subject, err, want)
	}
	if strings.HasPrefix(strings.TrimSpace(text), "Cuerpo falso") || !strings.Contains(text, "ha sido cancelado") {
		t.Fatalf("the event name changed the body: %q", text)
	}
}
