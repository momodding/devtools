package totp

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"devtools-wails/internal/model"
)

type ParseResult struct {
	Label        string
	Issuer       string
	SecretBase32 string
	Algorithm    model.Algorithm
	Digits       int
	Period       int
}

func ParseOTPAuth(uri string) (ParseResult, error) {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil {
		return ParseResult{}, err
	}
	if strings.ToLower(u.Scheme) != "otpauth" || strings.ToLower(u.Host) != "totp" {
		return ParseResult{}, fmt.Errorf("unsupported otpauth uri")
	}
	decoded, _ := url.PathUnescape(strings.TrimPrefix(u.Path, "/"))
	issuerFromLabel, label := "", strings.TrimSpace(decoded)
	if i := strings.IndexRune(decoded, ':'); i >= 0 {
		issuerFromLabel = strings.TrimSpace(decoded[:i])
		label = strings.TrimSpace(decoded[i+1:])
	}
	q := u.Query()
	secret := strings.ToUpper(strings.Map(func(r rune) rune {
		if r == '=' || r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, q.Get("secret")))
	if secret == "" {
		return ParseResult{}, fmt.Errorf("missing secret")
	}
	issuer := q.Get("issuer")
	if issuer == "" {
		issuer = issuerFromLabel
	}
	alg := model.SHA1
	switch strings.ToUpper(q.Get("algorithm")) {
	case "", "SHA1":
	case "SHA256":
		alg = model.SHA256
	case "SHA512":
		alg = model.SHA512
	default:
		return ParseResult{}, fmt.Errorf("unsupported algorithm")
	}
	digits := 6
	if v := q.Get("digits"); v != "" {
		digits, err = strconv.Atoi(v)
		if err != nil || digits < 6 || digits > 8 {
			return ParseResult{}, fmt.Errorf("invalid digits")
		}
	}
	period := 30
	if v := q.Get("period"); v != "" {
		period, err = strconv.Atoi(v)
		if err != nil || period <= 0 {
			return ParseResult{}, fmt.Errorf("invalid period")
		}
	}
	if label == "" {
		label = strings.TrimSpace(decoded)
	}
	return ParseResult{Label: label, Issuer: issuer, SecretBase32: secret, Algorithm: alg, Digits: digits, Period: period}, nil
}
