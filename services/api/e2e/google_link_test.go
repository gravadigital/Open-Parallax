//go:build e2e

package e2e

import (
	"net/http"
	"testing"
)

// Someone registers an email that is not theirs with a password; its owner later signs in with
// Google (the fake of docker-compose.test.yml). The account becomes the owner's and the password
// stops working; a second Google identity with the same email is refused.
func TestGoogleLinkRemovesThePassword(t *testing.T) {
	t.Run("[ACC-04][ACC-E5][ACC-E16] the Google sign-in of the email's owner removes the password, and another Google identity is refused", testGoogleLinkRemovesThePassword)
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

	// ACC-E5: whoever set the password no longer signs in with it.
	r = do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{
		"email": squatter.Email, "password": "e2e-password-123",
	})
	expect(t, r, http.StatusUnauthorized, "log in with the removed password")
	if str(r.Body, "code") != "OAUTH_ACCOUNT_NO_PASSWORD" {
		t.Fatalf("log in: want OAUTH_ACCOUNT_NO_PASSWORD, got %s", r.Raw)
	}

	// Signing in again with the same identity enters without reporting a removal.
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify again")
	if removed, _ := r.Body["password_removed"].(bool); removed {
		t.Fatalf("google verify again: want password_removed false, got %s", r.Raw)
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
