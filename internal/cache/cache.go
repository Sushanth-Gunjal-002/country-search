package cache

// Cache is a minimal in-memory cache interface.
//
// Keys are treated as opaque; callers should normalize keys as needed.
type Cache interface {
	Get(key string) (any, bool)
	Set(key string, value any)
}

