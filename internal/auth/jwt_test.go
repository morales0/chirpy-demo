package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// Make sure that you can create and validate JWTs, and that expired tokens are rejected and JWTs signed with the wrong secret are rejected.

func TestMakeJWT(t *testing.T) {
	uuid := uuid.New()
	tokenSecret := "chirpy secret"
	expiresIn := time.Duration(1 * time.Minute)

	tokenStr, err := MakeJWT(uuid, tokenSecret, expiresIn)
	if err != nil || tokenStr == "" {
		t.Errorf("Failed to make JWT: %v", err)
		return
	}
}

func TestValidateJWT(t *testing.T) {
	uuid := uuid.New()
	tokenSecret := "chirpy secret"
	expiresIn := time.Duration(1 * time.Minute)

	tokenStr, err := MakeJWT(uuid, tokenSecret, expiresIn)
	if err != nil || tokenStr == "" {
		t.Errorf("Failed to make JWT: %v", err)
	}

	validated, err := ValidateJWT(tokenStr, tokenSecret)
	if err != nil {
		t.Errorf("Failed to validate JWT: %v", err)
		return
	}

	if validated != uuid {
		t.Errorf("Failed to validate JWT: Wrong output")
		return
	}
}

func TestExpiredTokensAreRejected(t *testing.T) {
	uuid := uuid.New()
	tokenSecret := "chirpy secret"
	expiresIn := time.Duration(1 * time.Second)

	tokenStr, err := MakeJWT(uuid, tokenSecret, expiresIn)
	if err != nil || tokenStr == "" {
		t.Errorf("Failed to make JWT: %v", err)
	}

	time.Sleep(2 * time.Second)
	validated, err := ValidateJWT(tokenStr, tokenSecret)

	if err == nil {
		t.Errorf("Failed to reject expired JWT: %v, %v", err, validated)
		return
	}
}

func TestWrongSecretRejected(t *testing.T) {
	uuid := uuid.New()
	tokenSecret := "chirpy secret"
	expiresIn := time.Duration(1 * time.Minute)

	tokenStr, err := MakeJWT(uuid, tokenSecret, expiresIn)
	if err != nil || tokenStr == "" {
		t.Errorf("Failed to make JWT: %v", err)
	}

	validated, err := ValidateJWT(tokenStr, "wrong secret")

	if err == nil {
		t.Errorf("Failed to reject JWT with wrong secret: %v, %v", err, validated)
		return
	}
}

//Write a test for getbearertoken
