package hub

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	// MinPasswordLen is the shortest password a person may choose, in characters.
	MinPasswordLen = 12
	// maxPasswordBytes is bcrypt's limit; longer passwords are refused
	// rather than silently cut.
	maxPasswordBytes = 72
	generatedLen     = 20
	// passwordAlphabet leaves out characters that are easy to confuse
	// when read aloud or copied by hand (0/O, 1/l/I).
	passwordAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	ErrPasswordTooShort = fmt.Errorf("password must be at least %d characters", MinPasswordLen)
	ErrPasswordTooLong  = fmt.Errorf("password must be at most %d bytes", maxPasswordBytes)
)

// dummyHash is compared against when a username does not exist, so a
// missing user costs the same time as a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("kite-no-such-user"), bcrypt.DefaultCost)

// CheckPasswordRules checks a password a person chose.
func CheckPasswordRules(pw string) error {
	if len(pw) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	if utf8.RuneCountInString(pw) < MinPasswordLen {
		return ErrPasswordTooShort
	}
	return nil
}

// HashPassword hashes a password with bcrypt. Only bcrypt's length limit is
// enforced here; CheckPasswordRules covers chosen passwords.
func HashPassword(pw string) ([]byte, error) {
	if len(pw) > maxPasswordBytes {
		return nil, ErrPasswordTooLong
	}
	return bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
}

// CheckPassword reports whether pw matches hash.
func CheckPassword(hash []byte, pw string) bool {
	return bcrypt.CompareHashAndPassword(hash, []byte(pw)) == nil
}

// checkNoUser spends the time of one password check for a username that
// does not exist.
func checkNoUser(pw string) {
	bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
}

// GeneratePassword returns a random password for a new or reset account.
func GeneratePassword() string {
	b := make([]byte, generatedLen)
	for i := range b {
		b[i] = passwordAlphabet[randIndex(len(passwordAlphabet))]
	}
	return string(b)
}

// randIndex returns a uniform random number in [0, n) without modulo bias.
func randIndex(n int) int {
	limit := 256 - 256%n
	var one [1]byte
	for {
		if _, err := rand.Read(one[:]); err != nil {
			panic(err) // crypto/rand does not fail on supported systems
		}
		if int(one[0]) < limit {
			return int(one[0]) % n
		}
	}
}

// newSessionToken returns a fresh token for the cookie and the hash to store.
func newSessionToken() (string, []byte) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	tok := base64.RawURLEncoding.EncodeToString(raw)
	return tok, hashToken(tok)
}

// hashToken is what the store keeps for a session token.
func hashToken(tok string) []byte {
	sum := sha256.Sum256([]byte(tok))
	return sum[:]
}
