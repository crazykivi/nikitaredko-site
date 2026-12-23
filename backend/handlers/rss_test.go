package handlers

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestParseDateForRSS_ValidDate(t *testing.T) {
	got := parseDateForRSS("2025-01-15T10:30:00Z")

	expected := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC).Format(time.RFC1123Z)
	if got != expected {
		t.Errorf("parseDateForRSS = %q, want %q", got, expected)
	}
}

func TestParseDateForRSS_InvalidDate(t *testing.T) {
	got := parseDateForRSS("not-a-date")
	if got != "" {
		t.Errorf("invalid date should yield empty pubDate (omitted), got %q", got)
	}
}

func TestParseDateForRSS_EmptyString(t *testing.T) {
	got := parseDateForRSS("")
	if got != "" {
		t.Errorf("empty input should yield empty pubDate (omitted), got %q", got)
	}
}

type rssFeedXML struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Description string `xml:"description"`
		Items       []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
			GUID        string `xml:"guid"`
		} `xml:"item"`
	} `xml:"channel"`
}

func doRSSRequest(t *testing.T, h *ArticleHandler, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return performRequest(t, func(r *gin.Engine) {
		r.GET("/api/rss.xml", h.GetRSS)
	}, http.MethodGet, "/api/rss.xml", headers)
}

func doRSSRequestWithHost(t *testing.T, h *ArticleHandler, host string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/rss.xml", nil)
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	c.Request = req
	h.GetRSS(c)
	return w
}

func newFeedTestContext(host string, headers map[string]string) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	c.Request = req
	return c
}

func TestSiteBaseURL(t *testing.T) {
	t.Run("SITE_URL takes priority and is trimmed", func(t *testing.T) {
		t.Setenv("SITE_URL", " https://canonical.example.com/ ")
		c := newFeedTestContext("request.example.com", nil)
		if got := siteBaseURL(c); got != "https://canonical.example.com" {
			t.Errorf("siteBaseURL = %q, want canonical URL without trailing slash", got)
		}
	})

	t.Run("falls back to request host and forwarded proto", func(t *testing.T) {
		t.Setenv("SITE_URL", "")
		c := newFeedTestContext("example.com", map[string]string{"X-Forwarded-Proto": "https"})
		if got := siteBaseURL(c); got != "https://example.com" {
			t.Errorf("siteBaseURL = %q, want https://example.com", got)
		}
	})

	t.Run("falls back to http when no proto hint", func(t *testing.T) {
		t.Setenv("SITE_URL", "")
		c := newFeedTestContext("example.com", nil)
		if got := siteBaseURL(c); got != "http://example.com" {
			t.Errorf("siteBaseURL = %q, want http://example.com", got)
		}
	})
}

func TestFeedCacheKeySuffix(t *testing.T) {
	t.Run("empty when SITE_URL is set", func(t *testing.T) {
		t.Setenv("SITE_URL", "https://canonical.example.com")
		c := newFeedTestContext("example.com", nil)
		if got := feedCacheKeySuffix(c); got != "" {
			t.Errorf("feedCacheKeySuffix = %q, want empty", got)
		}
	})

	t.Run("host suffix when SITE_URL is unset", func(t *testing.T) {
		t.Setenv("SITE_URL", "")
		c := newFeedTestContext("example.com", nil)
		if got := feedCacheKeySuffix(c); got != ":example.com" {
			t.Errorf("feedCacheKeySuffix = %q, want :example.com", got)
		}
	})
}

func TestGetRSS(t *testing.T) {
	now := "2025-01-01T00:00:00Z"

	t.Run("valid feed sorting limit and filtering", func(t *testing.T) {
		t.Setenv("SITE_TITLE", "Test Blog")
		t.Setenv("SITE_DESCRIPTION", "Test Desc")

		docs := make([]OutlineDocument, 0, 27)
		for i := 0; i < 25; i++ {
			id := fmt.Sprintf("doc-%02d", i)
			day := fmt.Sprintf("2025-01-%02dT00:00:00Z", i+1)
			docs = append(docs, OutlineDocument{
				ID:           id,
				Title:        fmt.Sprintf("Title %02d", i),
				Text:         "Body " + id,
				CreatedAt:    day,
				PublishedAt:  &day,
				CollectionID: "c1",
			})
		}
		docs = append(docs,
			OutlineDocument{ID: "draft", Title: "Draft", Text: "draft", CreatedAt: "2025-02-01T00:00:00Z", PublishedAt: nil, CollectionID: "c1"},
			OutlineDocument{ID: "secret", Title: "Secret", Text: "secret", CreatedAt: "2025-02-02T00:00:00Z", PublishedAt: &now, CollectionID: "c2"},
			OutlineDocument{ID: "archived", Title: "Archived", Text: "archived", CreatedAt: "2025-02-03T00:00:00Z", PublishedAt: &now, ArchivedAt: &now, CollectionID: "c1"},
			OutlineDocument{ID: "deleted", Title: "Deleted", Text: "deleted", CreatedAt: "2025-02-04T00:00:00Z", PublishedAt: &now, DeletedAt: &now, CollectionID: "c1"},
		)

		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c1", Name: "Blog"},
				OutlineCollection{ID: "c2", Name: "Secret"},
			),
			"/api/documents.list": docsRoute(docs...),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})

		w := doRSSRequest(t, h, map[string]string{"X-Forwarded-Proto": "https"})
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}

		var feed rssFeedXML
		if err := xml.Unmarshal(w.Body.Bytes(), &feed); err != nil {
			t.Fatalf("invalid xml: %v\nbody=%s", err, w.Body.String())
		}
		if feed.Channel.Title != "Test Blog" || feed.Channel.Description != "Test Desc" {
			t.Errorf("channel = %q/%q", feed.Channel.Title, feed.Channel.Description)
		}
		if !strings.Contains(w.Body.String(), "<link>https://example.com</link>") {
			t.Errorf("channel link missing, body=%s", w.Body.String())
		}
		if len(feed.Channel.Items) != 20 {
			t.Fatalf("items len = %d, want 20", len(feed.Channel.Items))
		}
		if feed.Channel.Items[0].GUID != "doc-24" {
			t.Errorf("first item = %q, want doc-24", feed.Channel.Items[0].GUID)
		}
		if feed.Channel.Items[19].GUID != "doc-05" {
			t.Errorf("last item = %q, want doc-05", feed.Channel.Items[19].GUID)
		}
		if feed.Channel.Items[0].Link != "https://example.com/articles/doc-24" {
			t.Errorf("item link = %q", feed.Channel.Items[0].Link)
		}
		if feed.Channel.Items[0].Description != "Body doc-24" {
			t.Errorf("item description = %q, want Body doc-24", feed.Channel.Items[0].Description)
		}
		if feed.Channel.Items[0].PubDate == "" {
			t.Error("expected non-empty pubDate")
		}
		for _, item := range feed.Channel.Items {
			switch item.GUID {
			case "draft", "secret", "archived", "deleted":
				t.Errorf("unexpected item %q in feed", item.GUID)
			}
		}
	})

	t.Run("special characters in cdata", func(t *testing.T) {
		t.Setenv("SITE_TITLE", "Blog")
		t.Setenv("SITE_DESCRIPTION", "Desc")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "sp", Title: "A & B <C>", Text: "Desc & <more>",
				CreatedAt: now, PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doRSSRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		raw := w.Body.String()
		if !strings.Contains(raw, "<![CDATA[A & B <C>]]>") {
			t.Errorf("expected raw CDATA title, body=%s", raw)
		}
		if !strings.Contains(raw, "<![CDATA[Desc & <more>]]>") {
			t.Errorf("expected raw CDATA description, body=%s", raw)
		}
		if strings.Contains(raw, "&amp;") {
			t.Errorf("unexpected html/XML escaping inside CDATA: %s", raw)
		}
		var feed rssFeedXML
		if err := xml.Unmarshal(w.Body.Bytes(), &feed); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(feed.Channel.Items) != 1 {
			t.Fatalf("items len = %d, want 1", len(feed.Channel.Items))
		}
		if feed.Channel.Items[0].Title != "A & B <C>" {
			t.Errorf("title = %q", feed.Channel.Items[0].Title)
		}
		if feed.Channel.Items[0].Description != "Desc & <more>" {
			t.Errorf("description = %q", feed.Channel.Items[0].Description)
		}
	})

	t.Run("default scheme is http", func(t *testing.T) {
		t.Setenv("SITE_TITLE", "")
		t.Setenv("SITE_DESCRIPTION", "")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "Doc", Text: "Body",
				CreatedAt: now, PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doRSSRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var feed rssFeedXML
		if err := xml.Unmarshal(w.Body.Bytes(), &feed); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if !strings.Contains(w.Body.String(), "<link>http://example.com</link>") {
			t.Errorf("channel link missing, body=%s", w.Body.String())
		}
		if feed.Channel.Title != "Nikita Redko - Блог" {
			t.Errorf("default title = %q", feed.Channel.Title)
		}
		if feed.Channel.Description != "Блог Никиты Редко: статьи о разработке, проектах, мыслях вслух и всём подряд." {
			t.Errorf("default description = %q", feed.Channel.Description)
		}
		if len(feed.Channel.Items) != 1 || feed.Channel.Items[0].Link != "http://example.com/articles/d1" {
			t.Errorf("items = %+v", feed.Channel.Items)
		}
	})

	t.Run("SITE_URL is used as canonical base URL", func(t *testing.T) {
		t.Setenv("SITE_URL", "https://canonical.example.com")
		now := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "Doc", Text: "Body",
				CreatedAt: now, PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)

		w := doRSSRequestWithHost(t, h, "other.example.com", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(w.Body.String(), "<link>https://canonical.example.com</link>") {
			t.Errorf("channel link should use SITE_URL, body=%s", w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "https://canonical.example.com/articles/d1") {
			t.Errorf("item link should use SITE_URL, body=%s", w.Body.String())
		}

		// A request from a different host must hit the same global cache entry.
		w2 := doRSSRequestWithHost(t, h, "yet-another.example.com", nil)
		if w2.Body.String() != w.Body.String() {
			t.Errorf("second host should hit the same cache entry")
		}
		if mock.total() != 2 {
			t.Errorf("upstream calls = %d, want 2 (collections + documents once)", mock.total())
		}
	})

	t.Run("cache is isolated per host when SITE_URL is unset", func(t *testing.T) {
		t.Setenv("SITE_URL", "")
		now := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "Doc", Text: "Body",
				CreatedAt: now, PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)

		wA := doRSSRequestWithHost(t, h, "host-a.example.com", nil)
		if wA.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", wA.Code)
		}
		if !strings.Contains(wA.Body.String(), "http://host-a.example.com/articles/d1") {
			t.Errorf("feed for host A should use host A, body=%s", wA.Body.String())
		}

		// Host B must not receive host A's cached feed.
		wB := doRSSRequestWithHost(t, h, "host-b.example.com", nil)
		if !strings.Contains(wB.Body.String(), "http://host-b.example.com/articles/d1") {
			t.Errorf("feed for host B should use host B, body=%s", wB.Body.String())
		}

		// Host A again: cache hit, no new upstream calls.
		before := mock.total()
		wA2 := doRSSRequestWithHost(t, h, "host-a.example.com", nil)
		if mock.total() != before {
			t.Errorf("upstream calls = %d, want %d (cache hit)", mock.total(), before)
		}
		if !strings.Contains(wA2.Body.String(), "http://host-a.example.com/articles/d1") {
			t.Errorf("cached feed for host A should be served, body=%s", wA2.Body.String())
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("rss_feed:example.com", "<rss>cached</rss>")
		w := doRSSRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Body.String() != "<rss>cached</rss>" {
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
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "Doc", Text: "Body",
				CreatedAt: now, PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("rss_feed:example.com", 123)
		w := doRSSRequest(t, h, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var feed rssFeedXML
		if err := xml.Unmarshal(w.Body.Bytes(), &feed); err != nil {
			t.Fatalf("invalid xml: %v", err)
		}
		if len(feed.Channel.Items) != 1 {
			t.Errorf("items len = %d, want 1", len(feed.Channel.Items))
		}
	})

	t.Run("collections api error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := doRSSRequest(t, h, nil)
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
		w := doRSSRequest(t, h, nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("xml escaping and cdata terminator", func(t *testing.T) {
		t.Setenv("SITE_TITLE", "A & B <C>")
		t.Setenv("SITE_DESCRIPTION", "Desc & <more>")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "x]]>y", Text: "Body",
				CreatedAt: now, PublishedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doRSSRequestWithHost(t, h, "example.com&foo", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		raw := w.Body.String()
		for _, substr := range []string{
			`<title>A &amp; B &lt;C&gt;</title>`,
			`<description>Desc &amp; &lt;more&gt;</description>`,
			`<link>http://example.com&amp;foo</link>`,
			`<atom:link href="http://example.com&amp;foo/api/rss.xml"`,
			`<link>http://example.com&amp;foo/articles/d1</link>`,
			`x]]]]><![CDATA[>y`,
		} {
			if !strings.Contains(raw, substr) {
				t.Errorf("raw body should contain %q\n\nbody=%s", substr, raw)
			}
		}
		var feed rssFeedXML
		if err := xml.Unmarshal(w.Body.Bytes(), &feed); err != nil {
			t.Fatalf("invalid xml: %v\nbody=%s", err, raw)
		}
		if feed.Channel.Title != "A & B <C>" {
			t.Errorf("channel title = %q", feed.Channel.Title)
		}
		if feed.Channel.Description != "Desc & <more>" {
			t.Errorf("channel description = %q", feed.Channel.Description)
		}
		if len(feed.Channel.Items) != 1 {
			t.Fatalf("items len = %d, want 1", len(feed.Channel.Items))
		}
		if feed.Channel.Items[0].Title != "x]]>y" {
			t.Errorf("item title = %q, want x]]>y", feed.Channel.Items[0].Title)
		}
		if feed.Channel.Items[0].Link != "http://example.com&foo/articles/d1" {
			t.Errorf("item link = %q", feed.Channel.Items[0].Link)
		}
	})
}
