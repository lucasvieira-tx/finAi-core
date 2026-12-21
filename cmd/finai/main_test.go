package main

import (
	"context"
	"errors"
	"testing"
	"time"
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
