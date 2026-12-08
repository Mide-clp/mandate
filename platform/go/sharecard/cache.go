package sharecard

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Key is the content hash of the card.
// The same theme, words, numbers and size always give the same key. A change gives a new key.
// It is the cache key and the ETag of the image.
func (r *Renderer) Key(c Card, s Size) string {
	b, _ := json.Marshal(struct {
		V    string
		T    string
		Size Size
		Card Card
	}{Version, r.fp, s, c})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// cache keeps recent PNGs in memory and removes the least recently used first.
// If it has a folder, it also keeps them on disk.
type cache struct {
	dir   string
	max   int
	mu    sync.Mutex
	order *list.List
	items map[string]*list.Element
}

type entry struct {
	key string
	png []byte
}

func newCache(dir string, max int) *cache {
	if max <= 0 {
		max = 128
	}
	return &cache{dir: dir, max: max, order: list.New(), items: map[string]*list.Element{}}
}

func (c *cache) path(key string) string { return filepath.Join(c.dir, key[:2], key+".png") }

func (c *cache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	if el, ok := c.items[key]; ok {
		c.order.MoveToFront(el)
		c.mu.Unlock()
		return el.Value.(*entry).png, true
	}
	c.mu.Unlock()
	if c.dir == "" {
		return nil, false
	}
	b, err := os.ReadFile(c.path(key))
	if err != nil || len(b) == 0 {
		return nil, false
	}
	c.remember(key, b)
	return b, true
}

func (c *cache) put(key string, b []byte) {
	c.remember(key, b)
	if c.dir == "" {
		return
	}
	// Write, then rename, so a reader never sees a partial file.
	// After a failed write, the card is drawn again later.
	p := c.path(key)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".card-*")
	if err != nil {
		return
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
	}
}

func (c *cache) remember(key string, b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.order.MoveToFront(el)
		return
	}
	c.items[key] = c.order.PushFront(&entry{key, b})
	for c.order.Len() > c.max {
		old := c.order.Back()
		c.order.Remove(old)
		delete(c.items, old.Value.(*entry).key)
	}
}
