package deep

import (
	"context"
	"testing"
	"time"
)

func TestSharedPoolBasic(t *testing.T) {
	pool := NewSharedPool(2)

	// Можно взять два слота.
	if err := pool.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire #1 failed: %v", err)
	}
	if err := pool.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire #2 failed: %v", err)
	}

	// Третий должен блокироваться.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := pool.Acquire(ctx); err == nil {
		t.Fatalf("Acquire #3 should have blocked (pool full)")
	}
	pool.Put() // Освобождаем одно.
	ctx, cancel = context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := pool.Acquire(ctx); err != nil {
		t.Fatalf("Acquire #3 should succeed after Put: %v", err)
	}
	pool.Put()
	pool.Put()
}

func TestSharedPoolAddExpands(t *testing.T) {
	pool := NewSharedPool(1)

	if err := pool.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire failed: %v", err)
	}
	pool.Add(2) // Добавляем 2 слота → total = 3.
	if err := pool.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire #2 should succeed after Add: %v", err)
	}
	if err := pool.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire #3 should succeed after Add: %v", err)
	}
	pool.Put()
	pool.Put()
	pool.Put()
}

func TestSharedPoolZeroCapacity(t *testing.T) {
	pool := NewSharedPool(0) // Валидируется до 1.
	if err := pool.Acquire(context.Background()); err != nil {
		t.Fatalf("Acquire failed for capacity=0 (should be 1): %v", err)
	}
	pool.Put()
}
