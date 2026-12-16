package encryption

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncryptDecrypt(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	for _, data := range [][]byte{nil, bytes.Repeat([]byte(`{"id":"Alloc","type":"gauge","value":16777216}`), 4096)} {
		body, err := Encrypt(data, &key.PublicKey)
		require.NoError(t, err)
		require.Len(t, body, key.Size()+12+len(data)+16)
		got, err := Decrypt(body, key)
		require.NoError(t, err)
		require.Equal(t, data, got)
		another, err := Encrypt(data, &key.PublicKey)
		require.NoError(t, err)
		require.NotEqual(t, body, another)
	}
}

func TestDecryptRejectsInvalidData(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	body, err := Encrypt([]byte("metrics"), &key.PublicKey)
	require.NoError(t, err)
	tampered := bytes.Clone(body)
	tampered[len(tampered)-1] ^= 1
	wrongRSA := bytes.Clone(body)
	wrongRSA[0] ^= 1
	for _, data := range [][]byte{nil, body[:key.Size()-1], body[:key.Size()+1], tampered, wrongRSA} {
		_, err := Decrypt(data, key)
		require.Error(t, err)
	}
	wrongKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	_, err = Decrypt(body, wrongKey)
	require.Error(t, err)
	_, err = Encrypt([]byte("metrics"), nil)
	require.Error(t, err)
	_, err = Decrypt(body, nil)
	require.Error(t, err)
	_, err = Encrypt([]byte("metrics"), &rsa.PublicKey{})
	require.Error(t, err)
	_, err = Decrypt(body, &rsa.PrivateKey{})
	require.Error(t, err)
}
