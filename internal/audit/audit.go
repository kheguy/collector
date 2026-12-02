package audit

import (
	"context"
	"errors"
	"sync"
)

// Event содержит время обновления метрик, их имена и IP адрес отправителя
type Event struct {
	Timestamp int64    `json:"ts"`
	Metrics   []string `json:"metrics"`
	IPAddress string   `json:"ip_address"`
}

// Observer принимает события аудита
type Observer interface {
	// Notify передаёт событие получателю аудита
	Notify(context.Context, Event) error
}

// Publisher рассылает события зарегистрированным получателям
type Publisher struct {
	observers []Observer
}

// NewPublisher создаёт отправителя событий для указанных получателей аудита
func NewPublisher(observers ...Observer) *Publisher {
	return &Publisher{observers: append([]Observer(nil), observers...)}
}

// Notify параллельно отправляет событие всем получателям и объединяет их ошибки
func (p *Publisher) Notify(ctx context.Context, event Event) error {
	errs := make([]error, len(p.observers))
	var wg sync.WaitGroup
	for i, observer := range p.observers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = observer.Notify(ctx, event)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}
