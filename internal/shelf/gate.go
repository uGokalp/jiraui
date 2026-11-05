package shelf

import (
	"context"
	"sync"
)

// gate is the shelf's concurrency limit. Background refreshes may use
// every lane but one, so a click still has a lane when prefetch is busy.
type gate struct {
	mu    sync.Mutex
	cond  *sync.Cond
	max   int
	bgMax int
	used  int
	bg    int
}

func newGate(lanes int) *gate {
	g := &gate{}
	g.cond = sync.NewCond(&g.mu)
	g.set(lanes)
	return g
}

func (g *gate) set(lanes int) {
	if lanes < 1 {
		lanes = 1
	}
	g.mu.Lock()
	g.max = lanes
	g.bgMax = lanes - 1
	if g.bgMax < 1 {
		g.bgMax = lanes
	}
	g.cond.Broadcast()
	g.mu.Unlock()
}

func (g *gate) acquire(ctx context.Context, foreground bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	stop := context.AfterFunc(ctx, func() { g.cond.Broadcast() })
	defer stop()

	g.mu.Lock()
	defer g.mu.Unlock()
	for !g.fits(foreground) {
		if err := ctx.Err(); err != nil {
			return err
		}
		g.cond.Wait()
	}
	if err := ctx.Err(); err != nil && !g.fits(foreground) {
		return err
	}
	g.used++
	if !foreground {
		g.bg++
	}
	return nil
}

func (g *gate) fits(foreground bool) bool {
	if g.used >= g.max {
		return false
	}
	if !foreground && g.bg >= g.bgMax {
		return false
	}
	return true
}

func (g *gate) release(foreground bool) {
	g.mu.Lock()
	g.used--
	if !foreground {
		g.bg--
	}
	if g.used < 0 {
		g.used = 0
	}
	if g.bg < 0 {
		g.bg = 0
	}
	g.cond.Broadcast()
	g.mu.Unlock()
}

func (g *gate) inUse() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.used
}
