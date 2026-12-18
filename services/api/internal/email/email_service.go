package email

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/log"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// loginAuth implementa AUTH LOGIN para servidores que no aceptan AUTH PLAIN de Go.
type loginAuth struct {
	username, password string
}

func (a *loginAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	// El servidor puede mandar el challenge en base64 o en texto plano
	challenge := strings.ToLower(string(fromServer))
	if decoded, err := base64.StdEncoding.DecodeString(string(fromServer)); err == nil {
		challenge = strings.ToLower(string(decoded))
	}
	switch {
	case strings.Contains(challenge, "username"):
		return []byte(a.username), nil
	case strings.Contains(challenge, "password"):
		return []byte(a.password), nil
	}
	return nil, fmt.Errorf("unexpected AUTH LOGIN challenge: %s", fromServer)
}

// EmailService handles sending email notifications via SMTP.
type EmailService struct {
	cfg *config.Config
	log *log.Logger
}

// NewEmailService creates a new EmailService.
func NewEmailService(cfg *config.Config) *EmailService {
	return &EmailService{
		cfg: cfg,
		log: logger.Service("email"),
	}
}

// SendStageChangeNotification sends an email to all recipients informing them
// of the event stage change.
func (s *EmailService) SendStageChangeNotification(eventName, newStage string, recipients []string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping stage change notification",
			"event", eventName, "stage", newStage, "recipients", len(recipients))
		return nil
	}
	if len(recipients) == 0 {
		return nil
	}
	return s.send(recipients, stageChangeSubject(eventName, newStage), stageChangeBody(eventName, newStage))
}

// SendCancellationNotification sends an email to all recipients informing them
// that the event has been cancelled.
func (s *EmailService) SendCancellationNotification(eventName string, recipients []string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping cancellation notification",
			"event", eventName, "recipients", len(recipients))
		return nil
	}
	if len(recipients) == 0 {
		return nil
	}
	return s.send(recipients, cancellationSubject(eventName), cancellationBody(eventName))
}

// SendEstimatedDateChangeNotification notifica a los participantes que la fecha estimada cambió.
func (s *EmailService) SendEstimatedDateChangeNotification(eventName, stage, newDate string, recipients []string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping estimated date change notification",
			"event", eventName, "stage", stage, "recipients", len(recipients))
		return nil
	}
	if len(recipients) == 0 {
		return nil
	}
	return s.send(recipients, estimatedDateChangeSubject(eventName, stage), estimatedDateChangeBody(eventName, stage, newDate))
}

// SendPauseNotification notifica a los participantes que el evento fue pausado.
func (s *EmailService) SendPauseNotification(eventName string, recipients []string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping pause notification",
			"event", eventName, "recipients", len(recipients))
		return nil
	}
	if len(recipients) == 0 {
		return nil
	}
	return s.send(recipients, pauseSubject(eventName), pauseBody(eventName))
}

// SendFileReminder recuerda a los inscritos sin propuesta que deben subirla.
func (s *EmailService) SendFileReminder(eventName, deadline string, recipients []string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping file reminder",
			"event", eventName, "recipients", len(recipients))
		return nil
	}
	if len(recipients) == 0 {
		return nil
	}
	return s.send(recipients, fileReminderSubject(eventName), fileReminderBody(eventName, deadline))
}

// SendVoteReminder recuerda a los evaluadores con ranking pendiente que deben enviarlo.
func (s *EmailService) SendVoteReminder(eventName, deadline string, recipients []string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping vote reminder",
			"event", eventName, "recipients", len(recipients))
		return nil
	}
	if len(recipients) == 0 {
		return nil
	}
	return s.send(recipients, voteReminderSubject(eventName), voteReminderBody(eventName, deadline))
}

// SendPasswordResetEmail envía el enlace de recuperación de contraseña al usuario.
func (s *EmailService) SendPasswordResetEmail(toEmail, resetURL string) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping password reset email")
		return nil
	}
	return s.send([]string{toEmail}, passwordResetSubject(), passwordResetBody(resetURL))
}

// SendInvitations sends the invitation to a private event to each address, one email each (NOT-13),
// and returns the addresses it could not send to, so their notice stays pending. With emails
// disabled it sends nothing and returns every address.
func (s *EmailService) SendInvitations(eventName, organizer, deadline, eventURL string, recipients []string) (failed []string) {
	if !s.cfg.Email.Enabled || len(recipients) == 0 {
		return recipients
	}
	client, err := s.newClient()
	if err != nil {
		return recipients
	}
	defer client.Close()
	subject := headerValue(invitationSubject(eventName))
	body := invitationBody(eventName, organizer, deadline, eventURL)
	for _, recipient := range recipients {
		client.extend()
		if err := s.sendOne(client, recipient, subject, body); err != nil {
			s.log.Warn("failed to send invitation email", "error", err)
			failed = append(failed, recipient)
		}
	}
	client.extend()
	if err := client.Quit(); err != nil {
		s.log.Warn("SMTP QUIT failed after the invitations", "error", err)
	}
	s.log.Info("invitation emails sent", "sent", len(recipients)-len(failed), "failed", len(failed))
	return failed
}

// Enabled tells whether emails are sent (EMAIL_ENABLED).
func (s *EmailService) Enabled() bool {
	return s.cfg.Email.Enabled
}

// SendEmailVerification sends the link that verifies the email of an account (NOT-12). Unlike the
// notices, a failure is returned: the caller undoes what it saved (GAR-21). With emails disabled it
// sends nothing and returns nil.
func (s *EmailService) SendEmailVerification(toEmail, verifyURL string, ttlHours int) error {
	if !s.cfg.Email.Enabled {
		s.log.Debug("email disabled, skipping email verification")
		return nil
	}
	client, err := s.newClient()
	if err != nil {
		return err
	}
	defer client.Close()
	subject := headerValue(emailVerificationSubject())
	if err := s.sendOne(client, toEmail, subject, emailVerificationBody(verifyURL, ttlHours)); err != nil {
		s.log.Warn("failed to send email verification", "error", err)
		return err
	}
	client.extend()
	if err := client.Quit(); err != nil {
		s.log.Warn("SMTP QUIT failed after the email verification", "error", err)
	}
	s.log.Info("email verification sent")
	return nil
}

// send abre una única conexión SMTP y envía un correo individual a cada destinatario.
// Cada participante solo ve su propio email en el campo To.
func (s *EmailService) send(recipients []string, subject, body string) error {
	subject = headerValue(subject) // the log line below records it too
	client, err := s.newClient()
	if err != nil {
		return err
	}
	defer client.Close()

	sent, failed := 0, 0
	for _, recipient := range recipients {
		if err := s.sendOne(client, recipient, subject, body); err != nil {
			s.log.Warn("failed to send email to recipient", "error", err)
			failed++
		} else {
			sent++
		}
	}

	s.log.Info("email batch completed", "subject", subject, "sent", sent, "failed", failed)
	return nil
}

// smtpSession is an authenticated SMTP connection whose every exchange has a time limit
// (SMTP_TIMEOUT_SECONDS): a server that accepts the connection and never answers fails the send
// instead of hanging it, and with it the request or the transaction that waits for it (GAR-21).
type smtpSession struct {
	*smtp.Client
	conn    net.Conn
	timeout time.Duration
}

// extend gives the next exchange with the server a fresh time limit.
func (c *smtpSession) extend() {
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
}

// newClient abre y autentica una conexión SMTP, con tiempo límite para conectarse y para el
// saludo, el cifrado y la autenticación.
// Soporta SSL/TLS directo (puerto 465, SMTP_SECURE=true) y STARTTLS (puerto 587).
func (s *EmailService) newClient() (*smtpSession, error) {
	addr := net.JoinHostPort(s.cfg.Email.SMTPHost, s.cfg.Email.SMTPPort)
	auth := &loginAuth{username: s.cfg.Email.SMTPUser, password: s.cfg.Email.SMTPPassword}
	timeout := time.Duration(s.cfg.Email.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	conn, err := (&net.Dialer{Timeout: timeout}).Dial("tcp", addr)
	if err != nil {
		s.log.Error("failed to connect to SMTP server", "addr", addr, "error", err)
		return nil, err
	}
	session := &smtpSession{conn: conn, timeout: timeout}
	session.extend()
	if s.cfg.Email.Secure {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: s.cfg.Email.SMTPHost})
		if err := tlsConn.Handshake(); err != nil {
			conn.Close()
			s.log.Error("failed to connect via TLS", "addr", addr, "error", err)
			return nil, err
		}
		session.Client, err = smtp.NewClient(tlsConn, s.cfg.Email.SMTPHost)
	} else {
		session.Client, err = smtp.NewClient(conn, s.cfg.Email.SMTPHost)
	}
	if err != nil {
		conn.Close()
		s.log.Error("failed to create SMTP client", "error", err)
		return nil, err
	}
	if !s.cfg.Email.Secure {
		if err := session.StartTLS(&tls.Config{ServerName: s.cfg.Email.SMTPHost}); err != nil {
			session.Close()
			s.log.Error("STARTTLS failed", "error", err)
			return nil, err
		}
	}

	if err := session.Auth(auth); err != nil {
		s.log.Error("SMTP auth failed", "error", err)
		session.Close()
		return nil, err
	}
	return session, nil
}

// sendOne envía un único correo a un destinatario usando un cliente SMTP ya autenticado.
func (s *EmailService) sendOne(client *smtpSession, to, subject, body string) error {
	client.extend()
	from := s.cfg.Email.FromAddress
	msg := buildMessage(s.cfg.Email.FromName, from, to, subject, body, time.Now(), newMessageID(from))

	if err := client.Mail(from); err != nil {
		return redactRecipient(err, to)
	}
	if err := client.Rcpt(to); err != nil {
		return redactRecipient(err, to)
	}
	w, err := client.Data()
	if err != nil {
		return redactRecipient(err, to)
	}
	if _, err := fmt.Fprint(w, msg); err != nil {
		return redactRecipient(err, to)
	}
	return redactRecipient(w.Close(), to)
}

// redactRecipient takes the recipient's address out of an SMTP error before it reaches a log: a
// server that rejects an address echoes it in its reply (#646).
func redactRecipient(err error, to string) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	for _, addr := range []string{to, strings.ToLower(to)} {
		if addr != "" {
			text = strings.ReplaceAll(text, addr, "<recipient>")
		}
	}
	return errors.New(text)
}

// buildMessage assembles the plain-text message as RFC 5322 asks: its headers (Date and
// Message-ID included), a blank line and the body. Every header value goes through headerValue,
// so none of them (the subject carries the event name) can end its header and add others or
// start the body. The message is ASCII: the sender name and the subject are encoded words
// (RFC 2047) when they need it, and the body is quoted-printable.
func buildMessage(fromName, fromAddress, to, subject, body string, date time.Time, messageID string) string {
	from := mail.Address{Name: headerValue(fromName), Address: headerValue(fromAddress)}
	return strings.Join([]string{
		"From: " + from.String(),
		"To: " + headerValue(to),
		"Subject: " + encodeHeader(headerValue(subject)),
		"Date: " + date.Format(time.RFC1123Z),
		"Message-ID: " + headerValue(messageID),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		quotedPrintable(body),
	}, "\r\n")
}

// encodeHeader returns the value of the Subject: as it is when it is ASCII and fits in one line,
// otherwise as Q encoded words (RFC 2047), one per line, short enough that no line, the first one
// after "Subject: " included, passes 76 characters. A value that looks like an encoded word ("=?")
// is encoded too, so a reader shows it as it was written.
func encodeHeader(s string) string {
	const maxText = 76 - len("Subject: ") - len("=?UTF-8?q??=")
	plain := len(s) <= 76-len("Subject: ") && !strings.Contains(s, "=?")
	for _, r := range s {
		if r < ' ' || r > '~' {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	var words []string
	var text strings.Builder
	for _, r := range s {
		enc := qEncodeRune(r)
		if text.Len()+len(enc) > maxText {
			words = append(words, "=?UTF-8?q?"+text.String()+"?=")
			text.Reset()
		}
		text.WriteString(enc)
	}
	words = append(words, "=?UTF-8?q?"+text.String()+"?=")
	return strings.Join(words, "\r\n ")
}

// qEncodeRune is the Q encoding (RFC 2047) of a character of an unstructured header.
func qEncodeRune(r rune) string {
	switch {
	case r == ' ':
		return "_"
	case r > ' ' && r <= '~' && r != '=' && r != '?' && r != '_':
		return string(r)
	}
	var b strings.Builder
	for _, c := range []byte(string(r)) {
		fmt.Fprintf(&b, "=%02X", c)
	}
	return b.String()
}

// quotedPrintable encodes the body as quoted-printable, with CRLF line breaks.
func quotedPrintable(body string) string {
	var b strings.Builder
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(body)) // a strings.Builder does not fail
	_ = w.Close()
	return b.String()
}

// newMessageID returns a unique Message-ID on the domain of the sender address (localhost
// when it has none).
func newMessageID(fromAddress string) string {
	domain := "localhost"
	if at := strings.LastIndex(fromAddress, "@"); at >= 0 && at < len(fromAddress)-1 {
		domain = fromAddress[at+1:]
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // crypto/rand.Read never returns an error
	return "<" + hex.EncodeToString(id) + "@" + headerValue(domain) + ">"
}

// headerValue keeps a header value on its own line: each run of line breaks or other
// control characters (a tab is kept) becomes a single space.
func headerValue(s string) string {
	var b strings.Builder
	inRun := false
	for _, r := range s {
		if r != '\t' && unicode.IsControl(r) {
			if !inRun {
				b.WriteByte(' ')
				inRun = true
			}
			continue
		}
		inRun = false
		b.WriteRune(r)
	}
	return b.String()
}
