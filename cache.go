package main

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Data cache: parses the JSON file, reloads only when mtime/size changes.
// ---------------------------------------------------------------------------

type dataCache struct {
	mu       sync.RWMutex
	filePath string
	loaded   bool
	modTime  time.Time
	size     int64
	data     []Municipality
	version  uint64
}

func (c *dataCache) get() ([]Municipality, uint64, error) {
	fi, err := os.Stat(c.filePath)
	if err != nil {
		return nil, 0, err
	}
	mod := fi.ModTime()
	sz := fi.Size()

	c.mu.RLock()
	if c.loaded && c.modTime.Equal(mod) && c.size == sz {
		d, v := c.data, c.version
		c.mu.RUnlock()
		return d, v, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded && c.modTime.Equal(mod) && c.size == sz {
		return c.data, c.version, nil
	}

	raw, err := os.ReadFile(c.filePath)
	if err != nil {
		return nil, 0, err
	}
	var data []Municipality
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, 0, err
	}
	c.data = data
	c.modTime = mod
	c.size = sz
	c.version++
	c.loaded = true
	return data, c.version, nil
}

// ---------------------------------------------------------------------------
// Response cache: keyed by path + canonical query, TTL + max entries.
// ---------------------------------------------------------------------------

type respEntry struct {
	body    []byte
	expires time.Time
	version uint64
}

type responseCache struct {
	mu      sync.RWMutex
	entries map[string]respEntry
	max     int
	ttl     time.Duration
}

func newResponseCache(max int, ttl time.Duration) *responseCache {
	return &responseCache{entries: make(map[string]respEntry), max: max, ttl: ttl}
}

func (c *responseCache) enabled() bool { return c.ttl > 0 && c.max > 0 }

func (c *responseCache) get(key string, ver uint64) ([]byte, bool) {
	if !c.enabled() {
		return nil, false
	}
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || e.version != ver || time.Now().After(e.expires) {
		return nil, false
	}
	return e.body, true
}

func (c *responseCache) set(key string, body []byte, ver uint64) {
	if !c.enabled() {
		return
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
		for len(c.entries) >= c.max {
			for k := range c.entries {
				delete(c.entries, k)
				break
			}
		}
	}
	c.entries[key] = respEntry{body: body, expires: now.Add(c.ttl), version: ver}
}