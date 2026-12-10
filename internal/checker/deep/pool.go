package deep

import (
	"context"
	"sync"
)

// SharedPool — динамический общий семафор слотов (TCP/DEEP).
// В момент, когда TCP-стадия завершает работу, её слоты освобождаются и добавляются
// в пул для DEEP. Размер пула можно увеличивать/уменьшать на лету.
type SharedPool struct {
	sem      chan struct{}
	mu       sync.Mutex
	capacity int
}

// NewSharedPool создаёт пул с capacity слотов.
func NewSharedPool(capacity int) *SharedPool {
	if capacity < 1 {
		capacity = 1
	}
	return &SharedPool{
		sem:      make(chan struct{}, capacity),
		capacity: capacity,
	}
}

// Acquire ждёт свободного слота и берёт его; если ctx завершился — возвращает ctx.Err().
func (p *SharedPool) Acquire(ctx context.Context) error {
	select {
	case p.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Put освобождает ранее взятый слот.
func (p *SharedPool) Put() {
	<-p.sem
}

// Add добавляет новые слоты в пул (эффективно увеличивает capacity на n).
func (p *SharedPool) Add(n int) {
	if n <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	newCapacity := p.capacity + n
	newSem := make(chan struct{}, newCapacity)

	// Активные слоты переносятся в новый канал (сохраняем текущих пользователей).
	for i := 0; i < p.capacity; i++ {
		select {
		case token := <-p.sem:
			newSem <- token
		default:
			// Канал пуст: добавляем токен, чтобы не терять активные операции.
			newSem <- struct{}{}
		}
	}
	close(p.sem)
	p.sem = newSem
	p.capacity = newCapacity
}
