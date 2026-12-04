package email

import (
	"testing"

	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/stretchr/testify/assert"
)

func TestReminderTemplates(t *testing.T) { // TS-65
	name := "Semana de la Ciencia"
	assert.Contains(t, fileReminderSubject(name), "«Semana de la Ciencia»")
	assert.Contains(t, voteReminderSubject(name), "«Semana de la Ciencia»")
	assert.Contains(t, fileReminderBody(name, "2026-11-15"), "2026-11-15")
	assert.Contains(t, voteReminderBody(name, "2026-12-01"), "2026-12-01")
	assert.NotContains(t, fileReminderBody(name, ""), "Fecha estimada")
	assert.NotContains(t, voteReminderBody(name, ""), "Fecha estimada")

	for _, text := range []string{
		fileReminderSubject(name), fileReminderBody(name, "2026-11-15"),
		voteReminderSubject(name), voteReminderBody(name, "2026-12-01"),
	} {
		for _, voseo := range []string{"Ingresá", "tenés", "podés", "Hacé"} {
			assert.NotContains(t, text, voseo)
		}
	}
}

func TestReminderEmailsAreNoOpWhenDisabledOrEmpty(t *testing.T) { // TS-65
	disabled := NewEmailService(&config.Config{})
	assert.NoError(t, disabled.SendFileReminder("E", "2026-11-15", []string{"p3@example.com"}))
	assert.NoError(t, disabled.SendVoteReminder("E", "2026-12-01", []string{"p3@example.com"}))
	assert.NoError(t, disabled.SendFileReminder("E", "", nil))

	cfg := &config.Config{}
	cfg.Email.Enabled = true
	enabled := NewEmailService(cfg)
	assert.NoError(t, enabled.SendFileReminder("E", "", nil))
	assert.NoError(t, enabled.SendVoteReminder("E", "", []string{}))
}

func TestEmailVerificationTemplate(t *testing.T) {
	t.Run("[NOT-12] the email carries the link, says when it expires and that whoever did not create the account ignores it", func(t *testing.T) {
		assert.Equal(t, "[OpenParallax] Confirma tu email", emailVerificationSubject())
		body := emailVerificationBody("https://web.example/verify-email?token=abc", 24)
		assert.Contains(t, body, "https://web.example/verify-email?token=abc")
		assert.Contains(t, body, "vence en 24 horas")
		assert.Contains(t, body, "Si no creaste una cuenta en OpenParallax, ignora este mensaje.")
		for _, voseo := range []string{"Ingresá", "tenés", "podés", "Hacé", "abrí", "ignorá"} {
			assert.NotContains(t, body, voseo)
		}
	})

	t.Run("[NOT-11] with emails disabled nothing is sent and it is not a failure", func(t *testing.T) {
		disabled := NewEmailService(&config.Config{})
		assert.False(t, disabled.Enabled())
		assert.NoError(t, disabled.SendEmailVerification("ana@example.com", "https://web.example/verify-email?token=abc", 24))
	})

	t.Run("[ACC-E21] with emails enabled, a server that cannot be reached is a failure the caller sees", func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Email.Enabled = true
		cfg.Email.SMTPHost = "127.0.0.1"
		cfg.Email.SMTPPort = "1" // nothing listens there
		assert.Error(t, NewEmailService(cfg).SendEmailVerification("ana@example.com", "https://web.example/verify-email?token=abc", 24))
	})
}
