package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"nodemail/internal/config"
)

func TestSchedulerPollsImmediatelyAndPeriodically(t *testing.T) {
	cfg := config.SchedulerConfig{
		PollIntervalSeconds: 1,
		PollImmediately:     true,
		MaxConcurrentPeers:  2,
	}
	peers := []config.PeerConfig{
		{NodeID: "nm1-a", Address: "127.0.0.1:2777"},
		{NodeID: "nm1-b", Address: "127.0.0.1:2778"},
	}
	var mu sync.Mutex
	cycles := 0
	scheduler := New(cfg, peers, func(ctx context.Context, peer config.PeerConfig) error {
		mu.Lock()
		cycles++
		mu.Unlock()
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		scheduler.Run(ctx)
		close(done)
	}()
	time.Sleep(1200 * time.Millisecond)
	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if cycles < 4 {
		t.Fatalf("poll calls = %d, want at least 4", cycles)
	}
}

func TestSchedulerStopsOnContextCancellation(t *testing.T) {
	scheduler := New(
		config.SchedulerConfig{PollIntervalSeconds: 60, PollImmediately: false},
		nil,
		func(context.Context, config.PeerConfig) error { return nil },
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		scheduler.Run(ctx)
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop")
	}
}
