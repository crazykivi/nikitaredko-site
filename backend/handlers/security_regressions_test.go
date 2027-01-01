package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGetArticle_RejectsInvalidIDWithoutOutlineCall(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": infoRoute(OutlineDocument{
			ID: "a1", Title: "Hello", Text: "Body", PublishedAt: &pub, CollectionID: "c1",
		}),
	})
	h := newHTTPTestHandler(t, mock)

	w := doGetArticle(t, h, strings.Repeat("a", 129))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 0 {
		t.Errorf("documents.info calls = %d, want 0 for invalid id", got)
	}
}

func TestGetArticle_MissingIsNegativelyCached(t *testing.T) {
	notFound := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
	}
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/documents.info": notFound,
	})
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }

	if w := doGetArticle(t, h, "missing"); w.Code != http.StatusNotFound {
		t.Fatalf("first request status = %d, want 404", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Fatalf("documents.info calls = %d, want 1", got)
	}

	now = now.Add(30 * time.Second)
	if w := doGetArticle(t, h, "missing"); w.Code != http.StatusNotFound {
		t.Fatalf("cached 404 status = %d, want 404", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Errorf("documents.info calls within negative-cache window = %d, want 1", got)
	}

	now = now.Add(articlePageNotFoundTTL)
	if w := doGetArticle(t, h, "missing"); w.Code != http.StatusNotFound {
		t.Fatalf("after expiry status = %d, want 404", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 2 {
		t.Errorf("documents.info calls after negative-cache expiry = %d, want 2", got)
	}
}

// TestGetArticle_HiddenIsNegativelyCached: скрытая (archived/draft) статья
// на JSON-пути должна помечаться negative-cache, как и удалённая — иначе
// каждый запрос к её ID бьёт в Outline documents.info.
func TestGetArticle_HiddenIsNegativelyCached(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	archived := "2025-03-01T00:00:00Z"
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": infoRoute(OutlineDocument{
			ID: "a1", Title: "Hello", Text: "Body",
			PublishedAt: &pub, ArchivedAt: &archived, CollectionID: "c1",
		}),
	})
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }

	if w := doGetArticle(t, h, "a1"); w.Code != http.StatusNotFound {
		t.Fatalf("first request status = %d, want 404", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Fatalf("documents.info calls = %d, want 1", got)
	}

	now = now.Add(30 * time.Second)
	if w := doGetArticle(t, h, "a1"); w.Code != http.StatusNotFound {
		t.Fatalf("cached 404 status = %d, want 404", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Errorf("documents.info calls within negative-cache window = %d, want 1", got)
	}
}

func TestResolveArticlePage_RevalidatesCachedHiddenArticle(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	archived := "2025-03-01T00:00:00Z"
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": infoRoute(OutlineDocument{
			ID: "a1", Title: "Hello", Text: "Body",
			PublishedAt: &pub, ArchivedAt: &archived, CollectionID: "c1",
		}),
	})
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }
	h.cache.Set("public_articles_processed", []Article{{ID: "a1", Title: "Hello"}})
	h.markVerified("a1")

	now = now.Add(articleRevalidateInterval + time.Second)
	if h.ResolveArticlePage(context.Background(), "a1") {
		t.Fatal("ResolveArticlePage = true, want false for hidden cached article")
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Fatalf("documents.info calls = %d, want 1", got)
	}

	if h.ResolveArticlePage(context.Background(), "a1") {
		t.Fatal("second ResolveArticlePage = true, want false from negative cache")
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Errorf("documents.info calls after negative cache = %d, want 1", got)
	}
}

func TestGetRSS_HostCacheBounded(t *testing.T) {
	t.Setenv("SITE_URL", "")
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.list":   docsRoute(),
	})
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }

	const maxHosts = 8
	for i := 0; i < maxHosts+1; i++ {
		now = now.Add(time.Second)
		w := doRSSRequestWithHost(t, h, fmt.Sprintf("host-%d.example.com", i), nil)
		if w.Code != http.StatusOK {
			t.Fatalf("host %d status = %d, want 200", i, w.Code)
		}
	}

	evictedKey := "rss_feed:host-0.example.com"
	if _, ok := h.cache.Get(evictedKey); ok {
		t.Errorf("oldest host feed %s must be evicted", evictedKey)
	}
	for i := 1; i <= maxHosts; i++ {
		key := fmt.Sprintf("rss_feed:host-%d.example.com", i)
		if _, ok := h.cache.Get(key); !ok {
			t.Errorf("expected cached feed for %s", key)
		}
	}
}
