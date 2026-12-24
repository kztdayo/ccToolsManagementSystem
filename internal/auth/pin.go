// Package auth checks the 4-digit password of the app.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strconv"
	"strings"
)

const iterations = 100_000

// ValidPIN reports whether pin is exactly four digits.
func ValidPIN(pin string) bool {
	return len(pin) == 4 && strings.Trim(pin, "0123456789") == ""
}

// HashPIN returns a salted hash to store.
func HashPIN(pin string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pin, salt, iterations, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding.EncodeToString
	return "pbkdf2$" + strconv.Itoa(iterations) + "$" + enc(salt) + "$" + enc(key), nil
}

// VerifyPIN checks pin against a stored hash.
func VerifyPIN(pin, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	n, err := strconv.Atoi(parts[1])
	salt, err2 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err3 := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || err2 != nil || err3 != nil || n < 1 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pin, salt, n, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}
