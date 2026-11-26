package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/geradseth/dukaFlow/core/helpers"
	"github.com/google/uuid"
)

func TestAuthMiddlewareAddsSubjectToContext(t *testing.T) {
	const secret = "test-secret-with-at-least-32-characters"
	const issuer = "test-issuer"
	userID := uuid.New()
	token, err := helpers.NewHS256Signer(secret, issuer)(userID.String(), false, time.Minute)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	handler := AuthMiddleware(secret, issuer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID, ok := GetUserID(r.Context())
		if !ok || gotID != userID {
			t.Errorf("GetUserID() = %v, %v; want %v, true", gotID, ok, userID)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d; want %d", rec.Code, http.StatusNoContent)
	}
}

func TestRequirePasswordChangeOnlyAllowsPasswordEndpoint(t *testing.T) {
	handler := RequirePasswordChange(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, test := range []struct {
		path       string
		wantStatus int
	}{
		{path: "/api/v1/auth/password", wantStatus: http.StatusNoContent},
		{path: "/api/v1/shops", wantStatus: http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodGet, test.path, nil)
		ctx := context.WithValue(req.Context(), AuthUserKey, AuthUser{MustChangePassword: true})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req.WithContext(ctx))
		if rec.Code != test.wantStatus {
			t.Errorf("%s status = %d; want %d", test.path, rec.Code, test.wantStatus)
		}
	}
}

func TestAuthMiddlewareRejectsWrongIssuer(t *testing.T) {
	const secret = "test-secret-with-at-least-32-characters"
	token, err := helpers.NewHS256Signer(secret, "wrong-issuer")(uuid.NewString(), false, time.Minute)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	handler := AuthMiddleware(secret, "expected-issuer")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler should not receive a token with the wrong issuer")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; want %d", rec.Code, http.StatusUnauthorized)
	}
}
