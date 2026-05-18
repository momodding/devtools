package totp

import (
	"testing"

	"devtools-wails/internal/model"
)

func TestRFCVectorsSHA1(t *testing.T) {
	secret := []byte("12345678901234567890")
	cases := []struct{ ts int64; want string }{{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"}, {1234567890, "89005924"}}
	for _, c := range cases {
		got, err := Generate(secret, c.ts, 8, 30, model.SHA1)
		if err != nil || got != c.want { t.Fatalf("ts=%d got=%s err=%v", c.ts, got, err) }
	}
}

func TestParseOTPAuth(t *testing.T) {
	v, err := ParseOTPAuth("otpauth://totp/Acme:alice%40example.com?secret=JBSWY3DPEHPK3PXP&issuer=Acme&algorithm=SHA256&digits=8&period=60")
	if err != nil { t.Fatal(err) }
	if v.Issuer != "Acme" || v.Label != "alice@example.com" || v.Algorithm != model.SHA256 || v.Digits != 8 || v.Period != 60 { t.Fatalf("unexpected parse: %+v", v) }
}
