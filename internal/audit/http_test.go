package audit

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPObserver_PostsEvent(t *testing.T) {
	event := Event{Timestamp: 12345678, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"}
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/audit?source=collector", r.URL.String())
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		data, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		received <- string(data)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	observer, err := NewHTTPObserver(server.URL + "/audit?source=collector")
	require.NoError(t, err)

	require.NoError(t, observer.Notify(context.Background(), event))
	assert.JSONEq(t, `{"ts":12345678,"metrics":["Alloc","Frees"],"ip_address":"192.168.0.42"}`, <-received)
}

func TestHTTPObserver_RetriesNetworkError(t *testing.T) {
	observer, err := NewHTTPObserver("http://receiver/audit")
	require.NoError(t, err)
	var bodies []string
	observer.client.Transport = auditRoundTripper(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			return nil, &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})

	require.NoError(t, observer.Notify(context.Background(), Event{Metrics: []string{"Alloc"}}))
	require.Len(t, bodies, 2)
	assert.JSONEq(t, `{"ts":0,"metrics":["Alloc"],"ip_address":""}`, bodies[0])
	assert.Equal(t, bodies[0], bodies[1])
}

func TestHTTPObserver_DoesNotRetry(t *testing.T) {
	tests := []struct {
		name   string
		status int
		err    error
		body   io.Reader
	}{
		{name: "redirect", status: http.StatusFound},
		{name: "client error", status: http.StatusBadRequest},
		{name: "server error", status: http.StatusInternalServerError},
		{name: "canceled", err: context.Canceled},
		{name: "deadline", err: context.DeadlineExceeded},
		{name: "network timeout", err: &net.OpError{Op: "dial", Net: "tcp", Err: os.ErrDeadlineExceeded}},
		{name: "response read error", status: http.StatusOK, body: iotest.ErrReader(io.ErrUnexpectedEOF)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			observer, err := NewHTTPObserver("http://receiver/audit")
			require.NoError(t, err)
			attempts := 0
			observer.client.Transport = auditRoundTripper(func(req *http.Request) (*http.Response, error) {
				req.Body.Close()
				attempts++
				if tt.err != nil {
					return nil, tt.err
				}
				body := tt.body
				if body == nil {
					body = strings.NewReader("")
				}
				return &http.Response{StatusCode: tt.status, Body: io.NopCloser(body)}, nil
			})

			err = observer.Notify(context.Background(), Event{})
			require.Error(t, err)
			if tt.err != nil {
				assert.ErrorIs(t, err, tt.err)
			}
			assert.Equal(t, 1, attempts)
		})
	}
}

func TestHTTPObserver_CanceledRequest(t *testing.T) {
	observer, err := NewHTTPObserver("http://127.0.0.1:1/audit")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.ErrorIs(t, observer.Notify(ctx, Event{}), context.Canceled)
}

func TestHTTPObserver_RejectsRedirect(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Path
		if r.URL.Path == "/audit" {
			w.Header().Set("Location", "/redirected")
			w.WriteHeader(http.StatusFound)
		}
	}))
	defer server.Close()
	observer, err := NewHTTPObserver(server.URL + "/audit")
	require.NoError(t, err)

	assert.Error(t, observer.Notify(context.Background(), Event{}))
	assert.Len(t, requests, 1)
	assert.Equal(t, "/audit", <-requests)
}

func TestNewHTTPObserver_InvalidURL(t *testing.T) {
	for _, address := range []string{"/audit", "ftp://receiver/audit", "http:///audit", "://invalid"} {
		t.Run(address, func(t *testing.T) {
			_, err := NewHTTPObserver(address)
			assert.Error(t, err)
		})
	}
}

type auditRoundTripper func(*http.Request) (*http.Response, error)

func (f auditRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
