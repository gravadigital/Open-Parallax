package email

import "fmt"

func stageChangeSubject(eventName, newStage string) string {
	return fmt.Sprintf("[OpenParallax] El evento «%s» avanzó a la etapa %s", eventName, stageLabel(newStage))
}

func stageChangeBody(eventName, newStage string) string {
	return fmt.Sprintf(`Hola,

Te informamos que el evento «%s» en el que participas ha avanzado a la etapa: %s.

Ingresa a OpenParallax para ver los detalles y próximos pasos.

Saludos,
El equipo de OpenParallax
`, eventName, stageLabel(newStage))
}

func cancellationSubject(eventName string) string {
	return fmt.Sprintf("[OpenParallax] El evento «%s» fue cancelado", eventName)
}

func cancellationBody(eventName string) string {
	return fmt.Sprintf(`Hola,

Lamentamos informarte que el evento «%s» en el que participabas ha sido cancelado.

Si tienes preguntas, comunícate con el organizador del evento.

Saludos,
El equipo de OpenParallax
`, eventName)
}

func estimatedDateChangeSubject(eventName, stage string) string {
	return fmt.Sprintf("[OpenParallax] Cambio de fecha estimada en el evento «%s»", eventName)
}

func estimatedDateChangeBody(eventName, stage, newDate string) string {
	return fmt.Sprintf(`Hola,

Te informamos que la fecha estimada de cierre de la etapa %s del evento «%s» fue actualizada.

Nueva fecha estimada: %s

Ingresa a OpenParallax para ver los detalles.

Saludos,
El equipo de OpenParallax
`, stageLabel(stage), eventName, newDate)
}

func passwordResetSubject() string {
	return "[OpenParallax] Recuperación de contraseña"
}

func passwordResetBody(resetURL string) string {
	return fmt.Sprintf(`Hola,

Recibimos una solicitud para restablecer la contraseña de tu cuenta en OpenParallax.

Haz clic en el siguiente enlace para crear una nueva contraseña (válido por 1 hora):

%s

Si no solicitaste este cambio, puedes ignorar este mensaje. Tu contraseña actual no será modificada.

Saludos,
El equipo de OpenParallax
`, resetURL)
}

func emailVerificationSubject() string {
	return "[OpenParallax] Confirma tu email"
}

func emailVerificationBody(verifyURL string, ttlHours int) string {
	return fmt.Sprintf(`Hola,

Para confirmar tu email en OpenParallax, abre el siguiente enlace (vence en %d horas):

%s

Con el email confirmado puedes inscribirte en los eventos.

Si no creaste una cuenta en OpenParallax, ignora este mensaje.

Saludos,
El equipo de OpenParallax
`, ttlHours, verifyURL)
}

func pauseSubject(eventName string) string {
	return fmt.Sprintf("[OpenParallax] El evento «%s» fue pausado", eventName)
}

func pauseBody(eventName string) string {
	return fmt.Sprintf(`Hola,

Te informamos que el evento «%s» en el que participas ha sido pausado temporalmente.

Durante la pausa no es posible registrarse ni enviar archivos al evento.

Ingresa a OpenParallax para más información.

Saludos,
El equipo de OpenParallax
`, eventName)
}

func deadlineLine(deadline string) string {
	if deadline == "" {
		return ""
	}
	return fmt.Sprintf("Fecha estimada de cierre: %s\n\n", deadline)
}

func fileReminderSubject(eventName string) string {
	return fmt.Sprintf("[OpenParallax] Falta tu propuesta en el evento «%s»", eventName)
}

func fileReminderBody(eventName, deadline string) string {
	return fmt.Sprintf(`Hola,

Te recordamos que todavía no subiste tu propuesta al evento «%s».

%sIngresa a OpenParallax para subirla.

Saludos,
El equipo de OpenParallax
`, eventName, deadlineLine(deadline))
}

func voteReminderSubject(eventName string) string {
	return fmt.Sprintf("[OpenParallax] Falta tu ranking en el evento «%s»", eventName)
}

func voteReminderBody(eventName, deadline string) string {
	return fmt.Sprintf(`Hola,

Te recordamos que todavía no enviaste tu ranking en el evento «%s».

%sIngresa a OpenParallax para completarlo.

Saludos,
El equipo de OpenParallax
`, eventName, deadlineLine(deadline))
}

func stageLabel(stage string) string {
	labels := map[string]string{
		"creation":      "Creación",
		"participation": "Participación",
		"voting":        "Votación",
		"results":       "Resultados",
	}
	if label, ok := labels[stage]; ok {
		return label
	}
	return stage
}

func invitationSubject(eventName string) string {
	return fmt.Sprintf("[OpenParallax] Te invitaron al evento «%s»", eventName)
}

// invitationBody is the invitation to a private event (NOT-13): the event's common link, not the
// invitation link, so forwarding the email gives nobody else access (DEC-57).
func invitationBody(eventName, organizer, deadline, eventURL string) string {
	organizerLine := ""
	if organizer != "" {
		organizerLine = fmt.Sprintf("Organiza: %s\n", organizer)
	}
	deadlineText := ""
	if deadline != "" {
		deadlineText = fmt.Sprintf("Cierre estimado de la inscripción: %s\n", deadline)
	}
	return fmt.Sprintf(`Hola,

Te invitaron al evento privado «%s» en OpenParallax.

%s%s
Para verlo e inscribirte, entra con una cuenta de este email (o crea una y confirma tu email) y abre este enlace:

%s

Si no esperabas esta invitación, puedes ignorar este mensaje.

Saludos,
El equipo de OpenParallax
`, eventName, organizerLine, deadlineText, eventURL)
}
