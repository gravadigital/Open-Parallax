package email

import (
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// injectedName is an event name that tries to end the Subject header and add a
// header and a body of its own.
const injectedName = "Feria\r\nBcc: victima@example.com\nX-Injected: yes\r\n\r\nCuerpo falso"

// sentAt is the Date of the messages the tests build.
var sentAt = time.Date(2026, 12, 9, 14, 30, 5, 0, time.FixedZone("ART", -3*60*60))

// testMessage builds a message from OpenParallax to p@example.com.
func testMessage(subject, body string) string {
	return buildMessage("OpenParallax", "no-reply@example.com", "p@example.com", subject, body,
		sentAt, "<0123456789abcdef@example.com>")
}

// parsed reads a message as a mail reader does: its headers, its Subject and its body decoded.
func parsed(t *testing.T, msg string) (mail.Header, string, string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(msg))
	require.NoError(t, err)
	subject, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	require.NoError(t, err)
	require.Equal(t, "quoted-printable", m.Header.Get("Content-Transfer-Encoding"))
	body, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	require.NoError(t, err)
	return m.Header, subject, strings.ReplaceAll(string(body), "\r\n", "\n")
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
			header, subject, gotBody := parsed(t, testMessage(c.subject, body))

			keys := make([]string, 0, len(header))
			for k := range header {
				keys = append(keys, k)
			}
			assert.ElementsMatch(t, []string{"From", "To", "Subject", "Date", "Message-Id",
				"Mime-Version", "Content-Type", "Content-Transfer-Encoding"}, keys)
			assert.Len(t, header["Subject"], 1)
			assert.Equal(t, c.want, subject)
			assert.Equal(t, body, gotBody)
		})
	}
}

func TestMessageFollowsTheEmailStandard(t *testing.T) {
	subject := stageChangeSubject("Semana de la Ciencia y la Tecnología de la Universidad Nacional de Córdoba 2026", "voting")
	body := stageChangeBody("Semana de la Ciencia", "voting") + "\nhttps://web.example/reset-password?token=abc==\n"
	msg := testMessage(subject, body)

	t.Run("[716-AC-01] the message carries the Date it was sent", func(t *testing.T) {
		header, _, _ := parsed(t, msg)
		date, err := header.Date()
		require.NoError(t, err)
		assert.True(t, sentAt.Equal(date), "Date %v, want %v", date, sentAt)
	})

	t.Run("[716-AC-01] the message carries its Message-ID", func(t *testing.T) {
		header, _, _ := parsed(t, msg)
		assert.Equal(t, "<0123456789abcdef@example.com>", header.Get("Message-Id"))
	})

	t.Run("[716-AC-01] the message is ASCII in lines of at most 78 characters, and reads as it was written", func(t *testing.T) {
		for _, line := range strings.Split(msg, "\r\n") {
			assert.LessOrEqual(t, len(line), 78, "line %q", line)
			for _, r := range line {
				assert.Less(t, r, rune(0x80), "non ASCII in line %q", line)
			}
		}
		header, gotSubject, gotBody := parsed(t, msg)
		assert.Equal(t, subject, gotSubject)
		assert.Equal(t, body, gotBody)
		from, err := header.AddressList("From")
		require.NoError(t, err)
		assert.Equal(t, []*mail.Address{{Name: "OpenParallax", Address: "no-reply@example.com"}}, from)
	})

	t.Run("[716-AC-01] a long ASCII subject and one that looks like an encoded word read as they were written", func(t *testing.T) {
		for _, subject := range []string{
			"[OpenParallax] El evento " + strings.Repeat("Feria de Ciencias ", 6) + "fue cancelado",
			"[OpenParallax] El evento =?UTF-8?q?Falso?= fue cancelado",
			"[OpenParallax] Recuperacion de contrasena",
		} {
			msg := testMessage(subject, "x")
			head, _, _ := strings.Cut(msg, "\r\n\r\n")
			for _, line := range strings.Split(head, "\r\n") {
				assert.LessOrEqual(t, len(line), 76, "line %q", line)
			}
			_, got, _ := parsed(t, msg)
			assert.Equal(t, subject, got)
		}
		assert.Contains(t, testMessage("[OpenParallax] Recuperacion de contrasena", "x"),
			"\r\nSubject: [OpenParallax] Recuperacion de contrasena\r\n", "a short ASCII subject is kept as it is")
	})

	t.Run("[716-AC-01] a sender name with accents travels encoded", func(t *testing.T) {
		m := buildMessage("Telescopio Ñandú", "no-reply@example.com", "p@example.com", "Hola", "x",
			sentAt, "<1@example.com>")
		header, _, _ := parsed(t, m)
		from, err := header.AddressList("From")
		require.NoError(t, err)
		assert.Equal(t, []*mail.Address{{Name: "Telescopio Ñandú", Address: "no-reply@example.com"}}, from)
	})

	t.Run("[716-AC-01] each message gets its own Message-ID, on the sender's domain", func(t *testing.T) {
		valid := regexp.MustCompile(`^<[0-9a-f]{32}@example\.com>$`)
		a, b := newMessageID("no-reply@example.com"), newMessageID("no-reply@example.com")
		assert.Regexp(t, valid, a)
		assert.Regexp(t, valid, b)
		assert.NotEqual(t, a, b)
		assert.Regexp(t, `^<[0-9a-f]{32}@localhost>$`, newMessageID("no-reply"))
	})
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

// An SMTP reply that echoes the rejected address reaches the log without it (#646).
func TestRedactRecipient(t *testing.T) {
	t.Run("[646-AC-01] the recipient's address is taken out of the SMTP error", func(t *testing.T) {
		err := redactRecipient(errors.New("550 5.1.1 <Ana@Example.com>: Recipient address rejected: ana@example.com"), "Ana@Example.com")
		assert.Equal(t, "550 5.1.1 <<recipient>>: Recipient address rejected: <recipient>", err.Error())
		assert.NoError(t, redactRecipient(nil, "ana@example.com"))
	})
}
