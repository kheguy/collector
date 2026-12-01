package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/kheguy/collector/internal/retry"
)

// HTTPObserver отправляет события аудита по HTTP
type HTTPObserver struct {
	url    string
	client *http.Client
}

// NewHTTPObserver создаёт отправителя событий по указанному адресу HTTP или HTTPS
func NewHTTPObserver(address string) (*HTTPObserver, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("parse audit URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("audit URL must be an absolute HTTP or HTTPS URL")
	}

	return &HTTPObserver{
		url: address,
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Notify отправляет событие в JSON и возвращает ошибку при ответе вне диапазона 2xx
// При ошибках соединения повторяет отправку через retry
func (o *HTTPObserver) Notify(ctx context.Context, event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	responseReceived := false
	return retry.Do(ctx, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")

		response, err := o.client.Do(req)
		responseReceived = response != nil
		if err != nil {
			return fmt.Errorf("send audit event: %w", err)
		}
		defer response.Body.Close()

		if _, err := io.Copy(io.Discard, response.Body); err != nil {
			return fmt.Errorf("read audit response: %w", err)
		}
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return fmt.Errorf("audit receiver returned status %s", response.Status)
		}
		return nil
	}, func(err error) bool {
		return !responseReceived && isRetriableNetworkError(err)
	})
}

func isRetriableNetworkError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && (opErr.Op == "dial" || opErr.Op == "read" || opErr.Op == "write")
}
