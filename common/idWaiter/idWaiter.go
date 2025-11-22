package idWaiter

import (
	"sync"
)

type IDWaiter struct {
	mu      sync.Mutex
	ids     map[int64]struct{}
	waiters map[int64][]chan struct{}
}

var (
	instance *IDWaiter
	once     sync.Once
)

// Singleton getter
func Get() *IDWaiter {
	once.Do(func() {
		instance = &IDWaiter{
			ids:     make(map[int64]struct{}),
			waiters: make(map[int64][]chan struct{}),
		}
	})
	return instance
}

// Добавить ID
func (w *IDWaiter) Add(id int64) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.ids[id] = struct{}{}
}

// Удалить ID + разбудить всех, кто ждёт
func (w *IDWaiter) Remove(id int64) {
	w.mu.Lock()

	// удаляем
	delete(w.ids, id)

	// будим всех waiters
	waitList := w.waiters[id]
	delete(w.waiters, id)

	w.mu.Unlock()

	// уведомление после unlock (важно!)
	for _, ch := range waitList {
		close(ch)
	}
}

// Ждать, пока id исчезнет
// Если id нет — не блокирует
func (w *IDWaiter) Wait(id int64) {
	w.mu.Lock()

	// если id уже нет — не блокируем
	if _, exists := w.ids[id]; !exists {
		w.mu.Unlock()
		return
	}

	// создаём канал ожидания
	ch := make(chan struct{})
	w.waiters[id] = append(w.waiters[id], ch)

	w.mu.Unlock()

	// ждём удаления
	<-ch
}
