//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// Someone registers an email that is not theirs with a password; its owner later signs in with
// Google (the fake of docker-compose.test.yml). The account becomes the owner's and the password
// stops working; a second Google identity with the same email is refused.
func TestGoogleLinkRemovesThePassword(t *testing.T) {
	t.Run("[ACC-04][ACC-12][ACC-E4][ACC-E16] the Google sign-in of the email's owner removes the password, and another Google identity is refused", testGoogleLinkRemovesThePassword)
}

func testGoogleLinkRemovesThePassword(t *testing.T) {
	squatter := signUp(t, "Ocupante")
	ownerSub := unique("google-owner")
	ownerToken := "e2e:" + ownerSub + ":" + squatter.Email + ":Duena Real"

	// ACC-04: the owner enters the existing account, and the answer says the password went away.
	r := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify of the email's owner")
	if str(r.Body, "status") != "existing_user" || str(r.Body, "token") == "" {
		t.Fatalf("google verify: want existing_user with a token, got %s", r.Raw)
	}
	if str(r.Body, "user", "id") != squatter.ID {
		t.Fatalf("google verify: want the existing account %s, got %s", squatter.ID, r.Raw)
	}
	if removed, _ := r.Body["password_removed"].(bool); !removed {
		t.Fatalf("google verify: want password_removed true, got %s", r.Raw)
	}

	// ACC-E4: whoever set the password no longer signs in with it, and the refusal is the same
	// one an email without an account gets: it does not say the account is Google's.
	r = do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{
		"email": squatter.Email, "password": "e2e-password-123",
	})
	expect(t, r, http.StatusUnauthorized, "log in with the removed password")
	unknown := do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{
		"email": strings.ToLower(unique("nadie")) + "@example.com", "password": "e2e-password-123",
	})
	expect(t, unknown, http.StatusUnauthorized, "log in without an account")
	if str(r.Body, "code") != "INVALID_CREDENTIALS" || string(r.Raw) != string(unknown.Raw) {
		t.Fatalf("log in with the removed password: want the same INVALID_CREDENTIALS answer as an unknown email (%s), got %s", unknown.Raw, r.Raw)
	}

	// Signing in again with the same identity, the name still to choose (ACC-16), still reports the
	// removal: the notice goes after the name (ACC-12). Once chosen, it no longer does.
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify again")
	if removed, _ := r.Body["password_removed"].(bool); !removed {
		t.Fatalf("google verify again with the name to choose: want password_removed true, got %s", r.Raw)
	}
	r = do(t, http.MethodPost, "/api/v1/users/name", str(r.Body, "token"), map[string]any{"username": unique("Duena Real")})
	expect(t, r, http.StatusOK, "the owner chooses the name")
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify after choosing the name")
	if removed, _ := r.Body["password_removed"].(bool); removed {
		t.Fatalf("google verify after choosing the name: want password_removed false, got %s", r.Raw)
	}

	// ACC-E16: another Google identity with the same email does not enter.
	otherToken := "e2e:" + unique("google-other") + ":" + squatter.Email + ":Otra"
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": otherToken})
	expect(t, r, http.StatusConflict, "google verify of another identity with the same email")
	if str(r.Body, "code") != "GOOGLE_IDENTITY_MISMATCH" || str(r.Body, "token") != "" {
		t.Fatalf("google verify: want GOOGLE_IDENTITY_MISMATCH without a session, got %s", r.Raw)
	}

	// Nothing changed: the owner's identity still enters the account.
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify of the owner after the refusal")
	if str(r.Body, "user", "id") != squatter.ID {
		t.Fatalf("google verify: the owner should still enter %s, got %s", squatter.ID, r.Raw)
	}
}
