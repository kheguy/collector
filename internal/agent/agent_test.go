package agent

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/kheguy/collector/internal/mocks"
	models "github.com/kheguy/collector/internal/model"
	"github.com/kheguy/collector/internal/repository"
	"github.com/kheguy/collector/internal/signature"
)

const testAgentURL = "http://collector.test"

func testHTTPClient(t *testing.T) *mocks.MockHTTPClient {
	return mocks.NewMockHTTPClient(t)
}

func useTestSystemMetrics(t *testing.T, agent *Agent) {
	system := mocks.NewMockSystemMetrics(t)
	system.EXPECT().VirtualMemory(mock.Anything).Return(uint64(1024), uint64(512), nil).Maybe()
	system.EXPECT().CPUPercent(mock.Anything).Return([]float64{10}, nil).Maybe()
	agent.system = system
}

func TestNewAgent(t *testing.T) {
	storage := repository.NewMemoryStorage()

	agent := NewAgent(storage, testAgentURL, testHTTPClient(t), "", nil)

	assert.NotNil(t, agent)
	assert.NotNil(t, agent.url)
}

func TestAgent_CollectRuntimeMetrics(t *testing.T) {
	storage := repository.NewMemoryStorage()
	ctx := context.Background()

	agent := NewAgent(storage, testAgentURL, testHTTPClient(t), "", nil)

	err := agent.collectRuntimeMetrics(ctx)
	assert.NoError(t, err)

	metrics, err := storage.GetAll(ctx)
	assert.NoError(t, err)
	assert.NotEmpty(t, metrics)

	expectedMetrics := []string{
		"Alloc",
		"BuckHashSys",
		"Frees",
		"GCCPUFraction",
		"GCSys",
		"HeapAlloc",
		"HeapIdle",
		"HeapInuse",
		"HeapObjects",
		"HeapReleased",
		"HeapSys",
		"LastGC",
		"Lookups",
		"MCacheInuse",
		"MCacheSys",
		"MSpanInuse",
		"MSpanSys",
		"Mallocs",
		"NextGC",
		"NumForcedGC",
		"NumGC",
		"OtherSys",
		"PauseTotalNs",
		"StackInuse",
		"StackSys",
		"Sys",
		"TotalAlloc",
	}
	for _, metricName := range expectedMetrics {
		assert.Contains(t, metrics, metricName, "Metric %s should exist", metricName)
	}

	for _, value := range metrics {
		_, ok := value.(float64)
		assert.True(t, ok, "All runtime metrics should be float64")
	}
}

func TestAgent_CollectCustomMetrics(t *testing.T) {
	storage := repository.NewMemoryStorage()
	ctx := context.Background()

	err := storage.Set(ctx, "PollCount", models.Counter, 5)
	assert.NoError(t, err)

	agent := NewAgent(storage, testAgentURL, testHTTPClient(t), "", nil)

	err = agent.collectCustomMetrics(ctx)
	assert.NoError(t, err)

	pollCount, err := storage.Get(ctx, "PollCount")
	assert.NoError(t, err)
	assert.NotNil(t, pollCount)
	assert.Equal(t, 6, pollCount)

	randomValue, err := storage.Get(ctx, "RandomValue")
	assert.NoError(t, err)
	assert.NotNil(t, randomValue)
}

func TestAgent_CollectCustomMetrics_WithNoExistingPollCount(t *testing.T) {
	storage := repository.NewMemoryStorage()
	ctx := context.Background()

	agent := NewAgent(storage, testAgentURL, testHTTPClient(t), "", nil)

	// Не устанавливаем PollCount заранее
	err := agent.collectCustomMetrics(ctx)
	assert.NoError(t, err)

	pollCount, err := storage.Get(ctx, "PollCount")
	assert.NoError(t, err)
	assert.NotNil(t, pollCount)
	assert.Equal(t, 1, pollCount.(int))
}

func TestAgent_CollectMetrics(t *testing.T) {
	storage := repository.NewMemoryStorage()
	ctx := context.Background()

	agent := NewAgent(storage, testAgentURL, testHTTPClient(t), "", nil)

	err := agent.collectMetrics(ctx)
	assert.NoError(t, err)

	metrics, err := storage.GetAll(ctx)
	assert.NoError(t, err)
	assert.NotEmpty(t, metrics)

	pollCount, err := storage.Get(ctx, "PollCount")
	assert.NoError(t, err)
	assert.NotNil(t, pollCount)
	assert.Equal(t, 1, pollCount.(int))

	randomValue, err := storage.Get(ctx, "RandomValue")
	assert.NoError(t, err)
	assert.NotNil(t, randomValue)

	// Пару метрик проверяем
	assert.Contains(t, metrics, "Alloc")
	assert.Contains(t, metrics, "HeapAlloc")
}

func TestAgent_RunDrainsQueueAndFlushesMetrics(t *testing.T) {
	storage := repository.NewMemoryStorage()
	require.NoError(t, storage.Set(context.Background(), "requests", models.Counter, 1))
	requestStarted := make(chan struct{})
	releaseCtx, release := context.WithCancel(context.Background())

	var requests int
	var received int64
	client := testHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		assert.NoError(t, req.Context().Err())
		reader, err := gzip.NewReader(req.Body)
		require.NoError(t, err)
		defer reader.Close()
		var batch []models.Metrics
		require.NoError(t, json.NewDecoder(reader).Decode(&batch))
		for _, metric := range batch {
			received += *metric.Delta
		}
		requests++
		if requests == 1 {
			close(requestStarted)
			<-releaseCtx.Done()
			assert.NoError(t, req.Context().Err())
		}
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: http.NoBody}, nil
	}).Times(3)
	agent := NewAgent(storage, testAgentURL, client, "", nil)

	ctx, cancel := context.WithCancel(context.Background())
	var runErr error
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		release()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("Run did not stop during cleanup")
		}
	})
	go func() {
		runErr = agent.Run(ctx, time.Hour, time.Millisecond, 1)
		close(done)
	}()
	select {
	case <-requestStarted:
	case <-time.After(time.Second):
		t.Fatal("request should start")
	}
	for _, value := range []int{2, 4} {
		require.NoError(t, storage.Set(context.Background(), "requests", models.Counter, value))
		require.Eventually(t, func() bool {
			metric, err := storage.Get(context.Background(), "requests")
			return err == nil && metric == nil
		}, time.Second, time.Millisecond)
	}
	cancel()
	select {
	case <-done:
		t.Fatal("Run should wait for the pending request")
	default:
	}
	release()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run should stop after sending queued and remaining metrics")
	}
	require.NoError(t, runErr)
	assert.Equal(t, int64(7), received)
	metrics, err := storage.GetAll(context.Background())
	require.NoError(t, err)
	assert.Empty(t, metrics)
}

func TestAgent_RunWaitsForCollectionAndRestoresMetrics(t *testing.T) {
	storage := repository.NewMemoryStorage()
	collectionStarted := make(chan struct{})
	releaseCtx, release := context.WithCancel(context.Background())

	client := testHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		assert.NoError(t, req.Context().Err())
		return &http.Response{
			StatusCode: http.StatusInternalServerError,
			Status:     "500 Internal Server Error",
			Body:       http.NoBody,
		}, nil
	}).Once()
	agent := NewAgent(storage, testAgentURL, client, "", nil)
	system := mocks.NewMockSystemMetrics(t)
	system.EXPECT().VirtualMemory(mock.Anything).Return(uint64(1024), uint64(512), nil).Once()
	system.EXPECT().CPUPercent(mock.Anything).RunAndReturn(func(ctx context.Context) ([]float64, error) {
		close(collectionStarted)
		<-releaseCtx.Done()
		assert.NoError(t, ctx.Err())
		return []float64{12.5}, nil
	}).Once()
	agent.system = system

	ctx, cancel := context.WithCancel(context.Background())
	var runErr error
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		release()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("Run did not stop during cleanup")
		}
	})
	go func() {
		runErr = agent.Run(ctx, time.Millisecond, time.Hour, 1)
		close(done)
	}()
	select {
	case <-collectionStarted:
	case <-time.After(time.Second):
		t.Fatal("collection should start")
	}
	require.Eventually(t, func() bool {
		pollCount, err := storage.Get(context.Background(), "PollCount")
		return err == nil && pollCount != nil
	}, time.Second, time.Millisecond)
	cancel()
	select {
	case <-done:
		t.Fatal("Run should wait for the pending collection")
	default:
	}
	release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run should stop after the pending collection")
	}
	require.ErrorContains(t, runErr, "500 Internal Server Error")

	metrics, err := storage.GetAll(context.Background())
	assert.NoError(t, err)
	assert.NotEmpty(t, metrics)
	assert.Contains(t, metrics, "PollCount")
	assert.Greater(t, metrics["PollCount"].(int), 0)
	assert.Contains(t, metrics, "RandomValue")
	assert.Contains(t, metrics, "Alloc")
	assert.Equal(t, 12.5, metrics["CPUutilization1"])
}

func TestAgent_RunShutdownTimeoutRestoresMetrics(t *testing.T) {
	storage := repository.NewMemoryStorage()
	require.NoError(t, storage.Set(context.Background(), "temperature", models.Gauge, 7.5))
	requestStarted := make(chan struct{})
	client := testHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		close(requestStarted)
		<-req.Context().Done()
		return nil, req.Context().Err()
	}).Once()
	agent := NewAgent(storage, testAgentURL, client, "", nil)
	agent.shutdownTimeout = 20 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	var runErr error
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("Run did not stop during cleanup")
		}
	})
	go func() {
		runErr = agent.Run(ctx, time.Hour, time.Millisecond, 1)
		close(done)
	}()
	select {
	case <-requestStarted:
	case <-time.After(time.Second):
		t.Fatal("request should start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run should stop after the shutdown timeout")
	}
	require.ErrorIs(t, runErr, context.Canceled)
	require.ErrorContains(t, runErr, "agent shutdown timeout")
	metric, err := storage.Get(context.Background(), "temperature")
	require.NoError(t, err)
	assert.Equal(t, 7.5, metric)
}

func TestAgent_SendMetricsBatchSuccess(t *testing.T) {
	ctx := context.Background()
	storage := repository.NewMemoryStorage()
	metrics := map[string]interface{}{
		"requests":    3,
		"temperature": 7.5,
	}

	var batch []models.Metrics
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/updates/", req.URL.Path)
		assert.Equal(t, "gzip", req.Header.Get("Content-Encoding"))
		reader, err := gzip.NewReader(req.Body)
		require.NoError(t, err)
		defer reader.Close()
		require.NoError(t, json.NewDecoder(reader).Decode(&batch))
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: http.NoBody}, nil
	}).Once()

	agent := NewAgent(storage, testAgentURL, client, "", nil)
	require.NoError(t, agent.sendMetricsBatch(ctx, metrics))

	delta, value := int64(3), 7.5
	assert.ElementsMatch(t, []models.Metrics{
		{ID: "requests", MType: models.Counter, Delta: &delta},
		{ID: "temperature", MType: models.Gauge, Value: &value},
	}, batch)
}

func TestAgent_SendMetricsBatchEmpty(t *testing.T) {
	client := mocks.NewMockHTTPClient(t)

	agent := NewAgent(repository.NewMemoryStorage(), testAgentURL, client, "", nil)
	require.NoError(t, agent.sendMetricsBatch(context.Background(), nil))
}

func TestAgent_SendMetricsBatchSignsRequest(t *testing.T) {
	const key = "secret"

	ctx := context.Background()
	storage := repository.NewMemoryStorage()
	metrics := map[string]interface{}{"temperature": 7.5}

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		assert.Equal(t, signature.Calculate(body, key), req.Header.Get(signature.Header))
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: http.NoBody}, nil
	}).Once()

	agent := NewAgent(storage, testAgentURL, client, key, nil)
	require.NoError(t, agent.sendMetricsBatch(ctx, metrics))
}

func TestAgent_SendWorkerRestoresMetricsAfterNon2xx(t *testing.T) {
	ctx := context.Background()
	storage := repository.NewMemoryStorage()
	metrics := map[string]interface{}{"temperature": 7.5}

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).Return(
		&http.Response{
			StatusCode: http.StatusInternalServerError,
			Status:     "500 Internal Server Error",
			Body:       http.NoBody,
		}, nil,
	).Once()

	agent := NewAgent(storage, testAgentURL, client, "", nil)
	jobs := make(chan map[string]interface{}, 1)
	jobs <- metrics
	close(jobs)
	agent.sendWorker(ctx, jobs)

	remaining, err := storage.Get(ctx, "temperature")
	require.NoError(t, err)
	assert.Equal(t, 7.5, remaining)
}

func TestAgent_CollectGopsutilMetrics(t *testing.T) {
	ctx := context.Background()
	storage := repository.NewMemoryStorage()
	agent := NewAgent(storage, testAgentURL, testHTTPClient(t), "", nil)
	system := mocks.NewMockSystemMetrics(t)
	system.EXPECT().VirtualMemory(ctx).Return(uint64(2048), uint64(1024), nil).Once()
	system.EXPECT().CPUPercent(ctx).Return([]float64{12.5, 25}, nil).Once()
	agent.system = system

	require.NoError(t, agent.collectGopsutilMetrics(ctx))

	metrics, err := storage.GetAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{
		"TotalMemory":     float64(2048),
		"FreeMemory":      float64(1024),
		"CPUutilization1": 12.5,
		"CPUutilization2": 25.0,
	}, metrics)
}

func TestAgent_RunLimitsConcurrentRequests(t *testing.T) {
	tests := []struct {
		name      string
		rateLimit int
		want      int32
	}{
		{name: "configured limit", rateLimit: 2, want: 2},
		{name: "minimum fallback", rateLimit: 0, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := repository.NewMemoryStorage()
			require.NoError(t, storage.Set(context.Background(), "temperature", models.Gauge, 7.5))

			var active atomic.Int32
			var maximum atomic.Int32
			releaseCtx, release := context.WithCancel(context.Background())
			client := mocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
				current := active.Add(1)
				defer active.Add(-1)

				for {
					previous := maximum.Load()
					if current <= previous || maximum.CompareAndSwap(previous, current) {
						break
					}
				}

				<-releaseCtx.Done()
				assert.NoError(t, req.Context().Err())
				return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: http.NoBody}, nil
			})

			agent := NewAgent(storage, testAgentURL, client, "", nil)
			useTestSystemMetrics(t, agent)
			ctx, cancel := context.WithCancel(context.Background())
			var runErr error
			done := make(chan struct{})
			t.Cleanup(func() {
				cancel()
				release()
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Error("Run did not stop during cleanup")
				}
			})
			go func() {
				runErr = agent.Run(ctx, time.Millisecond, time.Millisecond, tt.rateLimit)
				close(done)
			}()

			require.Eventually(t, func() bool {
				return maximum.Load() == tt.want
			}, time.Second, time.Millisecond)
			assert.LessOrEqual(t, maximum.Load(), tt.want)

			cancel()
			release()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("Run should stop after context cancellation")
			}
			require.NoError(t, runErr)
		})
	}
}
