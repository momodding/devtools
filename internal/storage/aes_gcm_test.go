package storage

import "testing"

func TestAESRoundTrip(t *testing.T) {
	k, err := GenerateAESKey()
	if err != nil { t.Fatal(err) }
	pt := []byte("hello")
	ct, err := EncryptAESGCM(k, pt)
	if err != nil { t.Fatal(err) }
	got, err := DecryptAESGCM(k, ct)
	if err != nil { t.Fatal(err) }
	if string(got) != "hello" { t.Fatalf("got %q", got) }
}
