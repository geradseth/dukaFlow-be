package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/geradseth/dukaFlow/uaa/user"
)

func TestJSONAuthResponseWritesStatusAndExpiry(t *testing.T) {
	rec := httptest.NewRecorder()
	JSONAuthResponse(rec, http.StatusCreated, &user.TokenPair{}, Principal{}, 900)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d; want %d", rec.Code, http.StatusCreated)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q; want application/json", got)
	}

	var body AuthResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ExpiresIn != 900 {
		t.Fatalf("expires_in = %d; want 900", body.ExpiresIn)
	}
}
