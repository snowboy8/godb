package core

import "sync"

type queryCache struct {
	mu      sync.RWMutex
	enabled bool
	items   map[string]cachedRecords
}

type cachedRecords struct {
	records []Record
	stats   QueryStats
}

func newQueryCache(enabled bool) *queryCache {
	return &queryCache{
		enabled: enabled,
		items:   make(map[string]cachedRecords),
	}
}

func (c *queryCache) Enabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.enabled
}

func (c *queryCache) SetEnabled(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled = enabled
	if !enabled {
		c.items = make(map[string]cachedRecords)
	}
}

func (c *queryCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = make(map[string]cachedRecords)
}

func (c *queryCache) Get(key string) ([]Record, QueryStats, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.enabled {
		return nil, QueryStats{}, false
	}
	item, ok := c.items[key]
	if !ok {
		return nil, QueryStats{}, false
	}
	return cloneRecords(item.records), item.stats, true
}

func (c *queryCache) Put(key string, records []Record, stats QueryStats) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.enabled {
		return
	}
	c.items[key] = cachedRecords{
		records: cloneRecords(records),
		stats:   stats,
	}
}
