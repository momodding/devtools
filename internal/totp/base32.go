package totp

import (
	"encoding/base32"
	"strings"
)

func DecodeBase32(input string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r == '=' || r == ' ' || r == '\n' || r == '\t' || r == '\r':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 32
		default:
			return r
		}
	}, input)
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
}
