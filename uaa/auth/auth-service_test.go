package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
)

type testUserRepository struct {
	created *user.User
	byID    *user.User
}

func (r *testUserRepository) Create(_ context.Context, u *user.User) error {
	r.created = u
	return nil
}

func (r *testUserRepository) GetByEmail(context.Context, string) (*user.User, error) {
	return nil, nil
}

func (r *testUserRepository) GetByID(context.Context, string) (*user.User, error) {
	return r.byID, nil
}

func (r *testUserRepository) UpdatePassword(context.Context, string, []byte, bool) error {
	return nil
}

type testSessionRepository struct {
	created     *user.AuthSession
	active      *user.AuthSession
	rotatedFrom string
	replacement *user.AuthSession
}

func (r *testSessionRepository) CreateSession(_ context.Context, session *user.AuthSession) error {
	r.created = session
	return nil
}

func (r *testSessionRepository) RevokeByTokenHash(context.Context, string) error {
	return nil
}

func (r *testSessionRepository) GetActiveSession(_ context.Context, tokenHash string, now time.Time) (*user.AuthSession, error) {
	if r.active == nil || r.active.TokenHash != tokenHash || r.active.Revoked || !r.active.ExpiresAt.After(now) {
		return nil, user.ErrSessionNotFound
	}
	return r.active, nil
}

func (r *testSessionRepository) RotateSession(_ context.Context, oldTokenHash string, now time.Time, replacement *user.AuthSession) error {
	if r.active == nil || r.active.TokenHash != oldTokenHash || r.active.Revoked || !r.active.ExpiresAt.After(now) {
		return user.ErrSessionNotFound
	}
	if replacement.UserID != r.active.UserID {
		return errors.New("replacement user does not match session")
	}
	r.rotatedFrom = oldTokenHash
	r.active.Revoked = true
	r.replacement = replacement
	return nil
}

func TestRegisterAssignsOwnerRole(t *testing.T) {
	users := &testUserRepository{}
	sessions := &testSessionRepository{}
	service := NewAuthService(users, sessions, func(_ string, _ bool, _ time.Duration) (string, error) {
		return "access-token", nil
	})

	created, tokens, err := service.Register(context.Background(), &user.UserDtoInput{
		Email:       "  OWNER@example.com ",
		FullName:    "Owner",
		PhoneNumber: "123456789",
		Password:    "long-enough-password",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if created.Role != user.OwnerUserRole || users.created.Role != user.OwnerUserRole {
		t.Fatalf("Register() role = %q; want %q", created.Role, user.OwnerUserRole)
	}
	if created.UserType != user.NormalUserType {
		t.Fatalf("Register() user type = %q; want %q", created.UserType, user.NormalUserType)
	}
	if tokens == nil || tokens.AccessToken != "access-token" || sessions.created == nil {
		t.Fatal("Register() did not create an authenticated session")
	}
	if created.Email != "owner@example.com" {
		t.Fatalf("Register() email = %q; want normalized email", created.Email)
	}
}

func TestRefreshRotatesRefreshToken(t *testing.T) {
	rawRefreshToken := "current-refresh-token"
	account := &user.User{
		ID:                 uuid.New(),
		Active:             true,
		MustChangePassword: true,
	}
	currentSession := &user.AuthSession{
		ID:        "current-session",
		UserID:    account.ID.String(),
		TokenHash: hashToken(rawRefreshToken),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	users := &testUserRepository{byID: account}
	sessions := &testSessionRepository{active: currentSession}
	service := NewAuthService(users, sessions, func(userID string, mustChange bool, ttl time.Duration) (string, error) {
		if userID != account.ID.String() || !mustChange || ttl != AccessTokenTTL {
			t.Fatalf("signJWT called with (%q, %v, %v)", userID, mustChange, ttl)
		}
		return "new-access-token", nil
	})

	refreshedUser, tokens, err := service.Refresh(context.Background(), rawRefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if refreshedUser != account || tokens == nil || tokens.AccessToken != "new-access-token" {
		t.Fatal("Refresh() did not return the account and new access token")
	}
	if tokens.RefreshToken == "" || tokens.RefreshToken == rawRefreshToken {
		t.Fatal("Refresh() did not rotate the refresh token")
	}
	if sessions.rotatedFrom != hashToken(rawRefreshToken) || !currentSession.Revoked {
		t.Fatal("Refresh() did not revoke the previous refresh token")
	}
	if sessions.replacement == nil || sessions.replacement.TokenHash != hashToken(tokens.RefreshToken) {
		t.Fatal("Refresh() did not persist the replacement token hash")
	}
}

func TestRefreshRejectsExpiredOrUnknownRefreshToken(t *testing.T) {
	service := NewAuthService(&testUserRepository{}, &testSessionRepository{}, func(string, bool, time.Duration) (string, error) {
		t.Fatal("signJWT must not be called for an invalid refresh token")
		return "", nil
	})
	if _, _, err := service.Refresh(context.Background(), "unknown-token"); !errors.Is(err, user.ErrSessionNotFound) {
		t.Fatalf("Refresh() error = %v, want ErrSessionNotFound", err)
	}
}
