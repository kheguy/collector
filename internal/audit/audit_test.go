package audit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type observerFunc func(context.Context, Event) error

func (f observerFunc) Notify(ctx context.Context, event Event) error {
	return f(ctx, event)
}

func TestPublisher_Notify(t *testing.T) {
	event := Event{Timestamp: 12345678, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"}
	firstErr := errors.New("file failed")
	lastErr := errors.New("HTTP failed")
	var received []Event
	var mu sync.Mutex
	observer := func(err error) Observer {
		return observerFunc(func(_ context.Context, event Event) error {
			mu.Lock()
			received = append(received, event)
			mu.Unlock()
			return err
		})
	}
	publisher := NewPublisher(observer(firstErr), observer(nil), observer(lastErr))

	err := publisher.Notify(context.Background(), event)

	assert.ErrorIs(t, err, firstErr)
	assert.ErrorIs(t, err, lastErr)
	assert.ElementsMatch(t, []Event{event, event, event}, received)
}

func TestPublisher_NotifyParallel(t *testing.T) {
	release := make(chan struct{})
	called := make(chan struct{})
	firstErr := errors.New("file failed")
	secondErr := errors.New("HTTP failed")
	publisher := NewPublisher(
		observerFunc(func(context.Context, Event) error {
			<-release
			return firstErr
		}),
		observerFunc(func(context.Context, Event) error {
			close(called)
			return secondErr
		}),
	)
	done := make(chan error, 1)
	go func() {
		done <- publisher.Notify(context.Background(), Event{})
	}()

	select {
	case <-called:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("second observer did not start while the first was blocked")
	}
	select {
	case <-done:
		close(release)
		t.Fatal("Notify returned before the first observer finished")
	default:
	}
	close(release)

	select {
	case err := <-done:
		assert.ErrorIs(t, err, firstErr)
		assert.ErrorIs(t, err, secondErr)
	case <-time.After(time.Second):
		t.Fatal("Notify did not return after both observers finished")
	}
}
