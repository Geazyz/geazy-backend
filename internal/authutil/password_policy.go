package authutil

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	MinPasswordLength = 10
	MaxPasswordLength = 128
)

var ErrWeakPassword = errors.New("password is too weak")

// weakPasswords is a deliberately small blocklist for the most common
// passwords. Production systems should use a larger list (for example
// Have I Been Pwned's k-anonymity API or zxcvbn).
var weakPasswords = map[string]struct{}{
	"1234567890":   {},
	"password":     {},
	"password1":    {},
	"password123":  {},
	"qwerty12345":  {},
	"qwertyuiop":   {},
	"letmein123":   {},
	"admin12345":   {},
	"iloveyou":     {},
	"sayang123":    {},
	"rahasia123":   {},
	"geazy12345":   {},
	"12345678910":  {},
	"1234512345":   {},
	"password!23":  {},
	"kata sandi":   {},
	"katasandi123": {},
}

// ValidatePassword applies NIST-style length rules plus a small common-password
// blocklist, and rejects passwords containing the account email or display name.
func ValidatePassword(password, email, displayName string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return ErrWeakPassword
	}
	if strings.TrimSpace(password) == "" {
		return ErrWeakPassword
	}
	if _, ok := weakPasswords[strings.ToLower(password)]; ok {
		return ErrWeakPassword
	}
	lower := strings.ToLower(password)
	if email != "" {
		local := strings.SplitN(strings.ToLower(email), "@", 2)[0]
		if len(local) >= 4 && strings.Contains(lower, local) {
			return ErrWeakPassword
		}
	}
	if displayName != "" {
		name := strings.ToLower(strings.ReplaceAll(displayName, " ", ""))
		if len(name) >= 4 && strings.Contains(strings.ReplaceAll(lower, " ", ""), name) {
			return ErrWeakPassword
		}
	}
	return nil
}
