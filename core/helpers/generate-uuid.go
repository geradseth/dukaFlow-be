package helpers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func NewUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}

	// Set version bits (4) in byte 6: 0100xxxx
	b[6] = (b[6] & 0x0f) | 0x40
	// Set variant bits (RFC 4122 / 9562) in byte 8: 10xxxxxx
	b[8] = (b[8] & 0x3f) | 0x80

	hexStr := hex.EncodeToString(b[:])
	return fmt.Sprintf(
		"%s-%s-%s-%s-%s",
		hexStr[0:8],
		hexStr[8:12],
		hexStr[12:16],
		hexStr[16:20],
		hexStr[20:32],
	), nil
}

// NewHS256Signer returns a function matching:
// func(userID string, mustChangePassword bool, ttl time.Duration) (string, error)
func NewHS256Signer(secret string, issuer string) func(userID string, mustChangePassword bool, ttl time.Duration) (string, error) {
	key := []byte(secret)

	return func(userID string, mustChangePassword bool, ttl time.Duration) (string, error) {
		if len(key) == 0 {
			return "", errors.New("jwt signing secret is empty")
		}
		if userID == "" {
			return "", errors.New("userID is required to sign JWT")
		}

		now := time.Now().UTC()
		claims := struct {
			MustChangePassword bool `json:"must_change_password"`
			jwt.RegisteredClaims
		}{
			MustChangePassword: mustChangePassword,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   userID,
				Issuer:    issuer,
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			},
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		return token.SignedString(key)
	}
}
