package main

import (
	"sync"
	"time"
)

type applyStatus struct {
	Policy      string
	Phase       string
	Done        int
	Total       int
	SecondsLeft int
}

type applyProgress struct {
	mu      sync.Mutex
	status  applyStatus
	started time.Time
}

func (p *applyProgress) start(policy string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.status = applyStatus{Policy: policy, Phase: "checking"}
}

func (p *applyProgress) stage(phase string, total int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.status.Total == 0 && total > 0 {
		p.started = time.Now()
	}

	p.status.Phase = phase
	p.status.Total = total
}

func (p *applyProgress) advance() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.status.Done++
}

func (p *applyProgress) snapshot() applyStatus {
	p.mu.Lock()
	defer p.mu.Unlock()

	s := p.status

	if s.Done >= 3 && s.Done < s.Total {
		s.SecondsLeft = int(time.Since(p.started).Seconds() * float64(s.Total-s.Done) / float64(s.Done))
	}

	return s
}

func (p *applyProgress) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.status = applyStatus{}
}
