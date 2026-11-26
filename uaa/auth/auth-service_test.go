package auth

import (
	"context"
	"testing"
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
)

type testUserRepository struct {
	created *user.User
}

func (r *testUserRepository) Create(_ context.Context, u *user.User) error {
	r.created = u
	return nil
}

func (r *testUserRepository) GetByEmail(context.Context, string) (*user.User, error) {
	return nil, nil
}

func (r *testUserRepository) GetByID(context.Context, string) (*user.User, error) {
	return nil, nil
}

func (r *testUserRepository) UpdatePassword(context.Context, string, []byte, bool) error {
	return nil
}

type testSessionRepository struct {
	created *user.AuthSession
}

func (r *testSessionRepository) CreateSession(_ context.Context, session *user.AuthSession) error {
	r.created = session
	return nil
}

func (r *testSessionRepository) RevokeByTokenHash(context.Context, string) error {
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
