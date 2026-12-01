package repository

import (
	"context"
	"errors"
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GormUserRepository struct {
	db *gorm.DB
}

func NewGormUserRepository(db *gorm.DB) *GormUserRepository {
	return &GormUserRepository{db: db}
}

func (r *GormUserRepository) Create(ctx context.Context, u *user.User) error {
	err := r.db.WithContext(ctx).Create(u).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return user.ErrEmailAlreadyExists
	}
	return err
}

func (r *GormUserRepository) GetByEmail(ctx context.Context, email string) (*user.User, error) {
	var u user.User

	err := r.db.WithContext(ctx).Where("email = ?", email).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *GormUserRepository) GetByID(ctx context.Context, id string) (*user.User, error) {
	var u user.User
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *GormUserRepository) UpdatePassword(ctx context.Context, id string, passwordHash []byte, mustChange bool) error {
	return r.db.WithContext(ctx).Model(&user.User{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"password_hash":        passwordHash,
			"must_change_password": mustChange,
		}).Error
}

type GormAuthSessionRepository struct {
	db *gorm.DB
}

func NewGormAuthSessionRepository(db *gorm.DB) *GormAuthSessionRepository {
	return &GormAuthSessionRepository{db: db}
}

func (r *GormAuthSessionRepository) CreateSession(ctx context.Context, s *user.AuthSession) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *GormAuthSessionRepository) GetActiveSession(ctx context.Context, tokenHash string, now time.Time) (*user.AuthSession, error) {
	var session user.AuthSession
	err := r.db.WithContext(ctx).
		Where("token_hash = ? AND revoked = ? AND expires_at > ?", tokenHash, false, now).
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, user.ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (r *GormAuthSessionRepository) RotateSession(ctx context.Context, oldTokenHash string, now time.Time, replacement *user.AuthSession) error {
	if replacement == nil {
		return errors.New("replacement auth session is required")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current user.AuthSession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("token_hash = ? AND revoked = ? AND expires_at > ?", oldTokenHash, false, now).
			First(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return user.ErrSessionNotFound
		}
		if err != nil {
			return err
		}
		if replacement.UserID != current.UserID || replacement.ID == "" ||
			replacement.TokenHash == "" || !replacement.ExpiresAt.After(now) {
			return errors.New("replacement auth session is invalid")
		}
		var account user.User
		if err := tx.Where("id = ? AND active = ?", current.UserID, true).First(&account).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return user.ErrInvalidCredentials
		} else if err != nil {
			return err
		}
		result := tx.Model(&user.AuthSession{}).
			Where("id = ? AND revoked = ? AND expires_at > ?", current.ID, false, now).
			Update("revoked", true)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return user.ErrSessionNotFound
		}
		return tx.Create(replacement).Error
	})
}

func (r *GormAuthSessionRepository) RevokeByTokenHash(ctx context.Context, tokenHash string) error {

	res := r.db.WithContext(ctx).
		Model(&user.AuthSession{}).
		Where("token_hash = ? AND revoked = ?", tokenHash, false).
		Update("revoked", true)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return user.ErrSessionNotFound
	}
	return nil
}
