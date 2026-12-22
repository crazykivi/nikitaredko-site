package handlers

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParseDateForSitemap_Valid(t *testing.T) {
	got := parseDateForSitemap("2025-06-15T14:00:00Z")
	if got != "2025-06-15" {
		t.Errorf("parseDateForSitemap = %q, want '2025-06-15'", got)
	}
}

func TestParseDateForSitemap_Invalid(t *testing.T) {
	got := parseDateForSitemap("garbage")
	if got != "" {
		t.Errorf("invalid date should yield empty lastmod (omitted), got %q", got)
	}
}

type sitemapXML struct {
	XMLName xml.Name `xml:"urlset"`
	URLs    []struct {
		Loc        string `xml:"loc"`
		LastMod    string `xml:"lastmod"`
		ChangeFreq string `xml:"changefreq"`
		Priority   string `xml:"priority"`
	} `xml:"url"`
}

func doSitemapRequest(t *testing.T, h *ArticleHandler, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return performRequest(t, func(r *gin.Engine) {
		r.GET("/sitemap.xml", h.GetSitemap)
	}, http.MethodGet, "/sitemap.xml", headers)
}

func doSitemapRequestWithHost(t *testing.T, h *ArticleHandler, host string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	c.Request = req
	h.GetSitemap(c)
	return w
}

func TestGetSitemap(t *testing.T) {
	pub1 := "2025-06-15T14:00:00Z"
	pub2 := "2025-05-01T00:00:00Z"

	t.Run("valid sitemap with base urls and articles", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c1", Name: "Blog"},
				OutlineCollection{ID: "c2", Name: "Secret"},
			),
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "new", Title: "New", CreatedAt: pub1, PublishedAt: &pub1, CollectionID: "c1"},
				OutlineDocument{ID: "old", Title: "Old", CreatedAt: pub2, PublishedAt: &pub2, CollectionID: "c1"},
				OutlineDocument{ID: "draft", Title: "Draft", CreatedAt: pub1, PublishedAt: nil, CollectionID: "c1"},
				OutlineDocument{ID: "secret", Title: "Secret", CreatedAt: pub1, PublishedAt: &pub1, CollectionID: "c2"},
			),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})

		w := doSitemapRequest(t, h, map[string]string{"X-Forwarded-Proto": "https"})
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}

		var sm sitemapXML
		if err := xml.Unmarshal(w.Body.Bytes(), &sm); err != nil {
			t.Fatalf("invalid xml: %v\nbody=%s", err, w.Body.String())
		}
		if len(sm.URLs) != 6 {
			t.Fatalf("urls len = %d, want 6", len(sm.URLs))
		}

		type wantURLEntry struct {
			loc        string
			lastMod    string
			changefreq string
			priority   string
		}
		// Статические страницы не имеют достоверной даты изменения — lastmod опускается.
		expected := []wantURLEntry{
			{"https://example.com/", "", "daily", "1.0"},
			{"https://example.com/articles", "", "daily", "0.9"},
			{"https://example.com/about", "", "monthly", "0.7"},
			{"https://example.com/uses", "", "monthly", "0.6"},
			{"https://example.com/articles/new", "2025-06-15", "weekly", "0.8"},
			{"https://example.com/articles/old", "2025-05-01", "weekly", "0.8"},
		}
		for i, want := range expected {
			got := sm.URLs[i]
			if got.Loc != want.loc || got.LastMod != want.lastMod ||
				got.ChangeFreq != want.changefreq || got.Priority != want.priority {
				t.Errorf("url[%d] = %+v, want %+v", i, got, want)
			}
		}
	})

	t.Run("article lastmod uses updatedAt when present", func(t *testing.T) {
		created := "2025-01-01T00:00:00Z"
		updated := "2025-09-09T12:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "upd", Title: "Updated", CreatedAt: created, UpdatedAt: updated,
				PublishedAt: &created, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var sm sitemapXML
		if err := xml.Unmarshal(w.Body.Bytes(), &sm); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(sm.URLs) != 5 {
			t.Fatalf("urls len = %d, want 5", len(sm.URLs))
		}
		if sm.URLs[4].LastMod != "2025-09-09" {
			t.Errorf("lastmod = %q, want 2025-09-09 (updatedAt, not createdAt)", sm.URLs[4].LastMod)
		}
	})

	t.Run("invalid date omits lastmod", func(t *testing.T) {
		now := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "bad-date", Title: "Bad", CreatedAt: "garbage",
				PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var sm sitemapXML
		if err := xml.Unmarshal(w.Body.Bytes(), &sm); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(sm.URLs) != 5 {
			t.Fatalf("urls len = %d, want 5", len(sm.URLs))
		}
		if sm.URLs[4].LastMod != "" {
			t.Errorf("lastmod = %q, want empty (omitted for unparseable date)", sm.URLs[4].LastMod)
		}
	})

	t.Run("default scheme is http", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list":   docsRoute(),
		})
		h := newHTTPTestHandler(t, mock)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var sm sitemapXML
		if err := xml.Unmarshal(w.Body.Bytes(), &sm); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(sm.URLs) != 4 {
			t.Fatalf("urls len = %d, want 4", len(sm.URLs))
		}
		if sm.URLs[0].Loc != "http://example.com/" {
			t.Errorf("loc = %q, want http://example.com/", sm.URLs[0].Loc)
		}
	})

	t.Run("SITE_URL is used as canonical base URL", func(t *testing.T) {
		t.Setenv("SITE_URL", "https://canonical.example.com")
		pub1 := "2025-06-15T14:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "Doc", CreatedAt: pub1, PublishedAt: &pub1, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)

		w := doSitemapRequestWithHost(t, h, "other.example.com", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(w.Body.String(), "https://canonical.example.com/articles/d1") {
			t.Errorf("article loc should use SITE_URL, body=%s", w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "<loc>https://canonical.example.com/</loc>") {
			t.Errorf("root loc should use SITE_URL, body=%s", w.Body.String())
		}

		// A request from a different host must hit the same global cache entry.
		w2 := doSitemapRequestWithHost(t, h, "yet-another.example.com", nil)
		if w2.Body.String() != w.Body.String() {
			t.Errorf("second host should hit the same cache entry")
		}
		if mock.total() != 2 {
			t.Errorf("upstream calls = %d, want 2 (collections + documents once)", mock.total())
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("sitemap_feed:example.com", "<urlset>cached</urlset>")
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Body.String() != "<urlset>cached</urlset>" {
			t.Errorf("body = %q", w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("corrupted cache is recomputed", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list":   docsRoute(),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("sitemap_feed:example.com", 123)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var sm sitemapXML
		if err := xml.Unmarshal(w.Body.Bytes(), &sm); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(sm.URLs) != 4 {
			t.Errorf("urls len = %d, want 4", len(sm.URLs))
		}
	})

	t.Run("collections api error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("documents api error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list":   errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("escapes loc", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "a&b", Title: "Doc", CreatedAt: pub1,
				PublishedAt: &pub1, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doSitemapRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(w.Body.String(), "http://example.com/articles/a&amp;b") {
			t.Errorf("loc not escaped, body=%s", w.Body.String())
		}
		var sm sitemapXML
		if err := xml.Unmarshal(w.Body.Bytes(), &sm); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(sm.URLs) != 5 || sm.URLs[4].Loc != "http://example.com/articles/a&b" {
			t.Errorf("urls = %+v", sm.URLs)
		}
	})
}
