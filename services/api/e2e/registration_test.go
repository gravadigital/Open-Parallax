//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// The registration in an event and the verification of the email (#639), over HTTP against the
// product up: each actor enters with the token the api issued to it, and the verification link
// is read from Mailpit as the owner of the email reads it.
func TestRegistrationNeedsTheSessionsVerifiedAccount(t *testing.T) {
	t.Run("[INS-01][INS-E21][INS-E22][GAR-19][INV-14][ACC-01][NOT-12][ACC-13][ACC-E17][ACC-E19][ACC-E20] only the session's account registers, once its email is verified with the emailed link", testRegistrationNeedsTheSessionsVerifiedAccount)
	t.Run("[ACC-14] another link replaces the previous one", testAnotherVerificationLink)
	t.Run("[ACC-E24] a client over the verification attempts per minute gets 429 TOO_MANY_REQUESTS with Retry-After on verifying and on asking for another link, and nothing is verified or sent", testVerificationAttemptsLimit)
	t.Run("[INS-04][INS-E23][ACC-08][ACC-E23] the participants with their emails and the data of an account are not for everyone", testPersonalDataScope)
	t.Run("[ACC-06][ACC-15][INV-15][GAR-20][ACC-E13][INS-E21] defining the password with the reset link invalidates the sessions issued before", testResetInvalidatesSessions)
	t.Run("[ACC-04][ACC-15][INV-15][GAR-20][GAR-18] linking Google invalidates the sessions issued before and verifies the email", testGoogleLinkInvalidatesSessions)
}

func openRegistration(t *testing.T, organizer user) string {
	t.Helper()
	eventID := createEvent(t, organizer)
	r := do(t, http.MethodPatch, "/api/v1/events/"+eventID+"/stage", organizer.Token, map[string]any{
		"stage": "participation", "estimated_end_date": date(7),
	})
	expect(t, r, http.StatusOK, "open registration")
	return eventID
}

// participantIDs lists, as the organizer, who is registered in the event.
func participantIDs(t *testing.T, eventID string, organizer user) []string {
	t.Helper()
	r := do(t, http.MethodGet, "/api/v1/events/"+eventID+"/participants", organizer.Token, nil)
	expect(t, r, http.StatusOK, "list participants as the organizer")
	var ids []string
	list, _ := field(r.Body, "data", "participants").([]any)
	for _, p := range list {
		ids = append(ids, str(p, "id"))
	}
	return ids
}

func testRegistrationNeedsTheSessionsVerifiedAccount(t *testing.T) {
	organizer := participantSignUp(t, "Organizadora")
	eventID := openRegistration(t, organizer)
	victim := participantSignUp(t, "Victima")

	// INS-E21: without a session nobody is registered and no account is created.
	stranger := strings.ToLower(unique("desconocida")) + "@example.com"
	r := do(t, http.MethodPost, "/api/v1/events/"+eventID+"/register", "", map[string]any{
		"participant_name": "Desconocida", "participant_email": stranger,
	})
	expect(t, r, http.StatusUnauthorized, "register without a session")
	if str(r.Body, "error") != "UNAUTHORIZED" {
		t.Fatalf("register without a session: want UNAUTHORIZED, got %s", r.Raw)
	}
	r = do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": stranger, "password": "whatever-123"})
	if str(r.Body, "code") != "INVALID_CREDENTIALS" {
		t.Fatalf("an account was created for %s by the registration: %s", stranger, r.Raw)
	}

	// ACC-01: a new account starts with its session and its email unverified.
	ana := signUp(t, "Ana")
	r = do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": ana.Email, "password": "e2e-password-123"})
	expect(t, r, http.StatusOK, "log in")
	if verified, _ := field(r.Body, "user", "email_verified").(bool); verified {
		t.Fatalf("a new account says its email is verified: %s", r.Raw)
	}

	// INS-E22: unverified, it is not registered.
	r = do(t, http.MethodPost, "/api/v1/events/"+eventID+"/register", ana.Token, nil)
	expect(t, r, http.StatusForbidden, "register unverified")
	if str(r.Body, "code") != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("register unverified: want EMAIL_NOT_VERIFIED, got %s", r.Raw)
	}

	// NOT-12: the link reached the owner of the email.
	_, text := mailMessage(t, ana.Email, "[OpenParallax] Confirma tu email")
	for _, want := range []string{"/verify-email?token=", "vence en 24 horas", "ignora este mensaje"} {
		if !strings.Contains(text, want) {
			t.Fatalf("verification email without %q: %q", want, text)
		}
	}

	// ACC-E19: another link right away is too soon, and nothing is sent.
	client := newClientAddress()
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verification-email", ana.Token, nil)
	expect(t, r, http.StatusTooManyRequests, "another link right away")
	if str(r.Body, "code") != "VERIFICATION_EMAIL_TOO_SOON" || field(r.Body, "retry_after_seconds") == nil {
		t.Fatalf("another link right away: want VERIFICATION_EMAIL_TOO_SOON with the seconds, got %s", r.Raw)
	}
	if n := mailCount(t, ana.Email, "Confirma tu email"); n != 1 {
		t.Fatalf("want 1 verification email, Mailpit has %d", n)
	}

	// ACC-13: the link verifies the email; the open session keeps working.
	token := verificationToken(t, ana.Email, 0)
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": token})
	expect(t, r, http.StatusOK, "open the verification link")

	// ACC-E17: it serves once.
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": token})
	expect(t, r, http.StatusBadRequest, "open the verification link again")
	if str(r.Body, "code") != "INVALID_VERIFICATION_TOKEN" {
		t.Fatalf("link used twice: want INVALID_VERIFICATION_TOKEN, got %s", r.Raw)
	}

	// ACC-E20: verified, there is no other link to ask for.
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verification-email", ana.Token, nil)
	expect(t, r, http.StatusConflict, "another link once verified")
	if str(r.Body, "code") != "EMAIL_ALREADY_VERIFIED" {
		t.Fatalf("want EMAIL_ALREADY_VERIFIED, got %s", r.Raw)
	}

	// INS-01, GAR-19: with the same session, verified, the session's account registers; the
	// name and email of the body are ignored, the victim is not registered.
	r = do(t, http.MethodPost, "/api/v1/events/"+eventID+"/register", ana.Token, map[string]any{
		"participant_name": "Victima", "participant_email": victim.Email,
	})
	expect(t, r, http.StatusCreated, "register verified")
	if str(r.Body, "data", "participant_id") != ana.ID || str(r.Body, "data", "participant_email") != ana.Email {
		t.Fatalf("register: want Ana's account, got %s", r.Raw)
	}
	ids := participantIDs(t, eventID, organizer)
	if len(ids) != 1 || ids[0] != ana.ID {
		t.Fatalf("participants: want only Ana %s, got %v", ana.ID, ids)
	}
}

func testAnotherVerificationLink(t *testing.T) {
	ana := signUp(t, "Reenvio")
	first := verificationToken(t, ana.Email, 0)
	client := newClientAddress()

	// The test stack sets the interval between links to a few seconds.
	var r response
	deadline := time.Now().Add(30 * time.Second)
	for {
		r = doFrom(t, client, http.MethodPost, "/api/v1/users/verification-email", ana.Token, nil)
		if r.Status != http.StatusTooManyRequests || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Second)
	}
	expect(t, r, http.StatusOK, "another link after the interval")
	second := verificationToken(t, ana.Email, 1)
	if second == first {
		t.Fatalf("the new link has the token of the previous one")
	}

	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": first})
	expect(t, r, http.StatusBadRequest, "the previous link")
	if str(r.Body, "code") != "INVALID_VERIFICATION_TOKEN" {
		t.Fatalf("previous link: want INVALID_VERIFICATION_TOKEN, got %s", r.Raw)
	}
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": second})
	expect(t, r, http.StatusOK, "the new link")
}

func testVerificationAttemptsLimit(t *testing.T) {
	// The account comes from the test's own client: the suite's shared one is near its
	// registrations per minute.
	client := newClientAddress()
	email := strings.ToLower(unique("AnaVerifica")) + "@example.com"
	r := doFrom(t, client, http.MethodPost, "/api/v1/users", "", map[string]any{
		"name": "AnaVerifica", "email": email, "password": "e2e-password-123",
	})
	expect(t, r, http.StatusCreated, "sign up AnaVerifica")
	ana := user{ID: str(r.Body, "user", "id"), Email: email, Token: str(r.Body, "token")}
	token := verificationToken(t, ana.Email, 0)
	for i := 0; i < 20; i++ {
		r := doFrom(t, client, http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": strings.Repeat("0", 64)})
		expect(t, r, http.StatusBadRequest, "a wrong link within the limit")
	}
	// Ana's own link, over the limit, does not verify her email.
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": token})
	expectOverTheLimit(t, r, "verifying over the limit")
	// Asking for another link shares the count: refused by the limit (not by the interval between
	// links), and nothing is sent.
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/verification-email", ana.Token, nil)
	expectOverTheLimit(t, r, "another link over the limit")
	if n := mailCount(t, ana.Email, "Confirma tu email"); n != 1 {
		t.Fatalf("over the limit: want only the sign-up verification email, Mailpit has %d", n)
	}
	// Another client is not affected, and the link was not used up.
	r = doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{"token": token})
	expect(t, r, http.StatusOK, "the same link from another client")
}

func testPersonalDataScope(t *testing.T) {
	organizer := participantSignUp(t, "Autora")
	eventID := openRegistration(t, organizer)
	p := participantSignUp(t, "Inscrita")
	registerIn(t, eventID, p)
	other := participantSignUp(t, "Curiosa")
	admin := logIn(t, adminEmail, seededPassword)

	// INS-04: the author and an administrator list the participants with their email.
	for _, who := range []user{organizer, admin} {
		r := do(t, http.MethodGet, "/api/v1/events/"+eventID+"/participants", who.Token, nil)
		expect(t, r, http.StatusOK, "list participants as "+who.Email)
		if !strings.Contains(string(r.Raw), p.Email) {
			t.Fatalf("participants as %s without %s: %s", who.Email, p.Email, r.Raw)
		}
	}
	// INS-E23: a participant or any other user does not.
	for _, who := range []user{p, other} {
		r := do(t, http.MethodGet, "/api/v1/events/"+eventID+"/participants", who.Token, nil)
		expect(t, r, http.StatusForbidden, "list participants as "+who.Email)
		if str(r.Body, "error") != "FORBIDDEN" || strings.Contains(string(r.Raw), p.Email) {
			t.Fatalf("participants as %s: want FORBIDDEN without emails, got %s", who.Email, r.Raw)
		}
	}

	// ACC-08: a user reads their own account; an administrator any account.
	r := do(t, http.MethodGet, "/api/v1/users/"+p.ID, p.Token, nil)
	expect(t, r, http.StatusOK, "read the own account")
	r = do(t, http.MethodGet, "/api/v1/users/"+p.ID, admin.Token, nil)
	expect(t, r, http.StatusOK, "read an account as an administrator")
	if str(r.Body, "user", "email") != p.Email {
		t.Fatalf("admin reads %s: %s", p.ID, r.Raw)
	}
	// ACC-E23: anyone else does not.
	r = do(t, http.MethodGet, "/api/v1/users/"+p.ID, other.Token, nil)
	expect(t, r, http.StatusForbidden, "read another account")
	if str(r.Body, "code") != "FORBIDDEN" || strings.Contains(string(r.Raw), p.Email) {
		t.Fatalf("read another account: want FORBIDDEN without its data, got %s", r.Raw)
	}
}

func testResetInvalidatesSessions(t *testing.T) {
	organizer := participantSignUp(t, "Organizadora")
	eventID := openRegistration(t, organizer)
	// Someone created the account of an email that is not theirs; they keep its session.
	squatter := signUp(t, "Ocupante")

	r := do(t, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": squatter.Email})
	expect(t, r, http.StatusOK, "forgot password")
	m := resetToken.FindStringSubmatch(mailTo(t, squatter.Email, "Recuperación de contraseña"))
	if m == nil {
		t.Fatalf("no reset link in the email")
	}
	r = do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{"token": m[1], "password": "clave-de-la-duena"})
	expect(t, r, http.StatusOK, "the owner defines the password")

	// ACC-E13, GAR-20: the session issued before no longer works, on any operation with a session.
	r = do(t, http.MethodGet, "/api/v1/users/"+squatter.ID, squatter.Token, nil)
	expect(t, r, http.StatusUnauthorized, "the previous session")
	if str(r.Body, "error") != "UNAUTHORIZED" {
		t.Fatalf("previous session: want UNAUTHORIZED, got %s", r.Raw)
	}
	// INS-E21: nor to register.
	r = do(t, http.MethodPost, "/api/v1/events/"+eventID+"/register", squatter.Token, nil)
	expect(t, r, http.StatusUnauthorized, "register with the previous session")

	// ACC-15: the owner's new session works, with the email verified, and registers.
	owner := logIn(t, squatter.Email, "clave-de-la-duena")
	r = do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": squatter.Email, "password": "clave-de-la-duena"})
	if verified, _ := field(r.Body, "user", "email_verified").(bool); !verified {
		t.Fatalf("after the reset link the email is not verified: %s", r.Raw)
	}
	registerIn(t, eventID, owner)
}

func testGoogleLinkInvalidatesSessions(t *testing.T) {
	squatter := signUp(t, "Ocupante")
	token := "e2e:" + unique("google-owner") + ":" + squatter.Email + ":Duena"

	r := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": token})
	expect(t, r, http.StatusOK, "the owner signs in with Google")
	if verified, _ := field(r.Body, "user", "email_verified").(bool); !verified {
		t.Fatalf("after linking Google the email is not verified: %s", r.Raw)
	}
	fresh := str(r.Body, "token")

	r = do(t, http.MethodGet, "/api/v1/users/"+squatter.ID, squatter.Token, nil)
	expect(t, r, http.StatusUnauthorized, "the session from before the link")
	r = do(t, http.MethodGet, "/api/v1/users/"+squatter.ID, fresh, nil)
	expect(t, r, http.StatusOK, "the session the link issued")
}
