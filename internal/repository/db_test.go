package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kheguy/collector/internal/mocks"
	models "github.com/kheguy/collector/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type batchResultsStub struct {
	pgx.BatchResults
	err error
}

func (r *batchResultsStub) Close() error {
	return r.err
}

type transactionStub struct {
	pgx.Tx
	executor   commandExecutor
	batch      *pgx.Batch
	results    pgx.BatchResults
	committed  bool
	rolledBack bool
}

func (tx *transactionStub) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	return tx.executor.Exec(ctx, query, args...)
}

func (tx *transactionStub) SendBatch(_ context.Context, batch *pgx.Batch) pgx.BatchResults {
	tx.batch = batch
	return tx.results
}

func (tx *transactionStub) Commit(context.Context) error {
	tx.committed = true
	return nil
}

func (tx *transactionStub) Rollback(context.Context) error {
	tx.rolledBack = true
	return nil
}

type metricRow struct {
	name  string
	mType string
	delta pgtype.Int8
	value pgtype.Float8
}

type metricRowsStub struct {
	pgx.Rows
	rows   []metricRow
	index  int
	err    error
	closed bool
}

func (r *metricRowsStub) Next() bool {
	if r.index == len(r.rows) {
		return false
	}
	r.index++
	return true
}

func (r *metricRowsStub) Scan(dest ...any) error {
	row := r.rows[r.index-1]
	*dest[0].(*string) = row.name
	*dest[1].(*string) = row.mType
	*dest[2].(*pgtype.Int8) = row.delta
	*dest[3].(*pgtype.Float8) = row.value
	return nil
}

func (r *metricRowsStub) Err() error {
	return r.err
}

func (r *metricRowsStub) Close() {
	r.closed = true
}

func TestDBStorage_Get(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		mType  string
		delta  pgtype.Int8
		value  pgtype.Float8
		result interface{}
	}{
		{
			name:   "gauge",
			mType:  models.Gauge,
			value:  pgtype.Float8{Float64: 12.5, Valid: true},
			result: 12.5,
		},
		{
			name:   "counter",
			mType:  models.Counter,
			delta:  pgtype.Int8{Int64: 7, Valid: true},
			result: 7,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := mocks.NewMockDBPool(t)
			row := mocks.NewMockPGXRow(t)
			pool.EXPECT().
				QueryRow(ctx, "SELECT mtype, delta, value FROM metrics WHERE name = $1", "metric").
				Return(row).
				Once()
			row.EXPECT().
				Scan(mock.Anything, mock.Anything, mock.Anything).
				Run(func(dest ...any) {
					*dest[0].(*string) = tt.mType
					*dest[1].(*pgtype.Int8) = tt.delta
					*dest[2].(*pgtype.Float8) = tt.value
				}).
				Return(nil).
				Once()

			result, err := NewDBStorage(pool).Get(ctx, "metric")

			require.NoError(t, err)
			assert.Equal(t, tt.result, result)
		})
	}
}

func TestDBStorage_Get_NotFound(t *testing.T) {
	ctx := context.Background()
	pool := mocks.NewMockDBPool(t)
	row := mocks.NewMockPGXRow(t)
	pool.EXPECT().
		QueryRow(ctx, "SELECT mtype, delta, value FROM metrics WHERE name = $1", "missing").
		Return(row).
		Once()
	row.EXPECT().
		Scan(mock.Anything, mock.Anything, mock.Anything).
		Return(pgx.ErrNoRows).
		Once()

	result, err := NewDBStorage(pool).Get(ctx, "missing")

	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestDBStorage_Set(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		mType     string
		value     interface{}
		queryPart string
		queryArgs []interface{}
	}{
		{
			name:      "gauge",
			mType:     models.Gauge,
			value:     12.5,
			queryPart: "value = EXCLUDED.value",
			queryArgs: []interface{}{"metric", models.Gauge, 12.5},
		},
		{
			name:      "counter",
			mType:     models.Counter,
			value:     3,
			queryPart: "delta = COALESCE(metrics.delta, 0) + EXCLUDED.delta",
			queryArgs: []interface{}{"metric", models.Counter, int64(3)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := mocks.NewMockDBPool(t)
			query := mock.MatchedBy(func(query string) bool {
				return strings.Contains(query, "ON CONFLICT (name)") && strings.Contains(query, tt.queryPart)
			})
			pool.EXPECT().
				Exec(ctx, query, tt.queryArgs...).
				Return(pgconn.CommandTag{}, nil).
				Once()

			err := NewDBStorage(pool).Set(ctx, "metric", tt.mType, tt.value)

			assert.NoError(t, err)
		})
	}
}

func TestDBStorage_GetAll_ReturnsQueryError(t *testing.T) {
	ctx := context.Background()
	pool := mocks.NewMockDBPool(t)
	pool.EXPECT().
		Query(ctx, "SELECT name, mtype, delta, value FROM metrics").
		Return(nil, assert.AnError).
		Once()

	_, err := NewDBStorage(pool).GetAll(ctx)

	assert.ErrorIs(t, err, assert.AnError)
}

func TestDBStorage_GetAll(t *testing.T) {
	ctx := context.Background()
	rows := &metricRowsStub{rows: []metricRow{
		{name: "temperature", mType: models.Gauge, value: pgtype.Float8{Float64: 12.5, Valid: true}},
		{name: "requests", mType: models.Counter, delta: pgtype.Int8{Int64: 7, Valid: true}},
	}}
	pool := mocks.NewMockDBPool(t)
	pool.EXPECT().
		Query(ctx, "SELECT name, mtype, delta, value FROM metrics").
		Return(rows, nil).
		Once()

	metrics, err := NewDBStorage(pool).GetAll(ctx)

	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"temperature": 12.5, "requests": 7}, metrics)
	assert.True(t, rows.closed)
}

func TestDBStorage_GetAll_DiscardsPartialResultOnReadError(t *testing.T) {
	ctx := context.Background()
	rows := &metricRowsStub{
		rows: []metricRow{{name: "temperature", mType: models.Gauge, value: pgtype.Float8{Float64: 12.5, Valid: true}}},
		err:  assert.AnError,
	}
	pool := mocks.NewMockDBPool(t)
	pool.EXPECT().
		Query(ctx, "SELECT name, mtype, delta, value FROM metrics").
		Return(rows, nil).
		Once()

	metrics, err := NewDBStorage(pool).GetAll(ctx)

	assert.ErrorIs(t, err, assert.AnError)
	assert.Nil(t, metrics)
	assert.True(t, rows.closed)
}

func TestDBStorage_SetBatch_UsesBatchAndPreservesDuplicates(t *testing.T) {
	ctx := context.Background()
	pool := mocks.NewMockDBPool(t)
	results := &batchResultsStub{}
	tx := &transactionStub{results: results}
	pool.EXPECT().Begin(ctx).Return(tx, nil).Once()

	firstGauge, lastGauge := 12.5, 15.5
	firstDelta, secondDelta := int64(3), int64(4)
	metrics := []models.Metrics{
		{ID: "temperature", MType: models.Gauge, Value: &firstGauge},
		{ID: "requests", MType: models.Counter, Delta: &firstDelta},
		{ID: "temperature", MType: models.Gauge, Value: &lastGauge},
		{ID: "requests", MType: models.Counter, Delta: &secondDelta},
	}

	err := NewDBStorage(pool).SetBatch(ctx, metrics)

	require.NoError(t, err)
	require.NotNil(t, tx.batch)
	require.Len(t, tx.batch.QueuedQueries, 4)
	assert.Equal(t, []interface{}{"temperature", models.Gauge, firstGauge}, tx.batch.QueuedQueries[0].Arguments)
	assert.Equal(t, []interface{}{"requests", models.Counter, firstDelta}, tx.batch.QueuedQueries[1].Arguments)
	assert.Equal(t, []interface{}{"temperature", models.Gauge, lastGauge}, tx.batch.QueuedQueries[2].Arguments)
	assert.Equal(t, []interface{}{"requests", models.Counter, secondDelta}, tx.batch.QueuedQueries[3].Arguments)
	assert.True(t, tx.committed)
	assert.True(t, tx.rolledBack)
}

func TestDBStorage_SetAll_ReplacesMetricsInTransaction(t *testing.T) {
	ctx := context.Background()
	executor := mocks.NewMockDBPool(t)
	tx := &transactionStub{executor: executor}
	pool := mocks.NewMockDBPool(t)
	pool.EXPECT().Begin(ctx).Return(tx, nil).Once()
	deleted := executor.EXPECT().Exec(ctx, "DELETE FROM metrics").Return(pgconn.CommandTag{}, nil).Once()
	insertQuery := "INSERT INTO metrics (name, mtype, delta, value) VALUES ($1, $2, $3, $4)"
	executor.EXPECT().
		Exec(ctx, insertQuery, "temperature", models.Gauge, nil, 12.5).
		Return(pgconn.CommandTag{}, nil).
		Once().NotBefore(deleted)
	executor.EXPECT().
		Exec(ctx, insertQuery, "requests", models.Counter, int64(7), nil).
		Return(pgconn.CommandTag{}, nil).
		Once().NotBefore(deleted)

	err := NewDBStorage(pool).SetAll(ctx, map[string]interface{}{"temperature": 12.5, "requests": 7})

	require.NoError(t, err)
	assert.True(t, tx.committed)
}

func TestDBStorage_SetAll_RollsBackOnInsertError(t *testing.T) {
	ctx := context.Background()
	executor := mocks.NewMockDBPool(t)
	tx := &transactionStub{executor: executor}
	pool := mocks.NewMockDBPool(t)
	pool.EXPECT().Begin(ctx).Return(tx, nil).Once()
	deleted := executor.EXPECT().Exec(ctx, "DELETE FROM metrics").Return(pgconn.CommandTag{}, nil).Once()
	executor.EXPECT().
		Exec(ctx, "INSERT INTO metrics (name, mtype, delta, value) VALUES ($1, $2, $3, $4)", "temperature", models.Gauge, nil, 12.5).
		Return(pgconn.CommandTag{}, assert.AnError).
		Once().NotBefore(deleted)

	err := NewDBStorage(pool).SetAll(ctx, map[string]interface{}{"temperature": 12.5})

	assert.ErrorIs(t, err, assert.AnError)
	assert.True(t, tx.rolledBack)
	assert.False(t, tx.committed)
}

func TestDBStorage_Clear(t *testing.T) {
	ctx := context.Background()
	pool := mocks.NewMockDBPool(t)
	pool.EXPECT().
		Exec(ctx, "DELETE FROM metrics").
		Return(pgconn.CommandTag{}, nil).
		Once()

	err := NewDBStorage(pool).Clear(ctx)

	assert.NoError(t, err)
}

func TestIsRetriablePostgresError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "connection SQLSTATE", err: &pgconn.PgError{Code: "08006"}, want: true},
		{name: "transaction rollback SQLSTATE", err: &pgconn.PgError{Code: "40001"}, want: true},
		{name: "other SQLSTATE", err: &pgconn.PgError{Code: "23505"}, want: false},
		{name: "canceled", err: context.Canceled, want: false},
		{name: "deadline exceeded", err: context.DeadlineExceeded, want: false},
		{name: "nil", err: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isRetriablePostgresError(tt.err))
		})
	}
}
