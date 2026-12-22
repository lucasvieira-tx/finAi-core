package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lucasvieira-tx/finAi-core/internal/scheduler"
)

func TestRunAllCancelsOthersOnError(t *testing.T) {
	boom := errors.New("boom")
	stopped := make(chan struct{})
	err := runAll(t.Context(),
		func(context.Context) error { return boom },
		func(ctx context.Context) error { <-ctx.Done(); close(stopped); return nil },
	)
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, quer boom", err)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Error("a outra função não foi cancelada")
	}
}

func TestRunAllNoError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	wait := func(ctx context.Context) error { <-ctx.Done(); return nil }
	if err := runAll(ctx, wait, wait); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestUntilNext(t *testing.T) {
	for _, c := range []struct {
		at   scheduler.Clock
		h    int
		want time.Duration
	}{
		{scheduler.Clock{Hour: 20}, 12, 16 * time.Hour},              // domingo 20h → segunda 12h
		{scheduler.Clock{Hour: 9}, 48, 63 * time.Hour},               // dia 1 9h → fim do dia 3
		{scheduler.Clock{Hour: 23, Minute: 30}, 0, 30 * time.Minute}, // mínimo
	} {
		got := untilNext(c.at, c.h)
		if c.want < time.Hour {
			c.want = time.Hour
		}
		if got != c.want {
			t.Errorf("untilNext(%s, %d) = %s, quer %s", c.at, c.h, got, c.want)
		}
	}
}

func TestOpenToNetwork(t *testing.T) {
	for addr, want := range map[string]bool{":8080": true, "0.0.0.0:8080": true, "[::]:8080": true, "127.0.0.1:8080": false, "localhost:8080": false, "x": false} {
		if got := openToNetwork(addr); got != want {
			t.Errorf("openToNetwork(%q) = %v", addr, got)
		}
	}
}
