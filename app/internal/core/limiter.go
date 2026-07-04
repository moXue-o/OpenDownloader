package core

import (
	"sync"
	"time"
)

type Limiter struct {
	maxSpeed    int64
	currentSpeed int64
	burst       int64
	tokens      int64
	lastUpdate  time.Time
	mu          sync.Mutex
}

func NewLimiter() *Limiter {
	return &Limiter{
		maxSpeed:    0,
		burst:       1024 * 1024,
		tokens:      1024 * 1024,
		lastUpdate:  time.Now(),
	}
}

func (l *Limiter) SetMaxSpeed(maxSpeed int64) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.maxSpeed = maxSpeed
}

func (l *Limiter) Allow(n int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.maxSpeed == 0 {
		return true
	}

	now := time.Now()
	elapsed := now.Sub(l.lastUpdate).Seconds()
	l.tokens += int64(float64(l.maxSpeed) * elapsed)
	if l.tokens > l.burst {
		l.tokens = l.burst
	}
	l.lastUpdate = now

	if l.tokens >= n {
		l.tokens -= n
		return true
	}

	return false
}

func (l *Limiter) Wait(n int64) {
	for {
		if l.Allow(n) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}