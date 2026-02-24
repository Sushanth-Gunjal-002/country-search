package cache

import "sync"

// MemoryCache is a thread-safe in-memory cache.
//
// It intentionally provides only Get/Set per assessment requirements.
type MemoryCache struct {
	mu sync.RWMutex
	m  map[string]any
}

func NewMemoryCache() *MemoryCache {
	return &MemoryCache{m: make(map[string]any)}
}

func (c *MemoryCache) Get(key string) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.m[key]
	return v, ok
}

func (c *MemoryCache) Set(key string, value any) {
	c.mu.Lock()
	c.m[key] = value
	c.mu.Unlock()
}

