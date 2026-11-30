package main

import (
	"context"
	"testing"
	"time"
)

func TestWaitBounded_ReturnsTrueWhenWaitFinishes(t *testing.T) {
	t.Parallel()

	if !waitBounded(context.Background(), func() {}) {
		t.Fatal("waitBounded = false, want true when wait returns")
	}
}

func TestWaitBounded_ReturnsFalseWhenContextEndsFirst(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	done := make(chan bool, 1)
	go func() { done <- waitBounded(ctx, func() { <-release }) }()

	select {
	case got := <-done:
		if got {
			t.Fatal("waitBounded = true, want false when context ends first")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("waitBounded blocked past context cancellation")
	}
}
