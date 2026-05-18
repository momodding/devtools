package totp

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"

	"devtools-wails/internal/model"
)

func Generate(secret []byte, timeSec int64, digits, period int, alg model.Algorithm) (string, error) {
	if len(secret) == 0 || period <= 0 || digits < 6 || digits > 8 {
		return "", fmt.Errorf("invalid totp params")
	}
	counter := uint64(timeSec / int64(period))
	otp, err := hotp(secret, counter, digits, alg)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, otp), nil
}

func SecondsRemaining(timeSec int64, period int) int { return period - int(timeSec%int64(period)) }

func hotp(key []byte, counter uint64, digits int, alg model.Algorithm) (int, error) {
	var mac hash.Hash
	switch alg {
	case model.SHA1:
		mac = hmac.New(sha1.New, key)
	case model.SHA256:
		mac = hmac.New(sha256.New, key)
	case model.SHA512:
		mac = hmac.New(sha512.New, key)
	default:
		return 0, fmt.Errorf("unsupported algorithm")
	}
	msg := [8]byte{}
	for i := 7; i >= 0; i-- {
		msg[i] = byte(counter & 0xff)
		counter >>= 8
	}
	mac.Write(msg[:])
	h := mac.Sum(nil)
	o := h[len(h)-1] & 0x0f
	bin := (int(h[o]&0x7f) << 24) | (int(h[o+1]&0xff) << 16) | (int(h[o+2]&0xff) << 8) | int(h[o+3]&0xff)
	mod := 1
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return bin % mod, nil
}
