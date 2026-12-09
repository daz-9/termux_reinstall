package rish

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestPipePriorityPreemptsBackground(t *testing.T) {
	p := &Pipe{}
	if err := p.acquire(context.Background(), true); err != nil {
		t.Fatalf("initial acquire: %v", err)
	}

	var mu sync.Mutex
	var order []string
	var wg sync.WaitGroup

	// Queue a background waiter first.
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := p.acquire(context.Background(), false); err != nil {
			t.Errorf("bg acquire: %v", err)
			return
		}
		mu.Lock()
		order = append(order, "bg")
		mu.Unlock()
		p.release()
	}()

	// Wait until bg is enqueued.
	for {
		p.mu.Lock()
		n := len(p.lowQ)
		p.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}

	// Queue a high-priority waiter second; it must run before bg.
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := p.acquire(context.Background(), true); err != nil {
			t.Errorf("high acquire: %v", err)
			return
		}
		mu.Lock()
		order = append(order, "high")
		mu.Unlock()
		p.release()
	}()

	for {
		p.mu.Lock()
		n := len(p.highQ)
		p.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}

	p.release()
	wg.Wait()

	if len(order) != 2 || order[0] != "high" || order[1] != "bg" {
		t.Fatalf("got order %v, want [high bg]", order)
	}
}

func TestPipeAcquireRespectsContextCancel(t *testing.T) {
	p := &Pipe{}
	if err := p.acquire(context.Background(), true); err != nil {
		t.Fatalf("initial acquire: %v", err)
	}
	defer p.release()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	if err := p.acquire(ctx, false); err != context.DeadlineExceeded {
		t.Fatalf("got err=%v, want DeadlineExceeded", err)
	}

	p.mu.Lock()
	leftover := len(p.lowQ) + len(p.highQ)
	p.mu.Unlock()
	if leftover != 0 {
		t.Fatalf("cancelled waiter was not removed from queue (leftover=%d)", leftover)
	}
}
