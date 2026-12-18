//go:build e2e

package e2e

import (
	"net/http"
	"testing"
)

// Someone registers an email that is not theirs with a name and a password; its owner recovers the
// account by signing in with Google (ACC-04). The name was chosen by the other person, so the owner
// chooses one before entering, as when creating an account with Google (ACC-16).
func TestRecoveredAccountChoosesItsName(t *testing.T) {
	t.Run("[ACC-16][ACC-12][ACC-11][ACC-E11][ACC-E30] the owner of an unverified email recovered with Google chooses a unique name, asked again until chosen", testRecoveredAccountChoosesItsName)
	t.Run("[ACC-16] the owner of an email already verified keeps the account's name", testVerifiedAccountKeepsItsName)
	t.Run("[ACC-16] a password defined after the link still asks for the name", testPasswordSignInAsksForThePendingName)
}

func testRecoveredAccountChoosesItsName(t *testing.T) {
	squatter := signUp(t, "Ocupante")
	googleName := unique("Duena Google")
	ownerToken := "e2e:" + unique("google-owner") + ":" + squatter.Email + ":" + googleName

	// The sign-in links the account and says the name is to choose, proposing the Google one.
	r := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify of the email's owner")
	if required, _ := field(r.Body, "user", "name_required").(bool); !required {
		t.Fatalf("google verify: want name_required true, got %s", r.Raw)
	}
	if str(r.Body, "profile", "suggested_name") != googleName {
		t.Fatalf("google verify: want the Google name %q proposed, got %s", googleName, r.Raw)
	}
	session := str(r.Body, "token")

	// The owner leaves the step: signing in again asks for the name again.
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify again without choosing")
	if required, _ := field(r.Body, "user", "name_required").(bool); !required {
		t.Fatalf("google verify again: the name is still to choose, got %s", r.Raw)
	}
	// ACC-12: the notice goes after the name, so this entry still says the link removed the password.
	if removed, _ := r.Body["password_removed"].(bool); !removed {
		t.Fatalf("google verify again: want password_removed true while the name is to choose, got %s", r.Raw)
	}

	// ACC-E11: a name a Google account already took is refused.
	taken := unique("Tomado")
	takenToken := "e2e:" + unique("google-taken") + ":" + unique("tomado") + "@example.com:" + taken
	r = do(t, http.MethodPost, "/api/v1/auth/google/register", "", map[string]any{"token": takenToken, "username": taken})
	expect(t, r, http.StatusCreated, "another account takes a name with Google")
	r = do(t, http.MethodPost, "/api/v1/users/name", session, map[string]any{"username": taken})
	expect(t, r, http.StatusConflict, "choose a name another account uses")
	if str(r.Body, "code") != "USERNAME_ALREADY_EXISTS" {
		t.Fatalf("choose a taken name: want USERNAME_ALREADY_EXISTS, got %s", r.Raw)
	}

	// The owner chooses a free name: the account has it, and nothing is left to choose.
	chosen := unique("Duena Real")
	r = do(t, http.MethodPost, "/api/v1/users/name", session, map[string]any{"username": chosen})
	expect(t, r, http.StatusOK, "choose the name")
	if str(r.Body, "user", "name") != chosen {
		t.Fatalf("choose the name: want %q, got %s", chosen, r.Raw)
	}
	r = do(t, http.MethodGet, "/api/v1/users/"+squatter.ID, session, nil)
	expect(t, r, http.StatusOK, "read the account with the same session")
	if str(r.Body, "user", "name") != chosen {
		t.Fatalf("the account: want the chosen name %q, got %s", chosen, r.Raw)
	}
	r = do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": ownerToken})
	expect(t, r, http.StatusOK, "google verify after choosing")
	if required, _ := field(r.Body, "user", "name_required").(bool); required || str(r.Body, "user", "username") != chosen {
		t.Fatalf("google verify after choosing: want the chosen name and nothing to choose, got %s", r.Raw)
	}
	if removed, _ := r.Body["password_removed"].(bool); removed {
		t.Fatalf("google verify after choosing: the notice was due only until the name, got %s", r.Raw)
	}

	// ACC-E30: once chosen, the name does not change through this operation.
	r = do(t, http.MethodPost, "/api/v1/users/name", session, map[string]any{"username": unique("Otra")})
	expect(t, r, http.StatusConflict, "choose the name again")
	if str(r.Body, "code") != "NAME_NOT_PENDING" {
		t.Fatalf("choose again: want NAME_NOT_PENDING, got %s", r.Raw)
	}

	// ACC-E13: without a session nobody chooses a name.
	r = do(t, http.MethodPost, "/api/v1/users/name", "", map[string]any{"username": unique("Nadie")})
	expect(t, r, http.StatusUnauthorized, "choose a name without a session")
}

func testVerifiedAccountKeepsItsName(t *testing.T) {
	owner := participantSignUp(t, "Verificada")
	token := "e2e:" + unique("google-verified") + ":" + owner.Email + ":" + unique("Otro Nombre")

	r := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{"token": token})
	expect(t, r, http.StatusOK, "google verify of an account with its email verified")
	if required, _ := field(r.Body, "user", "name_required").(bool); required {
		t.Fatalf("google verify: the account was the owner's, nothing to choose; got %s", r.Raw)
	}
	if str(r.Body, "user", "username") != "Verificada" {
		t.Fatalf("google verify: want the account's own name, got %s", r.Raw)
	}
}

func testPasswordSignInAsksForThePendingName(t *testing.T) {
	squatter := signUp(t, "Ocupante")
	r := do(t, http.MethodPost, "/api/v1/auth/google/verify", "", map[string]any{
		"token": "e2e:" + unique("google-owner") + ":" + squatter.Email + ":" + unique("Duena"),
	})
	expect(t, r, http.StatusOK, "the owner signs in with Google and leaves the name step")

	// The owner defines a password with the recovery link (ACC-06) and signs in with it.
	r = do(t, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": squatter.Email})
	expect(t, r, http.StatusOK, "forgot password")
	m := resetToken.FindStringSubmatch(mailTo(t, squatter.Email, "Recuperación de contraseña"))
	if m == nil {
		t.Fatalf("no reset link in the email")
	}
	r = do(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]any{"token": m[1], "password": "clave-de-la-duena"})
	expect(t, r, http.StatusOK, "the owner defines the password")

	r = do(t, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": squatter.Email, "password": "clave-de-la-duena"})
	expect(t, r, http.StatusOK, "log in with the new password")
	if required, _ := field(r.Body, "user", "name_required").(bool); !required {
		t.Fatalf("log in: the name is still to choose, got %s", r.Raw)
	}
	chosen := unique("Duena Clave")
	r = do(t, http.MethodPost, "/api/v1/users/name", str(r.Body, "token"), map[string]any{"username": chosen})
	expect(t, r, http.StatusOK, "choose the name with the password session")
	if str(r.Body, "user", "name") != chosen {
		t.Fatalf("choose the name: want %q, got %s", chosen, r.Raw)
	}
}
