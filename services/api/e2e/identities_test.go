//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// The admin (seeded by infra/e2e/seed.sql) logs in with email and password and, with
// that token, sees an event still in creation that nobody else can see.
func TestAdminIdentitySeesEventsInCreation(t *testing.T) {
	t.Run("[EVE-13][EXP-02] the admin sees an event still in creation that others cannot", testAdminIdentitySeesEventsInCreation)
}

func testAdminIdentitySeesEventsInCreation(t *testing.T) {
	organizer := signUp(t, "Organizador")
	eventID := createEvent(t, organizer)
	other := signUp(t, "Curioso")

	r := do(t, http.MethodGet, "/api/v1/events/"+eventID, other.Token, nil)
	expect(t, r, http.StatusNotFound, "event in creation seen by another user")

	admin := logIn(t, adminEmail, seededPassword)
	r = do(t, http.MethodGet, "/api/v1/events/"+eventID, admin.Token, nil)
	expect(t, r, http.StatusOK, "event in creation seen by the admin")
}

// Every account created through the public interface, with email and password or with Google,
// has the global role participant: admin only exists by writing users.role in the database.
func TestNewAccountsAreParticipants(t *testing.T) {
	t.Run("[ACC-07] an account created with email and password or with Google has the global role participant", testNewAccountsAreParticipants)
}

func testNewAccountsAreParticipants(t *testing.T) {
	email := strings.ToLower(unique("Nueva")) + "@example.com"
	r := do(t, http.MethodPost, "/api/v1/users", "", map[string]any{
		"name": "Nueva", "email": email, "password": "e2e-password-123",
	})
	expect(t, r, http.StatusCreated, "sign up with email and password")
	if got := str(r.Body, "user", "role"); got != "participant" {
		t.Fatalf("sign up: role %q in the response, want participant: %s", got, r.Raw)
	}
	byEmail := user{ID: str(r.Body, "user", "id"), Email: email, Token: str(r.Body, "token")}

	sub := unique("google-sub")
	gEmail := strings.ToLower(unique("google")) + "@example.com"
	r = do(t, http.MethodPost, "/api/v1/auth/google/register", "", map[string]any{
		"token": "e2e:" + sub + ":" + gEmail + ":Usuaria Google", "username": unique("Usuaria Google"),
	})
	expect(t, r, http.StatusCreated, "register with Google")
	byGoogle := user{ID: str(r.Body, "user", "id"), Email: gEmail, Token: str(r.Body, "token")}

	for what, u := range map[string]user{"email and password": byEmail, "Google": byGoogle} {
		r := do(t, http.MethodGet, "/api/v1/users/"+u.ID, u.Token, nil)
		expect(t, r, http.StatusOK, "read the account created with "+what)
		if got := str(r.Body, "user", "role"); got != "participant" {
			t.Fatalf("account created with %s: role %q, want participant: %s", what, got, r.Raw)
		}
	}
}

// Sign-in with Google, against the fake Google of docker-compose.test.yml: a new Google
// account chooses its name and gets a session; the next time it is an existing user.
func TestGoogleSignIn(t *testing.T) {
	t.Run("[ACC-03][ACC-07][ACC-E9] sign-in with Google creates the account and then logs in", testGoogleSignIn)
}

func testGoogleSignIn(t *testing.T) {
	sub := unique("google-sub")
	email := strings.ToLower(unique("google")) + "@example.com"
	token := "e2e:" + sub + ":" + email + ":Usuaria Google"

	r := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": token})
	expect(t, r, http.StatusOK, "google verify (new user)")
	if str(r.Body, "status") != "new_user" {
		t.Fatalf("google verify: want new_user, got %s", r.Raw)
	}

	r = do(t, http.MethodPost, "/api/v1/auth/google/register", "", map[string]any{
		"token": token, "username": unique("Usuaria Google"),
	})
	expect(t, r, http.StatusCreated, "google register")
	if str(r.Body, "token") == "" {
		t.Fatalf("google register: no session token: %s", r.Raw)
	}

	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": token})
	expect(t, r, http.StatusOK, "google verify (existing user)")
	if str(r.Body, "status") != "existing_user" || str(r.Body, "token") == "" {
		t.Fatalf("google verify: want existing_user with a token, got %s", r.Raw)
	}

	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": "not-a-google-token"})
	expect(t, r, http.StatusUnauthorized, "google verify with an invalid token")
}

// Password recovery through the email (Mailpit): the link in the email sets a new
// password, and the user logs in with it.
func TestPasswordRecoveryByEmail(t *testing.T) {
	t.Run("[ACC-05][ACC-06][NOT-10][651-AC-02][ACC-E7] password recovery through the emailed link, which serves once", testPasswordRecoveryByEmail)
	t.Run("[ACC-05][GAR-24] asking for a new link leaves the previous one without effect", testNewRecoveryLinkReplacesThePrevious)
}

func testNewRecoveryLinkReplacesThePrevious(t *testing.T) {
	u := signUp(t, "Reincidente")
	const subject = "Recuperación de contraseña"

	// Each request comes from its own client, so the recovery attempts limit (ACC-E27) is not shared.
	r := doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": u.Email})
	expect(t, r, http.StatusOK, "the first recovery request")
	first := resetToken.FindStringSubmatch(mailTo(t, u.Email, subject))
	if first == nil {
		t.Fatal("no reset link in the first email")
	}

	r = doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": u.Email})
	expect(t, r, http.StatusOK, "the second recovery request")
	deadline := time.Now().Add(30 * time.Second)
	for mailCount(t, u.Email, subject) < 2 && time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
	}
	var second []string
	for _, text := range mailTexts(t, u.Email, subject) {
		if m := resetToken.FindStringSubmatch(text); m != nil && m[1] != first[1] {
			second = m
		}
	}
	if second == nil {
		t.Fatal("no second reset link arrived")
	}

	r = do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{"token": first[1], "password": "nueva-clave-456"})
	expect(t, r, http.StatusBadRequest, "the previous reset link")
	if code := r.Body["code"]; code != "INVALID_RESET_TOKEN" {
		t.Fatalf("the previous link answers INVALID_RESET_TOKEN, got %v", code)
	}
	r = do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{"token": second[1], "password": "nueva-clave-456"})
	expect(t, r, http.StatusOK, "the new reset link")
	logIn(t, u.Email, "nueva-clave-456")
}

func testPasswordRecoveryByEmail(t *testing.T) {
	u := signUp(t, "Olvidadiza")

	// ACC-05: the answer is the same, and the email arrives afterwards (the request does not wait).
	r := do(t, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": u.Email})
	expect(t, r, http.StatusOK, "forgot password")
	unknown := do(t, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{
		"email": strings.ToLower(unique("nadie")) + "@example.com",
	})
	expect(t, unknown, http.StatusOK, "forgot password of an unknown email")
	if string(r.Raw) != string(unknown.Raw) {
		t.Fatalf("forgot password: want the same answer for an unknown email, got %s and %s", r.Raw, unknown.Raw)
	}

	body := mailTo(t, u.Email, "Recuperación de contraseña")
	m := resetToken.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no reset link in the email: %q", body)
	}

	r = do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{
		"token": m[1], "password": "nueva-clave-456",
	})
	expect(t, r, http.StatusOK, "reset password")
	logIn(t, u.Email, "nueva-clave-456")

	r = do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{
		"token": m[1], "password": "otra-clave-789",
	})
	expect(t, r, http.StatusBadRequest, "a used reset link")
	if code := r.Body["code"]; code != "INVALID_RESET_TOKEN" {
		t.Fatalf("a used link answers INVALID_RESET_TOKEN, got %v", code)
	}
}

// A token that is not the 64 hexadecimal characters of a link is refused before looking it up (ACC-E1).
func TestPasswordResetMalformedToken(t *testing.T) {
	t.Run("[ACC-E1] defining the password with a token that is not 64 hexadecimal characters answers 400 INVALID_PAYLOAD", func(t *testing.T) {
		for _, token := range []string{strings.Repeat("a", 63), strings.Repeat("z", 64), "0x" + strings.Repeat("a", 62), strings.Repeat("a", 100_000)} {
			r := do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{
				"token": token, "password": "nueva-clave-456",
			})
			expect(t, r, http.StatusBadRequest, "a malformed reset token")
			if code := r.Body["code"]; code != "INVALID_PAYLOAD" {
				t.Fatalf("a malformed reset token answers INVALID_PAYLOAD, got %v", code)
			}
		}
	})

	t.Run("[ACC-E1] verifying the email with a 0x-prefixed token answers 400 INVALID_PAYLOAD, as any other malformed one", func(t *testing.T) {
		r := doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/verify-email", "", map[string]any{
			"token": "0x" + strings.Repeat("a", 62),
		})
		expect(t, r, http.StatusBadRequest, "a 0x-prefixed verification token")
		if code := r.Body["code"]; code != "INVALID_PAYLOAD" {
			t.Fatalf("a 0x-prefixed verification token answers INVALID_PAYLOAD, got %v", code)
		}
	})
}
