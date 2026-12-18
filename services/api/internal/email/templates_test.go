package email

import (
	"regexp"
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

func TestTemplatesAreInNeutralSpanish(t *testing.T) {
	t.Run("[663-AC-01] no email subject or body uses voseo nor «inscripto»", func(t *testing.T) {
		name := "Semana de la Ciencia"
		texts := map[string]string{
			"stageChangeSubject":         stageChangeSubject(name, "voting"),
			"stageChangeBody":            stageChangeBody(name, "voting"),
			"cancellationSubject":        cancellationSubject(name),
			"cancellationBody":           cancellationBody(name),
			"estimatedDateChangeSubject": estimatedDateChangeSubject(name, "voting"),
			"estimatedDateChangeBody":    estimatedDateChangeBody(name, "voting", "2026-12-01"),
			"passwordResetSubject":       passwordResetSubject(),
			"passwordResetBody":          passwordResetBody("https://web.example/reset-password?token=abc"),
			"emailVerificationSubject":   emailVerificationSubject(),
			"emailVerificationBody":      emailVerificationBody("https://web.example/verify-email?token=abc", 24),
			"pauseSubject":               pauseSubject(name),
			"pauseBody":                  pauseBody(name),
			"fileReminderSubject":        fileReminderSubject(name),
			"fileReminderBody":           fileReminderBody(name, "2026-11-15"),
			"voteReminderSubject":        voteReminderSubject(name),
			"voteReminderBody":           voteReminderBody(name, "2026-12-01"),
		}
		// Word boundaries by hand: \b in Go only knows ASCII letters and misses «Ingresá».
		regional := regexp.MustCompile(`(?i)(?:^|\P{L})(ingresá|tenés|podés|hacé|comunicate|ignorá|abrí|querés|sos|vos|inscript[oa]s?)(?:\P{L}|$)`)
		for template, text := range texts {
			var found []string
			for _, m := range regional.FindAllStringSubmatch(text, -1) {
				found = append(found, m[1])
			}
			assert.Empty(t, found, template)
		}
	})

	t.Run("[663-AC-01] the emails say it in neutral Spanish", func(t *testing.T) {
		assert.Contains(t, stageChangeBody("E", "voting"), "Ingresa a OpenParallax para ver los detalles y próximos pasos.")
		assert.Contains(t, cancellationBody("E"), "Si tienes preguntas, comunícate con el organizador del evento.")
		assert.Contains(t, estimatedDateChangeBody("E", "voting", "2026-12-01"), "Ingresa a OpenParallax para ver los detalles.")
		assert.Contains(t, pauseBody("E"), "Ingresa a OpenParallax para más información.")
		reset := passwordResetBody("https://web.example/reset-password?token=abc")
		assert.Contains(t, reset, "Haz clic en el siguiente enlace para crear una nueva contraseña (válido por 1 hora):")
		assert.Contains(t, reset, "Si no solicitaste este cambio, puedes ignorar este mensaje.")
	})
}

func TestInvitationTemplate(t *testing.T) {
	t.Run("[NOT-13] the invitation names the event, its organizer, the estimated close of the registration and the event's common link, and says to enter with an account of that email", func(t *testing.T) {
		assert.Equal(t, "[OpenParallax] Te invitaron al evento «Semana de la Ciencia»", invitationSubject("Semana de la Ciencia"))
		body := invitationBody("Semana de la Ciencia", "Club de Astronomía", "2026-12-30", "https://web.example/events/abc")
		assert.Contains(t, body, "«Semana de la Ciencia»")
		assert.Contains(t, body, "Club de Astronomía")
		assert.Contains(t, body, "2026-12-30")
		assert.Contains(t, body, "https://web.example/events/abc")
		assert.Contains(t, body, "cuenta de este email")
		assert.NotContains(t, body, "#invite=", "never the invitation link (DEC-57)")
		for _, voseo := range []string{"Ingresá", "tenés", "podés", "entrá", "creá"} {
			assert.NotContains(t, body, voseo)
		}
	})

	t.Run("[NOT-11] with emails disabled nothing is sent and every invitation stays pending", func(t *testing.T) {
		disabled := NewEmailService(&config.Config{})
		assert.Equal(t, []string{"a@example.com"}, disabled.SendInvitations("E", "", "", "https://web.example/events/abc", []string{"a@example.com"}))
	})
}
