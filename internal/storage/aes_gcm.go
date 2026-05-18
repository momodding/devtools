package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
)

func GenerateAESKey() ([]byte, error) {
	k := make([]byte, 32)
	_, err := io.ReadFull(rand.Reader, k)
	return k, err
}

func EncryptAESGCM(key, plaintext []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, plaintext, nil), nil
}

func DecryptAESGCM(key, blob []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	n := g.NonceSize()
	if len(blob) < n {
		return nil, fmt.Errorf("ciphertext too short")
	}
	return g.Open(nil, blob[:n], blob[n:], nil)
}
