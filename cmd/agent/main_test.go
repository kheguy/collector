package main

import (
	"context"
	"testing"

	models "github.com/kheguy/collector/internal/model"
	"github.com/kheguy/collector/internal/repository"
	"github.com/stretchr/testify/require"
)

func TestSavePendingMetrics(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	storage := repository.NewMemoryStorage()
	require.NoError(t, storage.Set(context.Background(), "requests", models.Counter, 7))
	require.NoError(t, storage.Set(context.Background(), "temperature", models.Gauge, 12.5))

	path, err := savePendingMetrics(storage)

	require.NoError(t, err)
	metrics, err := repository.NewFileProcessor(path).Restore()
	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{"requests": 7, "temperature": 12.5}, metrics)

	require.NoError(t, storage.Clear(context.Background()))
	path, err = savePendingMetrics(storage)
	require.NoError(t, err)
	require.Empty(t, path)
}
