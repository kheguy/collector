package encryption

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
)

// LoadPublicKey читает открытый ключ RSA из PEM файла, пустой путь отключает шифрование
func LoadPublicKey(path string) (*rsa.PublicKey, error) {
	block, err := readKey(path)
	if err != nil || block == nil {
		return nil, err
	}
	var parsed interface{}
	switch block.Type {
	case "PUBLIC KEY":
		parsed, err = x509.ParsePKIXPublicKey(block.Bytes)
	case "RSA PUBLIC KEY":
		parsed, err = x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, fmt.Errorf("unsupported public key format %q", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("public key must be RSA")
	}
	return key, nil
}

// LoadPrivateKey читает закрытый ключ RSA из PEM файла, пустой путь отключает расшифровку
func LoadPrivateKey(path string) (*rsa.PrivateKey, error) {
	block, err := readKey(path)
	if err != nil || block == nil {
		return nil, err
	}
	var parsed interface{}
	switch block.Type {
	case "PRIVATE KEY":
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "RSA PRIVATE KEY":
		parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	default:
		return nil, fmt.Errorf("unsupported private key format %q", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key must be RSA")
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("validate private key: %w", err)
	}
	return key, nil
}

func readKey(path string) (*pem.Block, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("invalid PEM key")
	}
	return block, nil
}
