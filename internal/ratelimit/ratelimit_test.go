package ratelimit

import (
	"sync"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	w := New(3, time.Minute, func() time.Time { return now })
	for i := range 3 {
		if !w.Allow() {
			t.Fatalf("evento %d recusado", i+1)
		}
		now = now.Add(10 * time.Second)
	}
	if w.Allow() {
		t.Fatal("4º evento no mesmo minuto deveria ser recusado")
	}
	// 10:00:30 → o primeiro (10:00:00) sai da janela às 10:01:00
	now = time.Date(2026, 12, 21, 10, 0, 59, 0, time.UTC)
	if w.Allow() {
		t.Error("ainda dentro da janela")
	}
	now = time.Date(2026, 12, 21, 10, 1, 0, 0, time.UTC)
	if !w.Allow() {
		t.Error("o primeiro saiu da janela: deveria aceitar")
	}
	if w.Allow() {
		t.Error("os outros dois ainda estão na janela")
	}
}

func TestWindowOffAndNil(t *testing.T) {
	var nilW *Window
	off := New(0, time.Minute, nil)
	for range 100 {
		if !nilW.Allow() || !off.Allow() {
			t.Fatal("sem limite deveria aceitar tudo")
		}
	}
}

func TestWindowConcurrent(t *testing.T) {
	w := New(50, time.Hour, nil)
	var mu sync.Mutex
	ok := 0
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w.Allow() {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 50 {
		t.Errorf("aceitos = %d, quer 50", ok)
	}
}
