package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kheguy/collector/internal/compression"
	"github.com/kheguy/collector/internal/encryption"
	"github.com/kheguy/collector/internal/middlewares"
	"github.com/kheguy/collector/internal/mocks"
	models "github.com/kheguy/collector/internal/model"
	"github.com/kheguy/collector/internal/repository"
	"github.com/kheguy/collector/internal/signature"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAgent_SendEncryptedMetricsBatch(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const key = "secret"
	metrics := map[string]interface{}{"PollCount": 64}
	for i := range 64 {
		metrics[fmt.Sprintf("Gauge%d", i)] = float64(i) * 1024.5
	}

	var batch []models.Metrics
	handler := middlewares.WithSignature(key)(middlewares.WithDecryption(privateKey)(middlewares.WithGzip(
		http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			require.NoError(t, json.NewDecoder(req.Body).Decode(&batch))
			w.WriteHeader(http.StatusOK)
		}),
	)))
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, encryption.Algorithm, req.Header.Get(encryption.Header))
		require.Equal(t, "gzip", req.Header.Get("Content-Encoding"))
		encrypted, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NoError(t, req.Body.Close())
		require.True(t, signature.Valid(encrypted, key, req.Header.Get(signature.Header)))
		require.NotNil(t, req.GetBody)
		body, err := req.GetBody()
		require.NoError(t, err)
		replayed, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		require.Equal(t, encrypted, replayed)
		req.Body = io.NopCloser(bytes.NewReader(replayed))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response.Result(), nil
	}).Once()

	agent := NewAgent(repository.NewMemoryStorage(), testAgentURL, client, key, &privateKey.PublicKey)
	require.NoError(t, agent.sendMetricsBatch(context.Background(), metrics))

	require.Len(t, batch, len(metrics))
	plain, err := json.Marshal(batch)
	require.NoError(t, err)
	compressed, err := compression.Compress(plain)
	require.NoError(t, err)
	require.Greater(t, len(compressed), privateKey.Size()-2*sha256.Size-2)
	received := make(map[string]interface{}, len(batch))
	for _, metric := range batch {
		if metric.MType == models.Counter {
			require.NotNil(t, metric.Delta)
			received[metric.ID] = int(*metric.Delta)
		} else {
			require.Equal(t, models.Gauge, metric.MType)
			require.NotNil(t, metric.Value)
			received[metric.ID] = *metric.Value
		}
	}
	require.Equal(t, metrics, received)
}
