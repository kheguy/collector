package encryption

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
)

const Header = "Content-Encryption"

const Algorithm = "rsa-oaep-aes-256-gcm"

const aesKeySize = 32

// Encrypt шифрует данные AES GCM, случайный ключ защищается RSA OAEP с SHA256
func Encrypt(data []byte, key *rsa.PublicKey) ([]byte, error) {
	if key == nil || key.N == nil {
		return nil, errors.New("public key is missing")
	}
	aesKey := make([]byte, aesKeySize)
	if _, err := rand.Read(aesKey); err != nil {
		return nil, err
	}
	wrappedKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, key, aesKey, nil)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(wrappedKey, nil, data, nil), nil
}

// Decrypt восстанавливает ключ через RSA OAEP и проверяет целостность данных AES GCM
func Decrypt(data []byte, key *rsa.PrivateKey) ([]byte, error) {
	if key == nil || key.N == nil {
		return nil, errors.New("private key is missing")
	}
	wrappedSize := key.Size()
	if len(data) < wrappedSize {
		return nil, errors.New("encrypted payload is too short")
	}
	aesKey, err := rsa.DecryptOAEP(sha256.New(), nil, key, data[:wrappedSize], nil)
	if err != nil {
		return nil, err
	}
	if len(aesKey) != aesKeySize {
		return nil, errors.New("invalid AES key size")
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nil, data[wrappedSize:], nil)
}
