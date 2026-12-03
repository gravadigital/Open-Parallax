package email

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// injectedName is an event name that tries to end the Subject header and add a
// header and a body of its own.
const injectedName = "Feria\r\nBcc: victima@example.com\nX-Injected: yes\r\n\r\nCuerpo falso"

// headersOf splits a message into its header lines and its body.
func headersOf(t *testing.T, msg string) ([]string, string) {
	t.Helper()
	head, body, found := strings.Cut(msg, "\r\n\r\n")
	require.True(t, found, "the message has no blank line between headers and body")
	return strings.Split(head, "\r\n"), body
}

func TestEventNameCannotInjectHeadersIntoTheSubject(t *testing.T) {
	const sanitized = "Feria Bcc: victima@example.com X-Injected: yes Cuerpo falso"
	cases := []struct {
		name    string
		subject string
		want    string
	}{
		{"[NOT-01] stage change", stageChangeSubject(injectedName, "voting"),
			"[OpenParallax] El evento «" + sanitized + "» avanzó a la etapa Votación"},
		{"[NOT-02] cancellation", cancellationSubject(injectedName),
			"[OpenParallax] El evento «" + sanitized + "» fue cancelado"},
		{"[NOT-03] pause", pauseSubject(injectedName),
			"[OpenParallax] El evento «" + sanitized + "» fue pausado"},
		{"[NOT-04] estimated date change", estimatedDateChangeSubject(injectedName, "voting"),
			"[OpenParallax] Cambio de fecha estimada en el evento «" + sanitized + "»"},
		{"[NOT-08] proposal reminder", fileReminderSubject(injectedName),
			"[OpenParallax] Falta tu propuesta en el evento «" + sanitized + "»"},
		{"[NOT-09] ranking reminder", voteReminderSubject(injectedName),
			"[OpenParallax] Falta tu ranking en el evento «" + sanitized + "»"},
	}
	for _, c := range cases {
		t.Run(c.name+" email keeps the event name inside a single Subject header", func(t *testing.T) {
			body := "Hola,\n\nTexto del aviso.\n"
			headers, gotBody := headersOf(t, buildMessage("OpenParallax <no-reply@example.com>", "p@example.com", c.subject, body))

			assert.Equal(t, []string{
				"From: OpenParallax <no-reply@example.com>",
				"To: p@example.com",
				"Subject: " + c.want,
				"MIME-Version: 1.0",
				"Content-Type: text/plain; charset=UTF-8",
			}, headers)
			assert.Equal(t, body, gotBody)
		})
	}
}

func TestHeaderValue(t *testing.T) {
	t.Run("[NOT-02] a value without control characters is kept as it is", func(t *testing.T) {
		assert.Equal(t, "Semana de la Ciencia «2026»\tñ", headerValue("Semana de la Ciencia «2026»\tñ"))
	})
	t.Run("[NOT-02] each run of line breaks or other control characters becomes one space", func(t *testing.T) {
		assert.Equal(t, "a b c d e", headerValue("a\r\nb\nc\rd\x00\x0b\u0085e"))
		assert.Equal(t, " a ", headerValue("\r\na\r\n"))
	})
}
