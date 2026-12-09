package util

import (
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"golang.org/x/crypto/bcrypt"
	"strings"
)

// SSHOnlyPassword is an explicitly disabled password verifier.
const SSHOnlyPassword = "!1s-ui:ssh-only"
const longPasswordPrefix = "$1s-sha384-bcrypt$"

func IsHashedPassword(stored string) bool {
	return stored == SSHOnlyPassword || strings.HasPrefix(stored, "$2") || strings.HasPrefix(stored, longPasswordPrefix)
}
func longPasswordInput(plain string) []byte {
	digest := sha512.Sum384([]byte(plain))
	return []byte(base64.RawStdEncoding.EncodeToString(digest[:]))
}
func HashPassword(plain string) (string, error) {
	input := []byte(plain)
	prefix := ""
	if len(input) > 72 {
		input = longPasswordInput(plain)
		prefix = longPasswordPrefix
	}
	hash, err := bcrypt.GenerateFromPassword(input, bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return prefix + string(hash), nil
}
func CheckPassword(plain, stored string) bool {
	if plain == "" || stored == SSHOnlyPassword {
		return false
	}
	if hash, ok := strings.CutPrefix(stored, longPasswordPrefix); ok {
		return bcrypt.CompareHashAndPassword([]byte(hash), longPasswordInput(plain)) == nil
	}
	if strings.HasPrefix(stored, "$2") {
		return len(plain) <= 72 && bcrypt.CompareHashAndPassword([]byte(stored), []byte(plain)) == nil
	}
	return subtle.ConstantTimeCompare([]byte(plain), []byte(stored)) == 1
}
