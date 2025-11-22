package queue

// Queue — generic очередь (не потокобезопасная).
// Реализована как кольцевой буфер с автоматическим ресайзом.
type Queue[T any] struct {
	buf  []T
	head int // индекс первого элемента
	tail int // индекс следующего вставляемого слота
	Size int
}

// NewQueue создаёт очередь с начальной ёмкостью cap (>0). Если cap <=0 — используется 16.
func NewQueue[T any](cap int) *Queue[T] {
	if cap <= 0 {
		cap = 16
	}
	return &Queue[T]{buf: make([]T, cap)}
}

// Len возвращает количество элементов.
func (q *Queue[T]) Len() int { return q.Size }

// Cap возвращает текущую ёмкость буфера.
func (q *Queue[T]) Cap() int { return len(q.buf) }

// IsEmpty true если пусто.
func (q *Queue[T]) IsEmpty() bool { return q.Size == 0 }

// Enqueue добавляет элемент в конец очереди.
func (q *Queue[T]) Enqueue(v T) {
	if q.Size == len(q.buf) {
		q.grow()
	}
	q.buf[q.tail] = v
	q.tail++
	if q.tail == len(q.buf) {
		q.tail = 0
	}
	q.Size++
}

// Dequeue удаляет и возвращает первый элемент.
// Второй возвращаемый параметр == false — очередь пуста.
func (q *Queue[T]) Dequeue() (T, bool) {
	var zero T
	if q.Size == 0 {
		return zero, false
	}
	v := q.buf[q.head]
	// обнуляем слот чтобы помочь GC (если T — pointer-like)
	var empty T
	q.buf[q.head] = empty

	q.head++
	if q.head == len(q.buf) {
		q.head = 0
	}
	q.Size--
	// при желании можно уменьшать буфер при сильном падении size — но обычно не нужно
	return v, true
}

// Peek возвращает первый элемент без удаления.
func (q *Queue[T]) Peek() (T, bool) {
	var zero T
	if q.Size == 0 {
		return zero, false
	}
	return q.buf[q.head], true
}

// Clear очищает очередь и обнуляет все элементы.
func (q *Queue[T]) Clear() {
	if q.Size == 0 {
		return
	}
	// обнуляем используемую часть
	if q.head < q.tail {
		for i := q.head; i < q.tail; i++ {
			var empty T
			q.buf[i] = empty
		}
	} else {
		// хвост "переполнен" кольцом
		for i := q.head; i < len(q.buf); i++ {
			var empty T
			q.buf[i] = empty
		}
		for i := 0; i < q.tail; i++ {
			var empty T
			q.buf[i] = empty
		}
	}
	q.head, q.tail, q.Size = 0, 0, 0
}

// ForEach применяет fn ко всем элементам в порядке очереди.
// Если fn вернёт false — итерация прерывается.
func (q *Queue[T]) ForEach(fn func(T) bool) {
	if q.Size == 0 {
		return
	}
	if q.head < q.tail {
		for i := q.head; i < q.tail; i++ {
			if !fn(q.buf[i]) {
				return
			}
		}
	} else {
		for i := q.head; i < len(q.buf); i++ {
			if !fn(q.buf[i]) {
				return
			}
		}
		for i := 0; i < q.tail; i++ {
			if !fn(q.buf[i]) {
				return
			}
		}
	}
}

// internal: увеличивает буфер (обычно вдвое), копируя элементы подряд.
func (q *Queue[T]) grow() {
	old := q.buf
	var newCap int
	if len(old) == 0 {
		newCap = 16
	} else {
		newCap = len(old) * 2
	}
	n := make([]T, newCap)
	if q.Size == 0 {
		q.buf = n
		q.head, q.tail = 0, 0
		return
	}
	// копируем элементы в порядке очереди
	if q.head < q.tail {
		copy(n, old[q.head:q.tail])
	} else {
		nCopied := copy(n, old[q.head:])
		copy(n[nCopied:], old[:q.tail])
	}
	q.buf = n
	q.head = 0
	q.tail = q.Size
}
