package infrastructure

import (
	"math"
	"sync"
	"time"
)

type InMemoryCooldownGuard struct {
	mu            sync.Mutex
	duration      time.Duration
	lastTriggered map[string]time.Time
	nowFn         func() time.Time
}

func NewInMemoryCooldownGuard(duration time.Duration) *InMemoryCooldownGuard {
	return NewInMemoryCooldownGuardWithClock(duration, time.Now)
}

func NewInMemoryCooldownGuardWithClock(duration time.Duration, nowFn func() time.Time) *InMemoryCooldownGuard {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &InMemoryCooldownGuard{
		duration:      duration,
		lastTriggered: make(map[string]time.Time),
		nowFn:         nowFn,
	}
}

func (g *InMemoryCooldownGuard) Allow(action string) (bool, int) {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.nowFn()
	if last, ok := g.lastTriggered[action]; ok {
		elapsed := now.Sub(last)
		if elapsed < g.duration {
			remaining := g.duration - elapsed
			retryAfter := int(math.Ceil(remaining.Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			return false, retryAfter
		}
	}

	g.lastTriggered[action] = now
	return true, 0
}
