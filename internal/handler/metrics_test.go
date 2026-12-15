package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kheguy/collector/internal/mocks"
	models "github.com/kheguy/collector/internal/model"
	metricservice "github.com/kheguy/collector/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestValueHandler_Success(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/value/gauge/test", nil)
	req.SetPathValue("name", "test")

	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().GetMetric(req.Context(), "test").Return("Brrrrrrbzzzzzzz", nil).Once()
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	w := httptest.NewRecorder()

	handler.ValueHandler(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Brrrrrrbzzzzzzz", w.Body.String())
	assert.Empty(t, observer.events)
}

func TestValueHandler_NotFound(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/value/gauge/TYKTOBRAT", nil)
	req.SetPathValue("name", "TYKTOBRAT")

	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().GetMetric(req.Context(), "TYKTOBRAT").Return("", nil).Once()
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
	w := httptest.NewRecorder()

	handler.ValueHandler(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestValueHandler_ServiceError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/value/gauge/test", nil)
	req.SetPathValue("name", "test")

	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().GetMetric(req.Context(), "test").Return("", assert.AnError).Once()
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
	w := httptest.NewRecorder()

	handler.ValueHandler(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestValueHandler_EmptyName(t *testing.T) {
	handler := MakeNewMetricsHandler(mocks.NewMockService(t), mocks.NewMockRenderer(t))
	req := httptest.NewRequest(http.MethodGet, "/value/gauge/", nil)
	w := httptest.NewRecorder()

	handler.ValueHandler(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateHandler_Success(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/update/gauge/test/404", nil)
	req.SetPathValue("type", "gauge")
	req.SetPathValue("name", "test")
	req.SetPathValue("value", "404")

	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().UpdateMetrics(req.Context(), "test", "gauge", "404").Return(nil).Once()
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
	w := httptest.NewRecorder()

	handler.UpdateHandler(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", w.Body.String())
}

func TestUpdateHandler_ServiceError(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/update/gauge/test/404", nil)
	req.SetPathValue("type", "gauge")
	req.SetPathValue("name", "test")
	req.SetPathValue("value", "404")

	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().UpdateMetrics(req.Context(), "test", "gauge", "404").Return(assert.AnError).Once()
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	w := httptest.NewRecorder()

	handler.UpdateHandler(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Empty(t, observer.events)
}

func TestUpdateHandler_InvalidMetric(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/update/gauge/test/invalid", nil)
	req.SetPathValue("type", "gauge")
	req.SetPathValue("name", "test")
	req.SetPathValue("value", "invalid")

	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().
		UpdateMetrics(req.Context(), "test", "gauge", "invalid").
		Return(metricservice.ErrInvalidMetric).
		Once()
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	w := httptest.NewRecorder()

	handler.UpdateHandler(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Empty(t, observer.events)
}

func TestJSONUpdateHandler_GaugeSuccess(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		"/update/",
		strings.NewReader(`{"id":"temperature","type":"gauge","value":12.5}`),
	)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().
		UpdateMetrics(req.Context(), "temperature", models.Gauge, "12.5").
		Return(nil).
		Once()
	serviceMock.EXPECT().
		GetRawMetric(req.Context(), "temperature").
		Return(12.5, nil).
		Once()
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
	w := httptest.NewRecorder()

	handler.JSONUpdateHandler(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	var got models.Metrics
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	assert.Equal(t, "temperature", got.ID)
	assert.Equal(t, models.Gauge, got.MType)
	require.NotNil(t, got.Value)
	assert.Equal(t, 12.5, *got.Value)
}

func TestJSONUpdateHandler_Errors(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		serviceErr error
		status     int
	}{
		{name: "invalid JSON", body: `{"id":`, status: http.StatusBadRequest},
		{name: "missing gauge value", body: `{"id":"temperature","type":"gauge"}`, status: http.StatusBadRequest},
		{name: "missing counter delta", body: `{"id":"requests","type":"counter"}`, status: http.StatusBadRequest},
		{name: "unknown type", body: `{"id":"temperature","type":"unknown","value":12.5}`, status: http.StatusBadRequest},
		{name: "missing id", body: `{"type":"gauge","value":12.5}`, status: http.StatusBadRequest},
		{name: "save error", body: `{"id":"temperature","type":"gauge","value":12.5}`, serviceErr: assert.AnError, status: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/update/", strings.NewReader(tt.body))
			serviceMock := mocks.NewMockService(t)
			if tt.serviceErr != nil {
				serviceMock.EXPECT().UpdateMetrics(req.Context(), "temperature", models.Gauge, "12.5").Return(tt.serviceErr).Once()
			}
			handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
			w := httptest.NewRecorder()

			handler.JSONUpdateHandler(w, req)

			assert.Equal(t, tt.status, w.Code)
		})
	}
}

func TestJSONUpdateHandler_GetStoredMetricError(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		"/update/",
		strings.NewReader(`{"id":"temperature","type":"gauge","value":12.5}`),
	)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().
		UpdateMetrics(req.Context(), "temperature", models.Gauge, "12.5").
		Return(nil).
		Once()
	serviceMock.EXPECT().
		GetRawMetric(req.Context(), "temperature").
		Return(nil, assert.AnError).
		Once()
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	w := httptest.NewRecorder()

	handler.JSONUpdateHandler(w, req)
	require.NoError(t, handler.ShutdownAudit(context.Background()))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	require.Len(t, observer.events, 1)
	assert.Equal(t, []string{"temperature"}, observer.events[0].Metrics)
}

func TestJSONBatchUpdateHandler_Success(t *testing.T) {
	gauge := 12.5
	delta := int64(3)
	metrics := []models.Metrics{
		{ID: "temperature", MType: models.Gauge, Value: &gauge},
		{ID: "requests", MType: models.Counter, Delta: &delta},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/updates/",
		strings.NewReader(`[{"id":"temperature","type":"gauge","value":12.5},{"id":"requests","type":"counter","delta":3}]`),
	)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().UpdateMetricsBatch(req.Context(), metrics).Return(nil).Once()
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
	w := httptest.NewRecorder()

	handler.JSONBatchUpdateHandler(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
}

func TestJSONBatchUpdateHandler_InvalidJSON(t *testing.T) {
	serviceMock := mocks.NewMockService(t)
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	req := httptest.NewRequest(http.MethodPost, "/updates/", strings.NewReader(`[{"id":`))
	w := httptest.NewRecorder()

	handler.JSONBatchUpdateHandler(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Empty(t, observer.events)
}

func TestJSONBatchUpdateHandler_ServiceError(t *testing.T) {
	gauge := 12.5
	metrics := []models.Metrics{{ID: "temperature", MType: models.Gauge, Value: &gauge}}
	req := httptest.NewRequest(
		http.MethodPost,
		"/updates/",
		strings.NewReader(`[{"id":"temperature","type":"gauge","value":12.5}]`),
	)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().UpdateMetricsBatch(req.Context(), metrics).Return(assert.AnError).Once()
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	w := httptest.NewRecorder()

	handler.JSONBatchUpdateHandler(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Empty(t, observer.events)
}

func TestJSONValueHandler_Success(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		"/value/",
		strings.NewReader(`{"id":"requests","type":"counter"}`),
	)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().GetRawMetric(req.Context(), "requests").Return(7, nil).Once()
	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t), observer)
	w := httptest.NewRecorder()

	handler.JSONValueHandler(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var got models.Metrics
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	assert.Equal(t, "requests", got.ID)
	assert.Equal(t, models.Counter, got.MType)
	require.NotNil(t, got.Delta)
	assert.Equal(t, int64(7), *got.Delta)
	assert.Empty(t, observer.events)
}

func TestJSONValueHandler_NotFound(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		"/value/",
		strings.NewReader(`{"id":"unknown","type":"counter"}`),
	)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().GetRawMetric(req.Context(), "unknown").Return(nil, nil).Once()
	handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
	w := httptest.NewRecorder()

	handler.JSONValueHandler(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestJSONValueHandler_Errors(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		serviceErr error
		status     int
	}{
		{name: "invalid JSON", body: `{"id":`, status: http.StatusBadRequest},
		{name: "missing id", body: `{"type":"gauge"}`, status: http.StatusBadRequest},
		{name: "unknown type", body: `{"id":"temperature","type":"unknown"}`, status: http.StatusBadRequest},
		{name: "read error", body: `{"id":"temperature","type":"gauge"}`, serviceErr: assert.AnError, status: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/value/", strings.NewReader(tt.body))
			serviceMock := mocks.NewMockService(t)
			if tt.serviceErr != nil {
				serviceMock.EXPECT().GetRawMetric(req.Context(), "temperature").Return(nil, tt.serviceErr).Once()
			}
			handler := MakeNewMetricsHandler(serviceMock, mocks.NewMockRenderer(t))
			w := httptest.NewRecorder()

			handler.JSONValueHandler(w, req)

			assert.Equal(t, tt.status, w.Code)
		})
	}
}

func TestHTMLListHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	serviceMock := mocks.NewMockService(t)
	serviceMock.EXPECT().GetAllMetrics(req.Context()).Return(map[string]interface{}{
		"temp":  1.2,
		"count": 3,
	}, nil).Once()

	var capturedData interface{}
	rendererMock := mocks.NewMockRenderer(t)
	rendererMock.EXPECT().Render(mock.Anything, "list", mock.Anything).Run(
		func(w http.ResponseWriter, name string, data interface{}) {
			capturedData = data
			w.WriteHeader(http.StatusOK)
		},
	).Once()

	observer := &recordingObserver{}
	handler := MakeNewMetricsHandler(serviceMock, rendererMock, observer)
	w := httptest.NewRecorder()

	handler.HTMLListHandler(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, capturedData)
	assert.Empty(t, observer.events)
}
