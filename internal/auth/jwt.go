package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiresIn)),
		Subject:   userID.String(),
	})
	tokenStr, err := token.SignedString([]byte(tokenSecret))

	if err != nil {
		return "", err
	}

	return tokenStr, nil
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(token *jwt.Token) (any, error) {
		return []byte(tokenSecret), nil
	})

	if err != nil {
		return uuid.UUID{}, err
	}

	if claims, ok := token.Claims.(*jwt.RegisteredClaims); ok {
		parsedID, err := uuid.Parse(claims.Subject)
		if err != nil {
			return uuid.UUID{}, err
		}

		return parsedID, nil
	}

	return uuid.UUID{}, nil
}

// This function will look for the Authorization header and
// return the TOKEN_STRING if it exists. Strip the Bearer.
// Return an error if it doesn't exist
func GetBearerToken(headers http.Header) (string, error) {
	bearer := headers.Get("Authorization")
	token, found := strings.CutPrefix(bearer, "Bearer")
	if !found {
		return "", http.ErrNoCookie
	}
	token = strings.TrimSpace(token)
	return token, nil
}
