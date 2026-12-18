//go:build e2e

package e2e

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test stack (docker-compose.test.yml) raises the access limits to this value. Every test is
// a client of its own (clientOf); each test here also uses up, on purpose, the limit of an address
// of its own (X-Forwarded-For) that no other request of the run uses.
const testAccessLimit = 100

// The attempts per client and minute on signing in, creating an account and asking to recover
// the password (#650), over HTTP against the product up: every attempt counts, valid or not, and
// the one over the limit is refused with 429 TOO_MANY_REQUESTS without doing anything.
func TestAccessAttemptLimits(t *testing.T) {
	t.Run("[ACC-E25] a client over the login attempts per minute gets 429 TOO_MANY_REQUESTS and no session", testLoginAttemptsLimit)
	t.Run("[ACC-E26] a client over the registration attempts per minute gets 429 TOO_MANY_REQUESTS and no account", testRegistrationAttemptsLimit)
	t.Run("[ACC-E27] a client over the recovery attempts per minute gets 429 TOO_MANY_REQUESTS and no email", testRecoveryAttemptsLimit)
}

func expectOverTheLimit(t *testing.T, r response, what string) {
	t.Helper()
	expect(t, r, http.StatusTooManyRequests, what)
	if str(r.Body, "code") != "TOO_MANY_REQUESTS" {
		t.Fatalf("%s: want TOO_MANY_REQUESTS, got %s", what, r.Raw)
	}
	// Retry-After: the seconds until the client's next minute.
	if secs, err := strconv.Atoi(r.Header.Get("Retry-After")); err != nil || secs < 1 || secs > 60 {
		t.Fatalf("%s: Retry-After %q, want 1 to 60 seconds", what, r.Header.Get("Retry-After"))
	}
}

func testLoginAttemptsLimit(t *testing.T) {
	ana := signUp(t, "AnaLimite")
	client := newClientAddress()
	for i := 0; i < testAccessLimit; i++ {
		r := doFrom(t, client, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": ana.Email, "password": "not-her-password"})
		expect(t, r, http.StatusUnauthorized, "a wrong password within the limit")
	}
	// The right password, over the limit, does not sign in either.
	r := doFrom(t, client, http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": ana.Email, "password": "e2e-password-123"})
	expectOverTheLimit(t, r, "the login over the limit")
	if str(r.Body, "token") != "" {
		t.Fatalf("over the limit: a session was issued: %s", r.Raw)
	}
	// Another client signs in, and the other limits of this client are not affected.
	r = doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": ana.Email, "password": "e2e-password-123"})
	expect(t, r, http.StatusOK, "another client")
	r = doFrom(t, client, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": ana.Email})
	expect(t, r, http.StatusOK, "the recovery of the client over the login limit")
}

func testRegistrationAttemptsLimit(t *testing.T) {
	client := newClientAddress()
	for i := 0; i < testAccessLimit; i++ {
		r := doFrom(t, client, http.MethodPost, "/api/v1/users", "", map[string]any{"name": "Sin email"})
		expect(t, r, http.StatusBadRequest, "an incomplete registration within the limit")
	}
	email := strings.ToLower(unique("Nadie")) + "@example.com"
	r := doFrom(t, client, http.MethodPost, "/api/v1/users", "", map[string]any{"name": "Nadie", "email": email, "password": "e2e-password-123"})
	expectOverTheLimit(t, r, "the registration over the limit")
	// The account was not created and nothing was sent.
	r = doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/authenticate", "", map[string]any{"email": email, "password": "e2e-password-123"})
	expect(t, r, http.StatusUnauthorized, "the account over the limit does not exist")
	if n := mailCount(t, email, "Confirma tu email"); n != 0 {
		t.Fatalf("over the limit: %d verification emails sent", n)
	}
	// Another client registers.
	r = doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users", "", map[string]any{"name": "Nadie", "email": email, "password": "e2e-password-123"})
	expect(t, r, http.StatusCreated, "another client")
}

func testRecoveryAttemptsLimit(t *testing.T) {
	ana := signUp(t, "AnaRecupera")
	client := newClientAddress()
	for i := 0; i < testAccessLimit; i++ {
		r := doFrom(t, client, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": "not-an-email"})
		expect(t, r, http.StatusBadRequest, "an invalid recovery within the limit")
	}
	r := doFrom(t, client, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": ana.Email})
	expectOverTheLimit(t, r, "the recovery over the limit")
	time.Sleep(2 * time.Second)
	if n := mailCount(t, ana.Email, "Recuperación de contraseña"); n != 0 {
		t.Fatalf("over the limit: %d recovery emails sent", n)
	}
	// Another client is not affected.
	r = doFrom(t, newClientAddress(), http.MethodPost, "/api/v1/users/forgot-password", "", map[string]any{"email": ana.Email})
	expect(t, r, http.StatusOK, "another client")
	mailTo(t, ana.Email, "Recuperación de contraseña")
}
