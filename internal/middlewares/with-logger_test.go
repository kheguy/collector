package middlewares

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWithLogging(t *testing.T) {
	logFile, err := os.CreateTemp(t.TempDir(), "request.log")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, logFile.Close())
	})
	stderr := os.Stderr
	os.Stderr = logFile
	t.Cleanup(func() {
		os.Stderr = stderr
	})
	handler := WithLogging(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, err := w.Write([]byte("metric "))
		require.NoError(t, err)
		_, err = w.Write([]byte("stored"))
		require.NoError(t, err)
	}))
	os.Stderr = stderr
	request := httptest.NewRequest(http.MethodPost, "/updates/?source=agent", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	require.Equal(t, http.StatusCreated, response.Code)
	require.Equal(t, "metric stored", response.Body.String())
	logData, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)
	log := string(logData)
	require.Contains(t, log, "uri /updates/?source=agent method POST status 201 duration ")
	require.Contains(t, log, "size 13")
}
