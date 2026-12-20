package scheduler

import (
	"context"
	"sync"
	"time"

	"nodemail/internal/config"
)

type PollFunc func(context.Context, config.PeerConfig) error

type Scheduler struct {
	cfg     config.SchedulerConfig
	peers   []config.PeerConfig
	poll    PollFunc
	onError func(config.PeerConfig, error)
	running bool
	mu      sync.Mutex
}

func New(cfg config.SchedulerConfig, peers []config.PeerConfig, poll PollFunc) *Scheduler {
	return &Scheduler{cfg: cfg, peers: peers, poll: poll}
}

func (s *Scheduler) SetErrorHandler(handler func(config.PeerConfig, error)) {
	s.onError = handler
}

func (s *Scheduler) Run(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	if s.cfg.PollImmediately {
		s.pollPeers(ctx)
	}
	interval := s.cfg.PollIntervalSeconds
	if interval <= 0 {
		interval = 60
	}
	ticker := time.NewTicker(time.Duration(interval) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollPeers(ctx)
		}
	}
}

func (s *Scheduler) pollPeers(ctx context.Context) {
	maxConcurrent := s.cfg.MaxConcurrentPeers
	if maxConcurrent <= 0 {
		maxConcurrent = 4
	}
	semaphore := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	for _, peer := range s.peers {
		peer := peer
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			if err := s.poll(ctx, peer); err != nil && s.onError != nil {
				s.onError(peer, err)
			}
		}()
	}
	wg.Wait()
}

func (s *Scheduler) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}
