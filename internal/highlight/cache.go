package highlight

import "container/list"

// DefaultCacheCapacity is the number of highlighted files retained in the LRU cache (SPEC §8.3).
const DefaultCacheCapacity = 20

type cacheEntry struct {
	key Key
	res Result
}

// Cache is a fixed-capacity LRU cache keyed by (Path, Size, ModTimeNano, Style).
type Cache struct {
	cap   int
	ll    *list.List
	items map[Key]*list.Element
}

// NewCache creates an LRU cache holding up to capacity entries.
// If capacity <= 0, DefaultCacheCapacity (20) is used.
func NewCache(capacity int) *Cache {
	if capacity <= 0 {
		capacity = DefaultCacheCapacity
	}
	return &Cache{
		cap:   capacity,
		ll:    list.New(),
		items: make(map[Key]*list.Element, capacity),
	}
}

// Get looks up key, promoting it to most-recently-used on hit.
func (c *Cache) Get(key Key) (Result, bool) {
	if c == nil {
		return Result{}, false
	}
	elem, ok := c.items[key]
	if !ok {
		return Result{}, false
	}
	c.ll.MoveToFront(elem)
	return elem.Value.(cacheEntry).res, true
}

// Put inserts or updates key as most-recently-used, evicting the least-recently-used
// entry if capacity is exceeded.
func (c *Cache) Put(key Key, res Result) {
	if c == nil {
		return
	}
	if elem, ok := c.items[key]; ok {
		elem.Value = cacheEntry{key: key, res: res}
		c.ll.MoveToFront(elem)
		return
	}
	elem := c.ll.PushFront(cacheEntry{key: key, res: res})
	c.items[key] = elem
	if c.ll.Len() > c.cap {
		oldest := c.ll.Back()
		if oldest != nil {
			c.ll.Remove(oldest)
			delete(c.items, oldest.Value.(cacheEntry).key)
		}
	}
}

// Len returns the current number of cached entries.
func (c *Cache) Len() int {
	if c == nil {
		return 0
	}
	return c.ll.Len()
}

// Clear empties the cache.
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.ll.Init()
	clear(c.items)
}
