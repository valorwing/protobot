package safeQueue

import (
	"context"
	"protobot/common/queue"
	"sync"
	"time"
)

// --- Потокобезопасная обёртка с ожиданием ---

// SafeQueue делает операцию потокобезопасной.
// Реализует блокирующее Pop (WaitDequeue) и неблокирующие Enqueue/Dequeue.
type SafeQueue[T any] struct {
	q        *queue.Queue[T]
	mu       sync.Mutex
	notEmpty *sync.Cond
	closed   bool
}

// NewSafeQueue создаёт потокобезопасную очередь.
func NewSafeQueue[T any](cap int) *SafeQueue[T] {
	q := queue.NewQueue[T](cap)
	sq := &SafeQueue[T]{q: q}
	sq.notEmpty = sync.NewCond(&sq.mu)
	return sq
}

// Enqueue кладёт элемент и разбуждает ожидающих.
func (s *SafeQueue[T]) Enqueue(v T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.q.Enqueue(v)
	s.notEmpty.Signal()
}

// Dequeue неблокирующая — как у небезопасной очереди.
func (s *SafeQueue[T]) Dequeue() (T, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.q.Dequeue()
}

// WaitDequeue блокирует до получения элемента или до отмены через контекст.
// Возвращает (zero, false) если контекст отменён или очередь закрыта и пуста.
func (s *SafeQueue[T]) WaitDequeue(ctx context.Context) (T, bool) {
	var zero T

	// Fast path without goroutine per wait: use condition var but allow ctx cancellation via goroutine.
	s.mu.Lock()
	for s.q.Size == 0 && !s.closed {
		// если нет deadline in ctx, используй Wait(); но нужно поддержать ctx.
		if ctx.Err() != nil {
			s.mu.Unlock()
			return zero, false
		}
		// для поддержки ctx: проверяем, есть ли deadline/Done канал
		done := ctx.Done()
		if done == nil {
			s.notEmpty.Wait()
		} else {
			// wait with spurious wakeups: use goroutine to signal cond on ctx done
			waitCh := make(chan struct{})
			go func() {
				select {
				case <-done:
					s.notEmpty.L.Lock()
					s.notEmpty.Broadcast() // разбудить, чтобы сломать цикл
					s.notEmpty.L.Unlock()
				case <-waitCh:
					// normal wakeup, do nothing
				}
			}()
			s.notEmpty.Wait()
			close(waitCh)
		}
	}
	if s.q.Size == 0 {
		// либо closed либо ctx отменил (см цикл)
		s.mu.Unlock()
		return zero, false
	}
	v, _ := s.q.Dequeue()
	s.mu.Unlock()
	return v, true
}

// TryWaitDequeue делает WaitDequeue, но с таймаутом duration.
// Если duration==0 — немедленная попытка (эквивалент Dequeue без блокирования).
func (s *SafeQueue[T]) TryWaitDequeue(duration time.Duration) (T, bool) {
	if duration == 0 {
		return s.Dequeue()
	}
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	return s.WaitDequeue(ctx)
}

// Close помечает очередь закрытой и разбудит всех ожидающих.
func (s *SafeQueue[T]) Close() {
	s.mu.Lock()
	s.closed = true
	s.notEmpty.Broadcast()
	s.mu.Unlock()
}
