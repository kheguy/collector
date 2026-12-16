package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/kheguy/collector/internal/audit"
	"github.com/kheguy/collector/internal/repository"
	"github.com/stretchr/testify/require"
)

func TestRunRestoresAndSavesMetrics(t *testing.T) {
	t.Chdir("../..")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	directory := t.TempDir()
	metricsPath := filepath.Join(directory, "metrics.json")
	auditPath := filepath.Join(directory, "audit.jsonl")
	file := repository.NewFileProcessor(metricsPath)
	require.NoError(t, file.Save(map[string]interface{}{"temperature": 12.5}))
	for key, value := range map[string]string{
		"ADDRESS": address, "STORE_INTERVAL": "1", "RESTORE": "true",
		"FILE_STORAGE_PATH": metricsPath, "DATABASE_DSN": "", "KEY": "", "CRYPTO_KEY": "",
		"AUDIT_FILE": auditPath, "AUDIT_URL": "", "CONFIG": "", "STORE_FILE": "",
	} {
		t.Setenv(key, value)
	}
	args := os.Args
	os.Args = []string{"server"}
	t.Cleanup(func() { os.Args = args })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var runErr error
	go func() {
		runErr = run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("server did not stop")
		}
	})

	client := &http.Client{Timeout: time.Second}
	url := "http://" + address
	require.Eventually(t, func() bool {
		response, err := client.Get(url + "/ping")
		if err != nil {
			return false
		}
		defer response.Body.Close()
		return response.StatusCode == http.StatusOK
	}, 5*time.Second, 10*time.Millisecond)

	response, err := client.Get(url + "/value/gauge/temperature")
	require.NoError(t, err)
	var temperature float64
	require.NoError(t, json.NewDecoder(response.Body).Decode(&temperature))
	require.NoError(t, response.Body.Close())
	require.Equal(t, 12.5, temperature)

	update := func(delta int) {
		response, err := client.Post(url+"/update/counter/requests/"+strconv.Itoa(delta), "text/plain", nil)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		require.Equal(t, http.StatusOK, response.StatusCode)
	}
	update(3)
	require.Eventually(t, func() bool {
		metrics, err := file.Restore()
		return err == nil && metrics["requests"] == 3
	}, 5*time.Second, 20*time.Millisecond)
	update(4)
	cancel()
	select {
	case <-done:
		require.NoError(t, runErr)
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop")
	}

	metrics, err := file.Restore()
	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{"temperature": 12.5, "requests": 7}, metrics)
	data, err := os.ReadFile(auditPath)
	require.NoError(t, err)
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	require.Len(t, lines, 2)
	for _, line := range lines {
		var event audit.Event
		require.NoError(t, json.Unmarshal(line, &event))
		require.Equal(t, []string{"requests"}, event.Metrics)
	}
}
