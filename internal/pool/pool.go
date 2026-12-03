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
func New[T resetter](newObject func() T) *Pool[T] {
	return &Pool[T]{
		pool: sync.Pool{
			New: func() interface{} { return newObject() },
		},
	}
}

// Get возвращает объект из пула или создаёт новый
func (p *Pool[T]) Get() T {
	return p.pool.Get().(T)
}

// Put сбрасывает состояние объекта и возвращает его в пул
func (p *Pool[T]) Put(value T) {
	value.Reset()
	p.pool.Put(value)
}
