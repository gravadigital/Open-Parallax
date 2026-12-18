//go:build e2e

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// Error responses never carry the text of an internal error (NFR-04); the validation detail of
// the request (ACC-E1) stays.
func TestErrorResponsesHideInternalText(t *testing.T) {
	t.Run("[NFR-04][652-AC-01][ACC-E13] a malformed session token is rejected with a fixed message", func(t *testing.T) {
		for _, token := range []string{"not-a-jwt", "eyJhbGciOiJIUzI1NiJ9.e30.invalid"} {
			r := do(t, http.MethodGet, "/api/v1/notifications", token, nil)
			expect(t, r, http.StatusUnauthorized, "malformed token")
			if got := str(r.Body, "error"); got != "UNAUTHORIZED" {
				t.Fatalf("error = %q, want UNAUTHORIZED", got)
			}
			msg := str(r.Body, "message")
			if msg != "Invalid token" {
				t.Fatalf("message = %q: it must be fixed, never the parser's text", msg)
			}
			for _, leak := range []string{"parse", "malformed", "segment", "signature"} {
				if strings.Contains(strings.ToLower(string(r.Raw)), leak) {
					t.Fatalf("the response describes the token failure: %s", r.Raw)
				}
			}
		}
	})

	t.Run("[NFR-04][652-AC-01][ACC-E1] a payload that fails validation keeps the detail of each field", func(t *testing.T) {
		r := do(t, http.MethodPost, "/api/v1/users", "", map[string]any{"name": "Ana", "email": "not-an-email", "password": "short"})
		expect(t, r, http.StatusBadRequest, "invalid payload")
		if got := str(r.Body, "code"); got != "INVALID_PAYLOAD" {
			t.Fatalf("code = %q, want INVALID_PAYLOAD", got)
		}
		details := str(r.Body, "details")
		if !strings.Contains(details, "Email") || !strings.Contains(details, "Password") {
			t.Fatalf("details = %q: the field-level detail must stay", details)
		}
	})
}
