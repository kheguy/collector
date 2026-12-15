// Package pool хранит объекты для повторного использования
package pool

import "sync"

type resetter interface {
	Reset()
}

// Pool хранит объекты одного типа с методом Reset
type Pool[T resetter] struct {
	pool sync.Pool
}

// New создаёт пул, newObject вызывается когда в пуле нет свободных объектов
// Если newObject равен nil, пустой пул возвращает нулевое значение типа
func New[T resetter](newObject func() T) *Pool[T] {
	return &Pool[T]{
		pool: sync.Pool{
			New: func() interface{} {
				if newObject != nil {
					return newObject()
				}
				var zero T
				return zero
			},
		},
	}
}

// Get возвращает объект из пула или создаёт новый
func (p *Pool[T]) Get() T {
	if value := p.pool.Get(); value != nil {
		return value.(T)
	}
	var zero T
	return zero
}

// Put сбрасывает состояние объекта и возвращает его в пул
func (p *Pool[T]) Put(value T) {
	value.Reset()
	p.pool.Put(value)
}
