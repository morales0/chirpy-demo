package auth

import (
	"crypto/rand"
	"encoding/hex"
)

func MakeRefreshToken() string {
	var b []byte
	rand.Read(b)
	str := hex.EncodeToString(b)
	return str
}
