package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	AccessTokenTTL  = 25 * time.Minute
	RefreshTokenTTL = 7 * 24 * time.Hour
)

var ErrPasswordPolicy = errors.New("new password must be between 8 and 72 bytes")

type AuthService struct {
	users    user.UserRepository
	sessions user.AuthSessionRepository
	signJWT  func(userID string, mustChangePassword bool, ttl time.Duration) (string, error)
}

func NewAuthService(
	users user.UserRepository,
	sessions user.AuthSessionRepository,
	signJWT func(userID string, mustChangePassword bool, ttl time.Duration) (string, error),
) *AuthService {
	return &AuthService{
		users:    users,
		sessions: sessions,
		signJWT:  signJWT,
	}
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *AuthService) Register(ctx context.Context, dto *user.UserDtoInput) (*user.User, *user.TokenPair, error) {
	if dto == nil {
		return nil, nil, errors.New("registration input is required")
	}

	normalizedEmail := strings.ToLower(strings.TrimSpace(dto.Email))

	existing, err := s.users.GetByEmail(ctx, normalizedEmail)
	if err != nil {
		return nil, nil, err
	}
	if existing != nil {
		return nil, nil, user.ErrEmailAlreadyExists
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now().UTC()
	user := &user.User{
		ID:           uuid.New(),
		Email:        normalizedEmail,
		FullName:     strings.TrimSpace(dto.FullName),
		PhoneNumber:  dto.PhoneNumber,
		UserType:     user.NormalUserType,
		Role:         user.OwnerUserRole,
		PasswordHash: hashed,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.users.Create(ctx, user); err != nil {
		return nil, nil, err
	}

	tokens, err := s.issueSession(ctx, user.ID.String(), false)
	if err != nil {
		return nil, nil, err
	}

	return user, tokens, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*user.User, *user.TokenPair, error) {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))

	usr, err := s.users.GetByEmail(ctx, normalizedEmail)

	if err != nil {
		return nil, nil, err
	}
	// Compare password even if user is nil? With nil user we return ErrInvalidCredentials
	if usr == nil || !usr.Active || bcrypt.CompareHashAndPassword([]byte(usr.PasswordHash), []byte(password)) != nil {
		return nil, nil, user.ErrInvalidCredentials
	}

	tokens, err := s.issueSession(ctx, usr.ID.String(), usr.MustChangePassword)
	if err != nil {
		return nil, nil, err
	}

	return usr, tokens, nil
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshOrSessionToken string) error {
	return s.sessions.RevokeByTokenHash(ctx, hashToken(rawRefreshOrSessionToken))
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (*user.User, *user.TokenPair, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil, nil, user.ErrSessionNotFound
	}
	now := time.Now().UTC()
	current, err := s.sessions.GetActiveSession(ctx, hashToken(rawRefreshToken), now)
	if err != nil {
		return nil, nil, err
	}
	account, err := s.users.GetByID(ctx, current.UserID)
	if err != nil {
		return nil, nil, err
	}
	if account == nil || !account.Active {
		if err := s.sessions.RevokeByTokenHash(ctx, current.TokenHash); err != nil && !errors.Is(err, user.ErrSessionNotFound) {
			return nil, nil, err
		}
		return nil, nil, user.ErrInvalidCredentials
	}
	tokens, replacement, err := s.newSessionTokens(account.ID.String(), account.MustChangePassword)
	if err != nil {
		return nil, nil, err
	}
	if err := s.sessions.RotateSession(ctx, current.TokenHash, now, replacement); err != nil {
		return nil, nil, err
	}
	return account, tokens, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) (*user.TokenPair, error) {
	if len(newPassword) < 8 || len(newPassword) > 72 {
		return nil, ErrPasswordPolicy
	}
	usr, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if usr == nil || !usr.Active || bcrypt.CompareHashAndPassword(usr.PasswordHash, []byte(currentPassword)) != nil {
		return nil, user.ErrInvalidCredentials
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	if err := s.users.UpdatePassword(ctx, userID, hashed, false); err != nil {
		return nil, err
	}
	return s.issueSession(ctx, userID, false)
}

func (s *AuthService) issueSession(ctx context.Context, userID string, mustChangePassword bool) (*user.TokenPair, error) {
	tokens, session, err := s.newSessionTokens(userID, mustChangePassword)
	if err != nil {
		return nil, err
	}
	if err := s.sessions.CreateSession(ctx, session); err != nil {
		return nil, err
	}
	return tokens, nil
}

func (s *AuthService) newSessionTokens(userID string, mustChangePassword bool) (*user.TokenPair, *user.AuthSession, error) {
	accessToken, err := s.signJWT(userID, mustChangePassword, AccessTokenTTL)
	if err != nil {
		return nil, nil, err
	}

	rawSessionToken, err := randomToken(32)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now().UTC()
	session := &user.AuthSession{
		ID:        uuid.NewString(),
		UserID:    userID,
		TokenHash: hashToken(rawSessionToken),
		Revoked:   false,
		ExpiresAt: now.Add(RefreshTokenTTL),
		CreatedAt: now,
	}
	expiry := AccessTokenTTL.Milliseconds()

	tokens := &user.TokenPair{
		AccessToken:  accessToken,
		RefreshToken: rawSessionToken,
		Expiry: expiry,
	}
	fmt.Printf("Tokens Pair: %v", tokens)
	return tokens, session, nil
}
