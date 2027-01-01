package cache

import (
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/patrickmn/go-cache"
)

// attachmentKeyPrefix — префикс ключей вложений (картинок и файлов) в кэше.
// Вложения контент-адресуемы (ETag) и меняются редко, поэтому вебхук об
// изменениях статей не сбрасывает их.
const attachmentKeyPrefix = "attachment_"

type Cache struct {
	cache        *cache.Cache
	ttl          time.Duration
	staleMu      sync.RWMutex
	stale        map[string]interface{}
	eventMu      sync.Mutex
	seenEvents   map[string]time.Time
	OnInvalidate func(id string)
	OnFlush      func()
}

func New() *Cache {
	ttlMinutes := 30
	if ttl := os.Getenv("CACHE_TTL_MINUTES"); ttl != "" {
		if v, err := strconv.Atoi(ttl); err == nil && v >= 0 {
			ttlMinutes = v
		}
	}

	ttl := time.Duration(ttlMinutes) * time.Minute

	c := cache.New(ttl, 10*time.Minute)

	if ttlMinutes > 0 {
		log.Printf("[Cache] Enabled: TTL=%d minutes", ttlMinutes)
	} else {
		log.Println("[Cache] Disabled")
	}

	return &Cache{
		cache:      c,
		ttl:        ttl,
		stale:      make(map[string]interface{}),
		seenEvents: make(map[string]time.Time),
	}
}

func (c *Cache) Get(key string) (interface{}, bool) {
	if c.ttl == 0 {
		return nil, false
	}
	return c.cache.Get(key)
}

func (c *Cache) Set(key string, value interface{}) {
	if c.ttl == 0 {
		return
	}
	c.cache.Set(key, value, c.ttl)
}
func (c *Cache) Delete(key string) {
	c.cache.Delete(key)
}

// Evict удаляет ключ из fresh- и stale-кэша. Для точечной инвалидации:
// удалённая/скрытая статья не должна «восставать» из stale при недоступном
// Outline, а unrelated-ключи при этом остаются нетронутыми.
func (c *Cache) Evict(key string) {
	c.cache.Delete(key)
	c.staleMu.Lock()
	delete(c.stale, key)
	c.staleMu.Unlock()
}

// EvictPrefix удаляет все fresh- и stale-ключи с заданным префиксом, не
// затрагивая вложения (они контент-адресуемы и вебхуками не сбрасываются).
func (c *Cache) EvictPrefix(prefix string) int {
	if strings.HasPrefix(prefix, attachmentKeyPrefix) ||
		strings.HasPrefix(attachmentKeyPrefix, prefix) {
		return 0
	}

	items := c.cache.Items() // возвращает копию — безопасно удалять во время итерации
	removed := 0
	for k := range items {
		if !strings.HasPrefix(k, prefix) || strings.HasPrefix(k, attachmentKeyPrefix) {
			continue
		}
		c.cache.Delete(k)
		removed++
	}

	c.staleMu.Lock()
	for k := range c.stale {
		if !strings.HasPrefix(k, prefix) || strings.HasPrefix(k, attachmentKeyPrefix) {
			continue
		}
		delete(c.stale, k)
		removed++
	}
	c.staleMu.Unlock()
	return removed
}

// InvalidateDocument точечно сбрасывает кэш одного документа Outline:
// его статью и OG-картинку, а также производные от списка статей ключи
// (списки, поиск, RSS/sitemap, about/uses — любой из них мог быть этим
// документом). Кэш и stale остальных статей сохраняются.
func (c *Cache) InvalidateDocument(id string) {
	if c.OnInvalidate != nil {
		c.OnInvalidate(id)
	}
	c.Evict("article_" + id)
	c.Evict("og_" + id)
	for _, key := range []string{
		"all_docs_raw",
		"articles_list",
		"articles_structured",
		"search_index",
		"public_articles_processed",
		"about_page",
		"uses_page",
	} {
		c.Evict(key)
	}
	feeds := c.EvictPrefix("rss_feed") + c.EvictPrefix("sitemap_feed")
	log.Printf("[Cache] Document %s invalidated (related keys + %d feed keys)", id, feeds)
}
func (c *Cache) Flush() {
	c.cache.Flush()
	log.Println("[Cache] Flushed")
}

// SetStale сохраняет копию значения, которая переживает истечение TTL и
// сброс кэша. Используется как fallback, когда Outline недоступен.
func (c *Cache) SetStale(key string, value interface{}) {
	c.staleMu.Lock()
	c.stale[key] = value
	c.staleMu.Unlock()
}

// GetStale возвращает последнюю удачную копию значения, если она есть.
func (c *Cache) GetStale(key string) (interface{}, bool) {
	c.staleMu.RLock()
	v, ok := c.stale[key]
	c.staleMu.RUnlock()
	return v, ok
}

// FlushContent удаляет всё закэшированное содержимое, кроме вложений, включая
// stale-копии. Вебхук об изменении статьи должен сбросить списки и статьи, но не
// вложения (они контент-адресуемы и меняются редко).
//
// Stale-копии удаляются намеренно: иначе скрытая/черновая статья «восстаёт» из
// stale, когда Outline недоступен (см. GetArticle stale-fallback).
func (c *Cache) FlushContent() {
	items := c.cache.Items() // возвращает копию — безопасно удалять во время итерации
	removed := 0
	for k := range items {
		if strings.HasPrefix(k, attachmentKeyPrefix) {
			continue
		}
		c.cache.Delete(k)
		removed++
	}

	c.staleMu.Lock()
	staleRemoved := 0
	for k := range c.stale {
		if strings.HasPrefix(k, attachmentKeyPrefix) {
			continue
		}
		delete(c.stale, k)
		staleRemoved++
	}
	c.staleMu.Unlock()

	log.Printf("[Cache] Content flushed (%d keys, %d stale, attachments kept)", removed, staleRemoved)
	if c.OnFlush != nil {
		c.OnFlush()
	}
}
func (c *Cache) Keys() []string {
	items := c.cache.Items()
	keys := make([]string, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	return keys
}
func (c *Cache) GetTTL() time.Duration {
	return c.ttl
}
func (c *Cache) IsEnabled() bool {
	return c.ttl > 0
}
