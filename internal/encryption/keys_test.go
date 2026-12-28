package encryption

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadRSAKeys(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	publicPKIX, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	privatePKCS8, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	for _, tc := range []struct {
		name        string
		publicType  string
		publicDER   []byte
		privateType string
		privateDER  []byte
	}{
		{"PKCS1", "RSA PUBLIC KEY", x509.MarshalPKCS1PublicKey(&key.PublicKey), "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key)},
		{"PKIX and PKCS8", "PUBLIC KEY", publicPKIX, "PRIVATE KEY", privatePKCS8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			public, err := LoadPublicKey(writeKey(t, pem.EncodeToMemory(&pem.Block{Type: tc.publicType, Bytes: tc.publicDER})))
			require.NoError(t, err)
			require.True(t, key.PublicKey.Equal(public))
			private, err := LoadPrivateKey(writeKey(t, pem.EncodeToMemory(&pem.Block{Type: tc.privateType, Bytes: tc.privateDER})))
			require.NoError(t, err)
			require.True(t, key.Equal(private))
		})
	}
}

func TestLoadKeyErrors(t *testing.T) {
	public, err := LoadPublicKey("")
	require.NoError(t, err)
	require.Nil(t, public)
	private, err := LoadPrivateKey("")
	require.NoError(t, err)
	require.Nil(t, private)
	missing := filepath.Join(t.TempDir(), "missing.pem")
	_, err = LoadPublicKey(missing)
	require.Error(t, err)
	_, err = LoadPrivateKey(missing)
	require.Error(t, err)
	otherKey := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	otherPublic, err := x509.MarshalPKIXPublicKey(otherKey.Public())
	require.NoError(t, err)
	otherPrivate, err := x509.MarshalPKCS8PrivateKey(otherKey)
	require.NoError(t, err)
	for _, tc := range []struct {
		name    string
		public  []byte
		private []byte
	}{
		{"invalid PEM", []byte("not a key"), []byte("not a key")},
		{"invalid DER", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("invalid")}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("invalid")})},
		{"non RSA", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: otherPublic}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: otherPrivate})},
		{"unsupported format", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("invalid")}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: []byte("invalid")})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadPublicKey(writeKey(t, tc.public))
			require.Error(t, err)
			_, err = LoadPrivateKey(writeKey(t, tc.private))
			require.Error(t, err)
		})
	}
}

func writeKey(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(path, data, 0600))
	return path
}
