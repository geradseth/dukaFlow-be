package user

import (
	"context"
	"errors"
	"time"

	sharedmodel "github.com/geradseth/dukaFlow/core/shared-model"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type UserType string
type UserRole string

const (
	AdminUserType  UserType = "admin"
	NormalUserType UserType = "normal"
)

const (
	AdminUserRole       UserRole = "ADMIN"
	OwnerUserRole       UserRole = "OWNER"
	StoreKeeperUserRole UserRole = "STOREKEEPER"
	ShopKeeperUserRole  UserRole = "SHOPKEEPER"
	ManagerUserRole     UserRole = "MANAGER"
)

var (
	ErrEmailAlreadyExists = errors.New("email already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionNotFound    = errors.New("session not found or revoked")
)

type UserDtoInput struct {
	Email       string `json:"email"`
	FullName    string `json:"fullName"`
	PhoneNumber string `json:"phoneNumber"`
	Password    string `json:"password"`
}

type User struct {
	sharedmodel.BaseEntity
	PhoneNumber        string         `gorm:"type varchar(12);not null" json:"phone_number"`
	FullName           string         `gorm:"type varchar(100);not null" json:"full_name"`
	OwnerID            *uuid.UUID     `gorm:"type:uuid;index" json:"owner_id,omitempty"`
	Owner              *User          `gorm:"foreignKey:OwnerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Email              string         `gorm:"type:varchar(150);not null;uniqueIndex" json:"email"`
	PasswordHash       []byte         `gorm:"type varchar(250);not null" json:"-"`
	MustChangePassword bool           `gorm:"not null;default:false" json:"mustChangePassword"`
	UserType           UserType       `gorm:"type:varchar(50);not null" json:"user_type"`
	Role               UserRole       `gorm:"type:varchar(50);not null" json:"role,omitempty"`
	Metadata           datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"` // e.g., preferences, bank payout details
}

// Auth Model: tracks an active/revoked login session for logout & token revocation.
type AuthSession struct {
	ID        string    `gorm:"type:uuid;primaryKey"`
	UserID    string    `gorm:"type:uuid;index;not null"`
	TokenHash string    `gorm:"uniqueIndex;not null"` // Store hash of session/refresh token, not raw token
	Revoked   bool      `gorm:"not null;default:false"`
	ExpiresAt time.Time `gorm:"not null"`
	CreatedAt time.Time
}

// TokenPair is returned on login/register without exposing internal DB session fields.
type TokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	Expiry int64 `json:"expiry"`
}

type UserRepository interface {
	Create(ctx context.Context, u *User) error
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id string) (*User, error)
	UpdatePassword(ctx context.Context, id string, passwordHash []byte, mustChange bool) error
}

type AuthSessionRepository interface {
	CreateSession(ctx context.Context, s *AuthSession) error
	GetActiveSession(ctx context.Context, tokenHash string, now time.Time) (*AuthSession, error)
	RotateSession(ctx context.Context, oldTokenHash string, now time.Time, replacement *AuthSession) error
	RevokeByTokenHash(ctx context.Context, tokenHash string) error
}
