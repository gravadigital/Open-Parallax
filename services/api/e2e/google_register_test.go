//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// Registering with Google an email or an identity that already has an account is refused with a
// conflict, never an internal error, and creates nothing.
func TestGoogleRegisterOfAnExistingAccount(t *testing.T) {
	t.Run("[ACC-E15][ACC-E3] the Google register of an email that has an account with a password answers what the password register answers, and creates nothing", testGoogleRegisterOfAnExistingEmail)
	t.Run("[ACC-E29] the Google register of an identity that has an account with another email answers GOOGLE_IDENTITY_ALREADY_EXISTS, and creates nothing", testGoogleRegisterOfAnExistingIdentity)
}

func testGoogleRegisterOfAnExistingEmail(t *testing.T) {
	owner := signUp(t, "Con Contrasena")
	sub := unique("google-sub")
	r := do(t, http.MethodPost, "/api/v1/auth/google/register", "", map[string]any{
		"token": "e2e:" + sub + ":" + owner.Email + ":Otra Persona", "username": unique("Otra Persona"),
	})
	expect(t, r, http.StatusConflict, "google register of an email with an account")
	if str(r.Body, "code") != "EMAIL_ALREADY_EXISTS" || str(r.Body, "token") != "" {
		t.Fatalf("google register: want EMAIL_ALREADY_EXISTS without a session, got %s", r.Raw)
	}

	// It reveals nothing the password register does not (ACC-E3): the same answer.
	again := do(t, http.MethodPost, "/api/v1/users", "", map[string]any{
		"name": "Otra", "email": owner.Email, "password": "e2e-password-123",
	})
	expect(t, again, http.StatusConflict, "password register of the same email")
	if string(r.Raw) != string(again.Raw) {
		t.Fatalf("google register: want the password register's answer %s, got %s", again.Raw, r.Raw)
	}

	// Nothing was created or linked: the password still signs in, and the identity is still new.
	login := do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{
		"email": owner.Email, "password": "e2e-password-123",
	})
	expect(t, login, http.StatusOK, "log in with the password after the refused Google register")
	other := strings.ToLower(unique("otra")) + "@example.com"
	v := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": "e2e:" + sub + ":" + other + ":Otra"})
	expect(t, v, http.StatusOK, "google verify of the refused identity with an email without account")
	if str(v.Body, "status") != "new_user" {
		t.Fatalf("google verify: the refused identity should still be new, got %s", v.Raw)
	}
}

func testGoogleRegisterOfAnExistingIdentity(t *testing.T) {
	sub := unique("google-sub")
	first := strings.ToLower(unique("primera")) + "@example.com"
	r := do(t, http.MethodPost, "/api/v1/auth/google/register", "", map[string]any{
		"token": "e2e:" + sub + ":" + first + ":Primera", "username": unique("Primera"),
	})
	expect(t, r, http.StatusCreated, "google register of the identity")
	firstID := str(r.Body, "user", "id")

	// The same Google identity, now with another email that has no account.
	second := strings.ToLower(unique("segunda")) + "@example.com"
	r = do(t, http.MethodPost, "/api/v1/auth/google/register", "", map[string]any{
		"token": "e2e:" + sub + ":" + second + ":Primera", "username": unique("Segunda"),
	})
	expect(t, r, http.StatusConflict, "google register of an identity with an account")
	if str(r.Body, "code") != "GOOGLE_IDENTITY_ALREADY_EXISTS" || str(r.Body, "token") != "" {
		t.Fatalf("google register: want GOOGLE_IDENTITY_ALREADY_EXISTS without a session, got %s", r.Raw)
	}

	// Nothing was created: signing in with the identity enters the first account.
	v := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": "e2e:" + sub + ":" + second + ":Primera"})
	expect(t, v, http.StatusOK, "google verify of the identity after the refusal")
	if str(v.Body, "status") != "existing_user" || str(v.Body, "user", "id") != firstID {
		t.Fatalf("google verify: want the first account %s, got %s", firstID, v.Raw)
	}
	again := do(t, http.MethodPost, "/api/v1/users", "", map[string]any{
		"name": "Segunda", "email": second, "password": "e2e-password-123",
	})
	expect(t, again, http.StatusCreated, "password register of the second email, which has no account")
}
