package hub

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestHashAndCheck(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse battery") {
		t.Fatal("right password rejected")
	}
	if CheckPassword(h, "correct horse batterx") {
		t.Fatal("wrong password accepted")
	}
}

// Review focus 3: bcrypt only looks at 72 bytes; longer must be refused,
// never silently cut.
func TestPasswordTooLongRejected(t *testing.T) {
	if _, err := HashPassword(strings.Repeat("a", 100)); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("err = %v, want ErrPasswordTooLong", err)
	}
}

func TestPasswordRules(t *testing.T) {
	cases := map[string]error{
		strings.Repeat("a", 11): ErrPasswordTooShort,
		strings.Repeat("a", 12): nil,
		strings.Repeat("a", 72): nil,
		strings.Repeat("a", 73): ErrPasswordTooLong,
		strings.Repeat("é", 6):  ErrPasswordTooShort, // 12 bytes but 6 characters
	}
	for pw, want := range cases {
		if err := CheckPasswordRules(pw); !errors.Is(err, want) {
			t.Errorf("%d chars/%d bytes: err = %v, want %v", len([]rune(pw)), len(pw), err, want)
		}
	}
}

func TestGeneratePasswordUnique(t *testing.T) {
	a, b := GeneratePassword(), GeneratePassword()
	if a == b {
		t.Fatal("two generated passwords are equal")
	}
	if len(a) != 20 {
		t.Fatalf("length %d, want 20", len(a))
	}
	if err := CheckPasswordRules(a); err != nil {
		t.Fatalf("generated password fails the rules: %v", err)
	}
}

func TestSessionTokenHash(t *testing.T) {
	tok, h := newSessionToken()
	if !bytes.Equal(hashToken(tok), h) {
		t.Fatal("hashToken(token) differs from the returned hash")
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token decodes to %d bytes, err %v", len(raw), err)
	}
	if tok2, _ := newSessionToken(); tok2 == tok {
		t.Fatal("two tokens are equal")
	}
}

func TestCheckNoUserDoesNotPanic(t *testing.T) {
	checkNoUser("anything") // costs one bcrypt comparison; result is ignored
}
