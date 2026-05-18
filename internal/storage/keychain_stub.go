//go:build !darwin

package storage

import "errors"

func keychainSave(service, account string, secret []byte) error { return errors.New("darwin only") }
func keychainLoad(service, account string) ([]byte, error) { return nil, errors.New("darwin only") }
func keychainDelete(service, account string) error { return errors.New("darwin only") }
