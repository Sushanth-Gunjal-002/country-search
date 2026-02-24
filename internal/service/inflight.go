package service

import "sync"

// inflightGroup deduplicates concurrent work per key.
// It is a tiny, purpose-built alternative to x/sync/singleflight.
type inflightGroup[T any] struct {
	mu sync.Mutex
	m  map[string]*inflightCall[T]
}

type inflightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

func (g *inflightGroup[T]) do(key string, fn func() (T, error)) (T, error) {
	g.mu.Lock()
	if g.m == nil {
		g.m = make(map[string]*inflightCall[T])
	}
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		<-c.done
		return c.val, c.err
	}
	c := &inflightCall[T]{done: make(chan struct{})}
	g.m[key] = c
	g.mu.Unlock()

	c.val, c.err = fn()

	g.mu.Lock()
	delete(g.m, key)
	g.mu.Unlock()
	close(c.done)
	return c.val, c.err
}

