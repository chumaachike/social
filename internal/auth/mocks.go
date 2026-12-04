package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type TestAuthenticator struct{}

const secret = "test"

func (a *TestAuthenticator) GenerateToken(_ jwt.Claims) (string, error) {
	claims := jwt.MapClaims{
		"aud": "test-aud",
		"iss": "test-aud",
		"sub": "1",
		"exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString([]byte(secret))
}

func (a *TestAuthenticator) ValidateToken(token string) (*jwt.Token, error) {
	return jwt.Parse(token, func(t *jwt.Token) (any, error) {
		return []byte(secret), nil
	},
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithAudience("test-aud"),
		jwt.WithIssuer("test-aud"),
		jwt.WithExpirationRequired(),
	)
}
