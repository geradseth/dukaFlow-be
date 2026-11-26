package middleware

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/geradseth/dukaFlow/core/response"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// AuthUser aggregates context payload to allow single-allocation context storage.
type AuthUser struct {
	UserID             uuid.UUID
	MustChangePassword bool
}

// Private context key type avoids memory/collision collisions across packages.
type contextKey struct{}

var AuthUserKey = contextKey{}

type CustomClaims struct {
	MustChangePassword bool `json:"must_change_password"`
	jwt.RegisteredClaims
}

// AuthMiddleware validates JWT Bearer tokens and attaches extracted identities to context.
func AuthMiddleware(secretKey, issuer string) func(http.Handler) http.Handler {
	secretBytes := []byte(secretKey) // Pre-allocate byte slice once at initialization

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(secretBytes) == 0 || issuer == "" {
				response.ErrorOccured(w, http.StatusServiceUnavailable, false, "Authentication is not configured", nil)
				return
			}

			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				response.ErrorOccured(w, http.StatusUnauthorized, false, "Authorization header required", nil)
				return
			}

			// strings.Cut avoids slice allocation from strings.Split
			prefix, tokenString, found := strings.Cut(authHeader, " ")
			if !found || !strings.EqualFold(prefix, "bearer") || tokenString == "" {
				response.JSON(w, http.StatusUnauthorized, false, "Invalid Authorization header format", nil)
				return
			}

			claims := &CustomClaims{}
			token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
				if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
					return nil, errors.New("unexpected signing method")
				}
				return secretBytes, nil
			}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired())

			if err != nil || token == nil || !token.Valid || claims.Subject == "" {
				response.ErrorOccured(w, http.StatusUnauthorized, false, "Invalid or expired token", nil)
				return
			}

			userID, err := uuid.Parse(claims.Subject)
			if err != nil {
				response.ErrorOccured(w, http.StatusUnauthorized, false, "Invalid or expired token", nil)
				return
			}

			user := AuthUser{
				UserID:             userID,
				MustChangePassword: claims.MustChangePassword,
			}
			ctx := context.WithValue(r.Context(), AuthUserKey, user)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequirePasswordChange(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := GetAuthUser(r.Context())
		if ok && authUser.MustChangePassword && r.URL.Path != "/api/v1/auth/password" {
			response.ErrorOccured(w, http.StatusForbidden, false, "Password change required", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// LoggingMiddleware logs incoming HTTP requests for diagnostic and auditing purposes
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s completed in %s", r.Method, r.URL.Path, time.Since(startedAt))
	})
}

// --- Context Helper Functions ---

// GetAuthUser retrieves the authenticated user struct from the request context.
func GetAuthUser(ctx context.Context) (AuthUser, bool) {
	user, ok := ctx.Value(AuthUserKey).(AuthUser)
	return user, ok
}

// GetUserID retrieves the User ID directly from the request context.
func GetUserID(ctx context.Context) (uuid.UUID, bool) {
	if user, ok := GetAuthUser(ctx); ok {
		return user.UserID, true
	}
	return uuid.Nil, false
}
