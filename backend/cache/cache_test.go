package cache

import (
	"os"
	"testing"
	"time"
)

func TestCache_SetGet(t *testing.T) {
	c := New()

	c.Set("key1", "value1")

	val, found := c.Get("key1")
	if !found {
		t.Fatal("key1 should be found")
	}
	if val != "value1" {
		t.Errorf("value = %v, want 'value1'", val)
	}
}

func TestCache_GetMiss(t *testing.T) {
	c := New()

	_, found := c.Get("nonexistent")
	if found {
		t.Error("nonexistent key should not be found")
	}
}

func TestCache_Delete(t *testing.T) {
	c := New()

	c.Set("key1", "value1")
	c.Delete("key1")

	_, found := c.Get("key1")
	if found {
		t.Error("deleted key should not be found")
	}
}

func TestCache_Flush(t *testing.T) {
	c := New()

	c.Set("a", 1)
	c.Set("b", 2)
	c.Set("c", 3)
	c.Flush()

	keys := c.Keys()
	if len(keys) != 0 {
		t.Errorf("after flush, keys = %d, want 0", len(keys))
	}
}

func TestCache_Keys(t *testing.T) {
	c := New()

	c.Set("x", 1)
	c.Set("y", 2)

	keys := c.Keys()
	if len(keys) != 2 {
		t.Errorf("keys count = %d, want 2", len(keys))
	}
}

func TestCache_IsEnabled(t *testing.T) {
	c := New()
	if !c.IsEnabled() {
		t.Error("default cache should be enabled")
	}
}

func TestCache_GetTTL(t *testing.T) {
	c := New()
	expected := 30 * time.Minute
	if c.GetTTL() != expected {
		t.Errorf("TTL = %v, want %v", c.GetTTL(), expected)
	}
}

func TestCache_DisabledWhenTTLZero(t *testing.T) {
	os.Setenv("CACHE_TTL_MINUTES", "0")
	defer os.Unsetenv("CACHE_TTL_MINUTES")

	c := New()

	if c.IsEnabled() {
		t.Error("cache with TTL=0 should be disabled")
	}

	c.Set("key", "value")
	_, found := c.Get("key")
	if found {
		t.Error("disabled cache should not store values")
	}
}

func TestCache_CustomTTL(t *testing.T) {
	os.Setenv("CACHE_TTL_MINUTES", "5")
	defer os.Unsetenv("CACHE_TTL_MINUTES")

	c := New()
	expected := 5 * time.Minute
	if c.GetTTL() != expected {
		t.Errorf("TTL = %v, want %v", c.GetTTL(), expected)
	}
}

func TestCache_ComplexValues(t *testing.T) {
	c := New()

	type TestStruct struct {
		Name  string
		Value int
	}

	c.Set("struct", TestStruct{Name: "test", Value: 42})

	val, found := c.Get("struct")
	if !found {
		t.Fatal("struct should be found")
	}

	ts, ok := val.(TestStruct)
	if !ok {
		t.Fatalf("expected TestStruct, got %T", val)
	}
	if ts.Name != "test" || ts.Value != 42 {
		t.Errorf("struct = %+v", ts)
	}
}

func TestCache_Stale(t *testing.T) {
	c := New()

	c.SetStale("article_x", "last-good")

	val, found := c.GetStale("article_x")
	if !found {
		t.Fatal("stale value should be found")
	}
	if val != "last-good" {
		t.Errorf("stale value = %v, want 'last-good'", val)
	}

	if _, found := c.GetStale("missing"); found {
		t.Error("missing stale key should not be found")
	}
}

func TestCache_StaleSurvivesFlush(t *testing.T) {
	c := New()

	c.Set("content", "fresh")
	c.SetStale("content", "last-good")

	c.Flush()

	if _, found := c.Get("content"); found {
		t.Error("content should be gone after flush")
	}
	if val, found := c.GetStale("content"); !found || val != "last-good" {
		t.Errorf("stale should survive flush, got (%v, %v)", val, found)
	}
}

func TestCache_FlushContent(t *testing.T) {
	c := New()

	c.Set("articles_list", []string{"a", "b"})
	c.Set("article_x", "some article")
	c.Set("attachment_abc", "binary-data")
	c.Set("attachment_def", "more-data")

	c.FlushContent()

	if _, found := c.Get("articles_list"); found {
		t.Error("content key should be flushed")
	}
	if _, found := c.Get("article_x"); found {
		t.Error("article key should be flushed")
	}
	if _, found := c.Get("attachment_abc"); !found {
		t.Error("attachment key should survive FlushContent")
	}
	if _, found := c.Get("attachment_def"); !found {
		t.Error("attachment key should survive FlushContent")
	}
}

func TestCache_Evict(t *testing.T) {
	c := New()

	c.Set("article_x", "fresh")
	c.SetStale("article_x", "last-good")
	c.Set("article_y", "fresh-y")
	c.SetStale("article_y", "stale-y")

	c.Evict("article_x")

	if _, found := c.Get("article_x"); found {
		t.Error("fresh key should be evicted")
	}
	if _, found := c.GetStale("article_x"); found {
		t.Error("stale key should be evicted")
	}
	if _, found := c.Get("article_y"); !found {
		t.Error("unrelated fresh key should survive Evict")
	}
	if _, found := c.GetStale("article_y"); !found {
		t.Error("unrelated stale key should survive Evict")
	}
}

func TestCache_EvictPrefix(t *testing.T) {
	c := New()

	c.Set("rss_feed", "a")
	c.SetStale("rss_feed:host", "b")
	c.Set("sitemap_feed", "c")
	c.Set("attachment_rss_feed", "keep")

	if n := c.EvictPrefix("rss_feed"); n != 2 {
		t.Errorf("removed = %d, want 2", n)
	}
	if _, found := c.Get("rss_feed"); found {
		t.Error("fresh prefixed key should be evicted")
	}
	if _, found := c.GetStale("rss_feed:host"); found {
		t.Error("stale prefixed key should be evicted")
	}
	if _, found := c.Get("sitemap_feed"); !found {
		t.Error("non-matching key should survive EvictPrefix")
	}
	if _, found := c.Get("attachment_rss_feed"); !found {
		t.Error("attachment key should never be evicted by webhook invalidation")
	}
}

func TestCache_EvictPrefixCannotEvictAttachments(t *testing.T) {
	c := New()
	c.Set("attachment_abc", "binary")

	if n := c.EvictPrefix("attachment_"); n != 0 {
		t.Errorf("removed = %d, want 0", n)
	}
	if _, found := c.Get("attachment_abc"); !found {
		t.Error("attachment key should survive attachment prefix invalidation")
	}
}

// TestCache_FlushContentClearsStale проверяет, что сброс контента по вебхуку
// удаляет и stale-копии (иначе скрытая/черновая статья «восстаёт» из stale,
// когда Outline недоступен). Вложения в stale сохраняются — как и fresh-ключи.
func TestCache_FlushContentClearsStale(t *testing.T) {
	c := New()

	c.Set("article_x", "fresh")
	c.SetStale("article_x", "last-good")
	c.SetStale("attachment_y", "att-stale")

	c.FlushContent()

	if _, found := c.GetStale("article_x"); found {
		t.Error("stale content key should be cleared by FlushContent")
	}
	if _, found := c.GetStale("attachment_y"); !found {
		t.Error("stale attachment key should survive FlushContent")
	}
}
