package authn

import (
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		ok       bool
	}{
		{"eight bytes", "abcdefgh", true},
		{"72 bytes", strings.Repeat("a", 72), true},
		{"spaces and symbols", "a b c d !@#$%^&*", true},
		{"too short", "abcdefg", false},
		{"too long", strings.Repeat("a", 73), false},
		// passwd reads one line, so this would set root's password to "abcd".
		{"newline", "abcd\nabcd", false},
		{"carriage return", "abcd\rabcd", false},
		{"trailing newline", "abcdefgh\n", false},
		{"NUL", "abcd\x00abcd", false},
	}

	for _, tc := range cases {
		err := ValidatePassword(tc.password)
		if (err == nil) != tc.ok {
			t.Errorf("%s: ValidatePassword(%q) = %v, want ok %v", tc.name, tc.password, err, tc.ok)
		}
	}
}
