package middlewares

import (
	"bytes"
	"crypto/rsa"
	"io"
	"net/http"

	"github.com/kheguy/collector/internal/encryption"
)

// WithDecryption расшифровывает запросы с отметкой шифрования
func WithDecryption(key *rsa.PrivateKey) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			algorithm := r.Header.Get(encryption.Header)
			if algorithm == "" {
				next.ServeHTTP(w, r)
				return
			}
			if algorithm != encryption.Algorithm || key == nil {
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}

			body, err := io.ReadAll(r.Body)
			_ = r.Body.Close()
			if err != nil {
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}
			body, err = encryption.Decrypt(body, key)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			r.Header.Del(encryption.Header)
			next.ServeHTTP(w, r)
		})
	}
}
