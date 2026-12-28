package middlewares

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kheguy/collector/internal/encryption"
	"github.com/stretchr/testify/require"
)

func TestWithDecryption(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	body := []byte(`{"id":"requests","type":"counter","delta":1}`)
	encrypted, err := encryption.Encrypt(body, &key.PublicKey)
	require.NoError(t, err)

	tests := []struct {
		name      string
		key       *rsa.PrivateKey
		algorithm string
		body      []byte
		status    int
	}{
		{name: "disabled", body: body, status: http.StatusOK},
		{name: "encrypted", key: key, algorithm: encryption.Algorithm, body: encrypted, status: http.StatusOK},
		{name: "plain with key", key: key, body: body, status: http.StatusOK},
		{name: "missing key", algorithm: encryption.Algorithm, body: encrypted, status: http.StatusBadRequest},
		{name: "invalid body", key: key, algorithm: encryption.Algorithm, body: []byte("broken"), status: http.StatusBadRequest},
		{name: "unknown algorithm", key: key, algorithm: "unknown", body: encrypted, status: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			handler := WithDecryption(tt.key)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				actual, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.Equal(t, body, actual)
				require.Equal(t, int64(len(body)), r.ContentLength)
				require.Empty(t, r.Header.Get(encryption.Header))
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewReader(tt.body))
			req.Header.Set(encryption.Header, tt.algorithm)
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, req)

			require.Equal(t, tt.status, recorder.Code)
			require.Equal(t, tt.status == http.StatusOK, called)
		})
	}
}
