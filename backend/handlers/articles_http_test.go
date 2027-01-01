package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"

	"nikitaredko-backend/cache"
)

const testIndexWithAppMarker = `<html><head>
<title>default</title>
<meta name="description" content="Default" />
<meta property="og:title" content="Default" />
<meta property="og:description" content="Default" />
<meta property="og:url" content="Default" />
<meta property="og:type" content="website" />
<meta property="og:image" content="Default" />
</head><body><div id="app"></div></body></html>`

type outlineMock struct {
	srv    *httptest.Server
	mu     sync.Mutex
	counts map[string]int
}

func newOutlineMock(t *testing.T, routes map[string]http.HandlerFunc) *outlineMock {
	t.Helper()
	m := &outlineMock{counts: map[string]int{}}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.counts[r.URL.Path]++
		m.mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if h, ok := routes[r.URL.Path]; ok {
			h(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *outlineMock) count(path string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.counts[path]
}

func (m *outlineMock) total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	total := 0
	for _, c := range m.counts {
		total += c
	}
	return total
}

func rawRoute(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func okData(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": data})
}

func collectionsRoute(colls ...OutlineCollection) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		okData(w, colls)
	}
}

func docsRoute(docs ...OutlineDocument) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		okData(w, docs)
	}
}

// paginatedDocsRoute serves docs honoring limit/offset from the request body,
// mimicking Outline's pagination middleware (max limit 100).
func paginatedDocsRoute(docs []OutlineDocument) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Limit  int `json:"limit"`
			Offset int `json:"offset"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if body.Limit <= 0 || body.Limit > 100 {
			body.Limit = 100
		}
		if body.Offset < 0 {
			body.Offset = 0
		}
		end := body.Offset + body.Limit
		if end > len(docs) {
			end = len(docs)
		}
		page := []OutlineDocument{}
		if body.Offset < len(docs) {
			page = docs[body.Offset:end]
		}
		okData(w, page)
	}
}

func infoRoute(doc OutlineDocument) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		okData(w, doc)
	}
}

func errorRoute(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream failure", status)
	}
}

func newTestCache(t *testing.T) *cache.Cache {
	t.Helper()
	t.Setenv("CACHE_TTL_MINUTES", "30")
	return cache.New()
}

func newHTTPTestHandler(t *testing.T, mock *outlineMock, mutate ...func(*ArticleHandler)) *ArticleHandler {
	t.Helper()
	h := &ArticleHandler{
		apiKey:              "test-key",
		cache:               newTestCache(t),
		allowAllCollections: true,
	}
	if mock != nil {
		h.outlineURL = mock.srv.URL
		h.httpClient = mock.srv.Client()
	}
	for _, fn := range mutate {
		fn(h)
	}
	return h
}

func performRequest(t *testing.T, setup func(*gin.Engine), method, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if setup != nil {
		setup(r)
	}
	req := httptest.NewRequest(method, target, nil)
	req.Host = "example.com"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doGetArticle(t *testing.T, h *ArticleHandler, id string) *httptest.ResponseRecorder {
	t.Helper()
	return performRequest(t, func(r *gin.Engine) {
		r.GET("/articles/:id", h.GetArticle)
	}, http.MethodGet, "/articles/"+id, nil)
}

func TestGetArticle(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	created := "2025-01-01T00:00:00Z"

	t.Run("success", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.info": infoRoute(OutlineDocument{
				ID:           "a1",
				Title:        "Hello",
				Text:         "Body text",
				CreatedAt:    created,
				PublishedAt:  &pub,
				CollectionID: "c1",
				Tags:         []string{"go"},
			}),
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "a1")

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		var art Article
		if err := json.Unmarshal(w.Body.Bytes(), &art); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if art.ID != "a1" || art.Title != "Hello" {
			t.Errorf("unexpected article: %+v", art)
		}
		if art.CollectionName != "Blog" {
			t.Errorf("CollectionName = %q, want Blog", art.CollectionName)
		}
		if art.Excerpt != "Body text" {
			t.Errorf("Excerpt = %q, want Body text", art.Excerpt)
		}
		if art.PublishedAt != pub || art.CreatedAt != created {
			t.Errorf("dates = %q/%q, want %q/%q", art.PublishedAt, art.CreatedAt, pub, created)
		}
		if art.ReadTime < 1 {
			t.Errorf("ReadTime = %d, want >= 1", art.ReadTime)
		}
		if mock.count("/api/documents.info") != 1 {
			t.Errorf("documents.info calls = %d, want 1", mock.count("/api/documents.info"))
		}
	})

	t.Run("not found via http 404 with not_found marker", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			},
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "missing")
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Article not found") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("http 404 without not_found marker is 502", func(t *testing.T) {
		// Голый 404 (например, от reverse-proxy при неверном OUTLINE_API_URL)
		// не должен маскироваться под «ресурс не найден» — это ошибка апстрима.
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusNotFound),
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "missing")
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502 (bare 404 must not be masked as not-found)", w.Code)
		}
	})

	t.Run("not found via ok false not_found", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": rawRoute(`{"ok":false,"error":"not_found"}`),
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "missing")
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})

	t.Run("bad gateway on upstream 500 invalid json", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch article") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("bad gateway on network error", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, func(h *ArticleHandler) {
			h.outlineURL = "http://127.0.0.1:0"
			h.httpClient = &http.Client{}
		})
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
	})

	t.Run("bad gateway on parse error", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": rawRoute(`{"ok":true,"data":"not-an-object"}`),
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to parse article") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("not found when doc id empty", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": rawRoute(`{"ok":true,"data":{"id":""}}`),
		})
		h := newHTTPTestHandler(t, mock)
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})

	t.Run("hidden documents return 404", func(t *testing.T) {
		now := created
		tests := []struct {
			name string
			doc  OutlineDocument
		}{
			{
				name: "archived",
				doc: OutlineDocument{
					ID: "a1", Title: "Archived", PublishedAt: &pub,
					ArchivedAt: &now, CollectionID: "c1",
				},
			},
			{
				name: "deleted",
				doc: OutlineDocument{
					ID: "a1", Title: "Deleted", PublishedAt: &pub,
					DeletedAt: &now, CollectionID: "c1",
				},
			},
			{
				name: "not published",
				doc: OutlineDocument{
					ID: "a1", Title: "Draft", PublishedAt: nil,
					CollectionID: "c1",
				},
			},
			{
				name: "draft tag",
				doc: OutlineDocument{
					ID: "a1", Title: "Draft tag", PublishedAt: &pub,
					Tags: []string{"draft"}, CollectionID: "c1",
				},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				mock := newOutlineMock(t, map[string]http.HandlerFunc{
					"/api/documents.info": infoRoute(tt.doc),
				})
				h := newHTTPTestHandler(t, mock)
				w := doGetArticle(t, h, "a1")
				if w.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404, body=%s", w.Code, w.Body.String())
				}
			})
		}
	})

	t.Run("forbidden collection returns 404", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Secret"}),
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "a1", Title: "Secret doc", PublishedAt: &pub,
				CollectionID: "c1", Text: "x",
			}),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404, body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("verify error returns 500 when allowlist enforced", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "a1", Title: "Doc", PublishedAt: &pub,
				CollectionID: "c1", Text: "x",
			}),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500, body=%s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "Failed to verify article") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("cache hit serves cached content when outline unavailable", func(t *testing.T) {
		// Re-validation делает documents.info; маршрута нет → 404 → ошибка.
		// Тогда закэшированная копия отдаётся для резильентности, а не 502.
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("article_cached", Article{ID: "cached", Title: "From Cache", Excerpt: "e"})
		w := doGetArticle(t, h, "cached")
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (cached served when outline unavailable)", w.Code)
		}
		var art Article
		if err := json.Unmarshal(w.Body.Bytes(), &art); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if art.Title != "From Cache" {
			t.Errorf("Title = %q, want From Cache", art.Title)
		}
	})
}

// TestGetArticle_HitRevalidationThrottled проверяет, что повторный cache-hit
// в пределах окна ревалидации не ходит в Outline: доступ уже проверен, а
// documents.info не должен вызываться на каждый запрос статьи.
func TestGetArticle_HitRevalidationThrottled(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": infoRoute(OutlineDocument{
			ID: "a1", Title: "Hello", Text: "Body", PublishedAt: &pub, CollectionID: "c1",
		}),
	})
	h := newHTTPTestHandler(t, mock)

	for i := 0; i < 3; i++ {
		if w := doGetArticle(t, h, "a1"); w.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, w.Code)
		}
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Errorf("documents.info calls = %d, want 1 (hits within revalidation window must not call Outline)", got)
	}
}

// TestGetArticle_HitRevalidationSingleflightAndBackoff проверяет, что при
// истёкшем окне ревалидации параллельные cache-hit'ы сворачиваются в один
// поход в Outline, а ошибка Outline не приводит к повторным походам на каждый
// запрос — кэшированная копия отдаётся, ретрай откладывается на окно.
func TestGetArticle_HitRevalidationSingleflightAndBackoff(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	var mu sync.Mutex
	fail := false
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			shouldFail := fail
			mu.Unlock()
			if shouldFail {
				time.Sleep(50 * time.Millisecond)
				http.Error(w, "outline down", http.StatusInternalServerError)
				return
			}
			okData(w, OutlineDocument{
				ID: "a1", Title: "Hello", Text: "Body", PublishedAt: &pub, CollectionID: "c1",
			})
		},
	})
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }

	if w := doGetArticle(t, h, "a1"); w.Code != http.StatusOK {
		t.Fatalf("warmup status = %d, want 200", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 1 {
		t.Fatalf("warmup documents.info calls = %d, want 1", got)
	}

	now = now.Add(articleRevalidateInterval + time.Second)
	mu.Lock()
	fail = true
	mu.Unlock()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/articles/:id", h.GetArticle)

	const n = 10
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan int, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodGet, "/articles/a1", nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			errs <- w.Code
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for code := range errs {
		if code != http.StatusOK {
			t.Errorf("status = %d, want 200 (cached copy when outline fails)", code)
		}
	}
	if got := mock.count("/api/documents.info"); got != 2 {
		t.Errorf("documents.info calls = %d, want 2 (1 warmup + 1 coalesced revalidation)", got)
	}

	// Следующий cache-hit в пределах окна не должен снова идти в Outline.
	if w := doGetArticle(t, h, "a1"); w.Code != http.StatusOK {
		t.Fatalf("after failed revalidation status = %d, want 200", w.Code)
	}
	if got := mock.count("/api/documents.info"); got != 2 {
		t.Errorf("documents.info calls = %d, want 2 (backoff after failed revalidation)", got)
	}
}

// TestGetArticle_HitRevalidationEvictsUnservable проверяет, что при
// ревалидации cache-hit скрытая (archived/draft) или удалённая (404 not_found)
// статья возвращает 404, а её fresh- и stale-копии вытесняются, чтобы при
// последующей недоступности Outline статья не «восстала» из stale.
func TestGetArticle_HitRevalidationEvictsUnservable(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	archived := "2025-03-01T00:00:00Z"

	type mode int
	const (
		modeServable mode = iota
		modeArchived
		modeNotFound
		modeDown
	)

	var mu sync.Mutex
	current := modeServable
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			m := current
			mu.Unlock()
			switch m {
			case modeArchived:
				okData(w, OutlineDocument{
					ID: "a1", Title: "Hello", Text: "Body",
					PublishedAt: &pub, ArchivedAt: &archived, CollectionID: "c1",
				})
			case modeNotFound:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			case modeDown:
				http.Error(w, "outline down", http.StatusInternalServerError)
			default:
				okData(w, OutlineDocument{
					ID: "a1", Title: "Hello", Text: "Body",
					PublishedAt: &pub, CollectionID: "c1",
				})
			}
		},
	})
	setMode := func(m mode) {
		mu.Lock()
		current = m
		mu.Unlock()
	}
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }

	assertEvicted := func(t *testing.T) {
		t.Helper()
		if _, found := h.cache.Get("article_a1"); found {
			t.Error("fresh article cache should be evicted for unservable article")
		}
		if _, found := h.cache.GetStale("article_a1"); found {
			t.Error("stale article cache should be evicted for unservable article")
		}
	}

	t.Run("hidden article", func(t *testing.T) {
		setMode(modeServable)
		if w := doGetArticle(t, h, "a1"); w.Code != http.StatusOK {
			t.Fatalf("warmup status = %d, want 200", w.Code)
		}
		now = now.Add(articleRevalidateInterval + time.Second)
		setMode(modeArchived)
		if w := doGetArticle(t, h, "a1"); w.Code != http.StatusNotFound {
			t.Fatalf("hidden after revalidation status = %d, want 404", w.Code)
		}
		assertEvicted(t)

		setMode(modeDown)
		if w := doGetArticle(t, h, "a1"); w.Code == http.StatusOK {
			t.Fatalf("status = %d, want non-200; evicted stale must not resurrect hidden article", w.Code)
		}
	})

	t.Run("deleted article", func(t *testing.T) {
		setMode(modeServable)
		if w := doGetArticle(t, h, "a1"); w.Code != http.StatusOK {
			t.Fatalf("warmup status = %d, want 200", w.Code)
		}
		now = now.Add(articleRevalidateInterval + time.Second)
		setMode(modeNotFound)
		if w := doGetArticle(t, h, "a1"); w.Code != http.StatusNotFound {
			t.Fatalf("deleted after revalidation status = %d, want 404 (not cached 200)", w.Code)
		}
		assertEvicted(t)

		setMode(modeDown)
		if w := doGetArticle(t, h, "a1"); w.Code == http.StatusOK {
			t.Fatalf("status = %d, want non-200; evicted stale must not resurrect deleted article", w.Code)
		}
	})
}

// TestGetArticle_MissNotFoundEvictsStale проверяет, что при промахе кэша
// (например, после истечения TTL) скрытая статья, вернувшая ErrOutlineNotFound,
// также вытесняет stale-копию: иначе следующий запрос при недоступном Outline
// отдаст скрытую статью из stale с 200.
func TestGetArticle_MissNotFoundEvictsStale(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	archived := "2025-03-01T00:00:00Z"

	var mu sync.Mutex
	hidden := false
	down := false
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			isHidden, isDown := hidden, down
			mu.Unlock()
			if isDown {
				http.Error(w, "outline down", http.StatusInternalServerError)
				return
			}
			doc := OutlineDocument{
				ID: "a1", Title: "Hello", Text: "Body",
				PublishedAt: &pub, CollectionID: "c1",
			}
			if isHidden {
				doc.ArchivedAt = &archived
			}
			okData(w, doc)
		},
	})
	h := newHTTPTestHandler(t, mock)

	if w := doGetArticle(t, h, "a1"); w.Code != http.StatusOK {
		t.Fatalf("warmup status = %d, want 200", w.Code)
	}
	h.cache.Flush() // fresh истёк, stale остался

	mu.Lock()
	hidden = true
	mu.Unlock()
	if w := doGetArticle(t, h, "a1"); w.Code != http.StatusNotFound {
		t.Fatalf("hidden on cache miss status = %d, want 404", w.Code)
	}
	if _, found := h.cache.GetStale("article_a1"); found {
		t.Error("stale article cache should be evicted on not-found miss")
	}

	mu.Lock()
	hidden = false
	down = true
	mu.Unlock()
	if w := doGetArticle(t, h, "a1"); w.Code == http.StatusOK {
		t.Fatalf("status = %d, want non-200; stale must not resurrect hidden article", w.Code)
	}
}

func TestGetArticle_StaleFallback(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"

	// failMode переключает поведение маршрута documents.info после первого
	// успешного запроса, который наполняет кэш и stale-копию.
	type failMode int
	const (
		failNone failMode = iota
		fail500
		fail404
	)

	var mode failMode
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			switch mode {
			case fail500:
				http.Error(w, "upstream failure", http.StatusInternalServerError)
			case fail404:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			default:
				okData(w, OutlineDocument{
					ID:           "a1",
					Title:        "Hello",
					Text:         "Body text",
					PublishedAt:  &pub,
					CollectionID: "c1",
				})
			}
		},
	})
	h := newHTTPTestHandler(t, mock)

	// Первый запрос успешен и наполняет кэш и stale-копию.
	w := doGetArticle(t, h, "a1")
	if w.Code != http.StatusOK {
		t.Fatalf("warmup status = %d, want 200", w.Code)
	}

	t.Run("500 from outline serves stale article", func(t *testing.T) {
		h.cache.Flush() // имитируем истечение TTL / рестарт
		mode = fail500
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (stale fallback), body=%s", w.Code, w.Body.String())
		}
		var art Article
		if err := json.Unmarshal(w.Body.Bytes(), &art); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if art.ID != "a1" || art.Title != "Hello" {
			t.Errorf("unexpected stale article: %+v", art)
		}
	})

	t.Run("404 from outline is not masked by stale", func(t *testing.T) {
		h.cache.Flush()
		mode = fail404
		w := doGetArticle(t, h, "a1")
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404 (stale must not mask a real 404), body=%s", w.Code, w.Body.String())
		}
		if _, found := h.cache.GetStale("article_a1"); found {
			t.Error("stale article cache should be evicted on 404 from outline")
		}
	})
}

// TestGetArticle_StaleEvictionOnFlushContent воспроизводит регрессию: статья
// показана, затем в Outline её скрывают/ставят в draft и вебхук сбрасывает
// контент (FlushContent). Если stale-копия переживает сброс, а Outline в этот
// момент недоступен (500), GetArticle «восстаёт» из stale и отдаёт скрытую
// статью с 200. После фикса stale удаляется при FlushContent → не 200.
func TestGetArticle_StaleEvictionOnFlushContent(t *testing.T) {
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/documents.info": errorRoute(http.StatusInternalServerError),
	})
	h := newHTTPTestHandler(t, mock)
	h.cache.Set("article_a1", Article{ID: "a1", Title: "Hello"})
	h.cache.SetStale("article_a1", Article{ID: "a1", Title: "Hello"})

	h.cache.FlushContent() // вебхук: контент изменился (статью скрыли/в draft)

	w := doGetArticle(t, h, "a1") // Outline недоступен, fresh-данных нет
	if w.Code == http.StatusOK {
		t.Fatalf("status = %d, want non-200; stale must not resurrect hidden article; body=%s", w.Code, w.Body.String())
	}
}

// TestGetArticle_HiddenInvalidationLifecycle воспроизводит баг: опубликованная
// статья показывается на сайте, затем в Outline её скрывают (archive/draft).
// Если вебхук не сработал (секрет не настроен / вебхук не создан / доставка
// упала), кэш статьи не сбрасывается и GetArticle на cache-hit отдаёт скрытую
// статью с 200 в течение всего TTL. Ожидаемое поведение: скрытая статья → 404,
// независимо от того, сработал вебхук или нет.
func TestGetArticle_HiddenInvalidationLifecycle(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	archived := "2025-03-01T00:00:00Z"

	var mu sync.Mutex
	doc := OutlineDocument{
		ID:           "art-1",
		Title:        "Public article",
		Text:         "body text",
		CollectionID: "coll-1",
		PublishedAt:  &pub,
	}
	setArchived := func(archivedAt *string) {
		mu.Lock()
		doc.ArchivedAt = archivedAt
		mu.Unlock()
	}

	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			d := doc
			mu.Unlock()
			okData(w, d)
		},
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "coll-1", Name: "Blog"}),
	})
	h := newHTTPTestHandler(t, mock)
	now := time.Now()
	h.now = func() time.Time { return now }

	t.Run("published article is served", func(t *testing.T) {
		if w := doGetArticle(t, h, "art-1"); w.Code != http.StatusOK {
			t.Fatalf("published: got %d, want 200; body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("hidden article returns 404 after webhook flush", func(t *testing.T) {
		setArchived(&archived)
		h.cache.FlushContent() // имитация вебхука Outline
		if w := doGetArticle(t, h, "art-1"); w.Code != http.StatusNotFound {
			t.Fatalf("hidden after flush: got %d, want 404; body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("hidden article returns 404 even without webhook flush", func(t *testing.T) {
		// Вернуть в публичный доступ и прогреть кэш заново. Скрытая статья
		// была помечена negative-cache; в проде повторная публикация приходит
		// вебхуком, который сбрасывает это состояние через ForgetArticleState.
		setArchived(nil)
		h.ForgetArticleState("art-1")
		if w := doGetArticle(t, h, "art-1"); w.Code != http.StatusOK {
			t.Fatalf("republished: got %d, want 200; body=%s", w.Code, w.Body.String())
		}
		// Скрыть снова БЕЗ сброса кэша — вебхук не сработал. Ревалидация
		// троттлится, поэтому спустя окно ревалидации скрытая статья → 404.
		now = now.Add(articleRevalidateInterval + time.Second)
		setArchived(&archived)
		if w := doGetArticle(t, h, "art-1"); w.Code != http.StatusNotFound {
			t.Fatalf("hidden without flush: got %d, want 404 (stale cache served hidden article); body=%s", w.Code, w.Body.String())
		}
	})
}

// TestGetArticle_Singleflight проверяет, что параллельные запросы одной
// статьи на холодном кэше делают один вызов documents.info, а не N.
func TestGetArticle_Singleflight(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			okData(w, OutlineDocument{
				ID: "a1", Title: "Hello", Text: "body",
				PublishedAt: &pub, CollectionID: "c1",
			})
		},
	})
	h := newHTTPTestHandler(t, mock)

	// Общий engine (gin безопасен для конкурентного ServeHTTP); SetMode
	// вызываем один раз до горутин, чтобы не было гонки на глобальной переменной.
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/articles/:id", h.GetArticle)

	const n = 10
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodGet, "/articles/a1", nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
		}()
	}
	close(start)
	wg.Wait()

	if got := mock.count("/api/documents.info"); got != 1 {
		t.Errorf("documents.info calls = %d, want 1 (singleflight should coalesce)", got)
	}
}

func TestCanServeDocument(t *testing.T) {
	pub := "2025-01-01T00:00:00Z"
	blogColl := map[string]OutlineCollection{
		"c1": {ID: "c1", Name: "Blog"},
	}

	tests := []struct {
		name         string
		doc          OutlineDocument
		mutate       func(*ArticleHandler)
		seedColls    map[string]OutlineCollection
		collsError   bool
		wantAllowed  bool
		wantCollName string
		wantErr      bool
	}{
		{
			name: "hidden document",
			doc:  OutlineDocument{ID: "d1", PublishedAt: nil, CollectionID: "c1"},
			mutate: func(h *ArticleHandler) {
				h.allowAllCollections = true
			},
			wantAllowed: false,
		},
		{
			name: "api error with allowAll fallback",
			doc:  OutlineDocument{ID: "d1", PublishedAt: &pub, CollectionID: "c1"},
			mutate: func(h *ArticleHandler) {
				h.allowAllCollections = true
			},
			collsError:  true,
			wantAllowed: true,
		},
		{
			name: "api error without allowAll",
			doc:  OutlineDocument{ID: "d1", PublishedAt: &pub, CollectionID: "c1"},
			mutate: func(h *ArticleHandler) {
				h.allowAllCollections = false
				h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
			},
			collsError:  true,
			wantAllowed: false,
			wantErr:     true,
		},
		{
			name:         "missing collection with allowAll",
			doc:          OutlineDocument{ID: "d1", PublishedAt: &pub, CollectionID: "unknown"},
			mutate:       func(h *ArticleHandler) { h.allowAllCollections = true },
			seedColls:    blogColl,
			wantAllowed:  true,
			wantCollName: "",
		},
		{
			name: "missing collection without allowAll",
			doc:  OutlineDocument{ID: "d1", PublishedAt: &pub, CollectionID: "unknown"},
			mutate: func(h *ArticleHandler) {
				h.allowAllCollections = false
				h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
			},
			seedColls:   blogColl,
			wantAllowed: false,
		},
		{
			name: "forbidden collection",
			doc:  OutlineDocument{ID: "d1", PublishedAt: &pub, CollectionID: "c1"},
			mutate: func(h *ArticleHandler) {
				h.allowAllCollections = false
				h.allowedCollectionsMap = map[string]struct{}{"secret": {}}
			},
			seedColls:   blogColl,
			wantAllowed: false,
		},
		{
			name:         "allowed collection",
			doc:          OutlineDocument{ID: "d1", PublishedAt: &pub, CollectionID: "c1"},
			mutate:       func(h *ArticleHandler) { h.allowAllCollections = true },
			seedColls:    blogColl,
			wantAllowed:  true,
			wantCollName: "Blog",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mock *outlineMock
			if tt.collsError {
				mock = newOutlineMock(t, map[string]http.HandlerFunc{
					"/api/collections.list": errorRoute(http.StatusInternalServerError),
				})
			} else {
				mock = newOutlineMock(t, map[string]http.HandlerFunc{})
			}
			h := newHTTPTestHandler(t, mock, tt.mutate)
			if tt.seedColls != nil {
				h.cache.Set("collections_map_raw", tt.seedColls)
			}

			allowed, collName, err := h.canServeDocument(tt.doc)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if allowed != tt.wantAllowed {
				t.Errorf("allowed = %v, want %v", allowed, tt.wantAllowed)
			}
			if collName != tt.wantCollName {
				t.Errorf("collName = %q, want %q", collName, tt.wantCollName)
			}
		})
	}
}

func TestListCollections(t *testing.T) {
	t.Run("filters allowed collections", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c1", Name: "Blog"},
				OutlineCollection{ID: "c2", Name: "Secret"},
			),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/collections", h.ListCollections)
		}, http.MethodGet, "/api/collections", nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []OutlineCollection
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 1 || got[0].ID != "c1" {
			t.Errorf("got = %+v, want only c1", got)
		}
	})

	t.Run("sorts collections by name", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c3", Name: "Zeta"},
				OutlineCollection{ID: "c1", Name: "Alpha"},
				OutlineCollection{ID: "c2", Name: "Middle"},
			),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/collections", h.ListCollections)
		}, http.MethodGet, "/api/collections", nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []OutlineCollection
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		want := []string{"Alpha", "Middle", "Zeta"}
		if len(got) != len(want) {
			t.Fatalf("len = %d, want %d: %+v", len(got), len(want), got)
		}
		for i, name := range want {
			if got[i].Name != name {
				t.Errorf("got[%d].Name = %q, want %q", i, got[i].Name, name)
			}
		}
	})

	t.Run("api error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/collections", h.ListCollections)
		}, http.MethodGet, "/api/collections", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch collections") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("collections_list", []OutlineCollection{{ID: "cached", Name: "Cached"}})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/collections", h.ListCollections)
		}, http.MethodGet, "/api/collections", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []OutlineCollection
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 1 || got[0].ID != "cached" {
			t.Errorf("got = %+v, want cached", got)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})
}

func TestListArticles(t *testing.T) {
	pub := "2025-01-01T00:00:00Z"

	t.Run("tree filters hidden and forbidden and strips content", func(t *testing.T) {
		parentID := "parent"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c1", Name: "Blog"},
				OutlineCollection{ID: "c2", Name: "Secret"},
			),
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "parent", Title: "Parent", CollectionID: "c1", PublishedAt: &pub, Text: "Parent body"},
				OutlineDocument{ID: "child", Title: "Child", CollectionID: "c1", PublishedAt: &pub, ParentDocumentID: &parentID, Text: "Child body"},
				OutlineDocument{ID: "draft", Title: "Draft", CollectionID: "c1", PublishedAt: nil, Text: "Draft body"},
				OutlineDocument{ID: "secret", Title: "Secret doc", CollectionID: "c2", PublishedAt: &pub, Text: "Secret body"},
			),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles", h.ListArticles)
		}, http.MethodGet, "/api/articles", nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		var got []Article
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 1 || got[0].ID != "parent" {
			t.Fatalf("got roots = %+v, want only parent", got)
		}
		if got[0].Content != "" {
			t.Errorf("root Content = %q, want empty", got[0].Content)
		}
		if len(got[0].Children) != 1 || got[0].Children[0].ID != "child" {
			t.Fatalf("children = %+v, want child", got[0].Children)
		}
		if got[0].Children[0].Content != "" {
			t.Errorf("child Content = %q, want empty", got[0].Children[0].Content)
		}
		if got[0].Children[0].Level != 1 {
			t.Errorf("child Level = %d, want 1", got[0].Children[0].Level)
		}
	})

	t.Run("collections error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles", h.ListArticles)
		}, http.MethodGet, "/api/articles", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch collections") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("docs error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list":   errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles", h.ListArticles)
		}, http.MethodGet, "/api/articles", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch articles") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("articles_list", []Article{{ID: "cached"}})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles", h.ListArticles)
		}, http.MethodGet, "/api/articles", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []Article
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 1 || got[0].ID != "cached" {
			t.Errorf("got = %+v, want cached", got)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})
}

func TestListArticlesStructured(t *testing.T) {
	pub := "2025-01-01T00:00:00Z"

	t.Run("groups by collection and counts articles", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c1", Name: "Blog", Color: "#fff", Icon: "book"},
				OutlineCollection{ID: "c2", Name: "Secret"},
			),
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "d1", Title: "One", CollectionID: "c1", PublishedAt: &pub, Text: "one"},
				OutlineDocument{ID: "d2", Title: "Two", CollectionID: "c1", PublishedAt: &pub, Text: "two"},
				OutlineDocument{ID: "d3", Title: "Hidden coll", CollectionID: "c2", PublishedAt: &pub, Text: "three"},
			),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.allowAllCollections = false
			h.allowedCollectionsMap = map[string]struct{}{"blog": {}}
		})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/structured", h.ListArticlesStructured)
		}, http.MethodGet, "/api/articles/structured", nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		var got []CollectionWithArticles
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("len = %d, want 1: %+v", len(got), got)
		}
		coll := got[0]
		if coll.ID != "c1" || coll.Name != "Blog" || coll.Color != "#fff" || coll.Icon != "book" {
			t.Errorf("collection = %+v", coll)
		}
		if coll.ArticleCount != 2 {
			t.Errorf("ArticleCount = %d, want 2", coll.ArticleCount)
		}
		if len(coll.Articles) != 2 {
			t.Fatalf("Articles len = %d, want 2", len(coll.Articles))
		}
		for _, a := range coll.Articles {
			if a.Content != "" {
				t.Errorf("article %s content not stripped: %q", a.ID, a.Content)
			}
		}
	})

	t.Run("sorts collections by name", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(
				OutlineCollection{ID: "c3", Name: "Zeta"},
				OutlineCollection{ID: "c1", Name: "Alpha"},
			),
			"/api/documents.list": docsRoute(),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/structured", h.ListArticlesStructured)
		}, http.MethodGet, "/api/articles/structured", nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		var got []CollectionWithArticles
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		want := []string{"Alpha", "Zeta"}
		if len(got) != len(want) {
			t.Fatalf("len = %d, want %d: %+v", len(got), len(want), got)
		}
		for i, name := range want {
			if got[i].Name != name {
				t.Errorf("got[%d].Name = %q, want %q", i, got[i].Name, name)
			}
		}
	})

	t.Run("collections error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/structured", h.ListArticlesStructured)
		}, http.MethodGet, "/api/articles/structured", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch collections") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("docs error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list":   errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/structured", h.ListArticlesStructured)
		}, http.MethodGet, "/api/articles/structured", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch articles") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("articles_structured", []CollectionWithArticles{{ID: "cached", Name: "Cached"}})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/structured", h.ListArticlesStructured)
		}, http.MethodGet, "/api/articles/structured", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []CollectionWithArticles
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 1 || got[0].ID != "cached" {
			t.Errorf("got = %+v, want cached", got)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})
}

func TestSearchArticles(t *testing.T) {
	seedArticles := func(h *ArticleHandler) {
		h.cache.Set("public_articles_processed", []Article{
			{ID: "1", Title: "Go Guide", Content: "about go", CreatedAt: "2025-01-01T00:00:00Z", Tags: []string{"go"}},
			{ID: "2", Title: "Vue Guide", Content: "go in content", CreatedAt: "2025-01-03T00:00:00Z", Tags: []string{"vue"}},
			{ID: "3", Title: "Go Advanced", Content: "x", CreatedAt: "2025-01-02T00:00:00Z"},
		})
	}

	t.Run("empty query returns empty array", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/search", h.SearchArticles)
		}, http.MethodGet, "/api/articles/search", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("body = %q, want []", w.Body.String())
		}
	})

	t.Run("no matches returns empty array", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/search", h.SearchArticles)
		}, http.MethodGet, "/api/articles/search?q=zzz-no-match", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("body = %q, want [] (not null)", w.Body.String())
		}
	})

	t.Run("matches sorted title first then createdAt desc", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/search", h.SearchArticles)
		}, http.MethodGet, "/api/articles/search?q=go", nil)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []Article
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("len = %d, want 3: %+v", len(got), got)
		}
		gotIDs := []string{got[0].ID, got[1].ID, got[2].ID}
		if strings.Join(gotIDs, ",") != "3,1,2" {
			t.Errorf("order = %v, want [3 1 2]", gotIDs)
		}
		for _, a := range got {
			if a.Content != "" {
				t.Errorf("article %s content not cleared: %q", a.ID, a.Content)
			}
		}
		if !strings.Contains(strings.Join(got[0].Tags, ","), "title-match") {
			t.Errorf("article 3 tags = %v, want title-match", got[0].Tags)
		}
		if !strings.Contains(strings.Join(got[1].Tags, ","), "title-match") {
			t.Errorf("article 1 tags = %v, want title-match", got[1].Tags)
		}
		if strings.Contains(strings.Join(got[2].Tags, ","), "title-match") {
			t.Errorf("article 2 tags = %v, should not have title-match", got[2].Tags)
		}
	})

	t.Run("query too long returns 400", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil)
		longQuery := strings.Repeat("a", maxSearchQueryLen+1)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/search", h.SearchArticles)
		}, http.MethodGet, "/api/articles/search?q="+longQuery, nil)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("query limit counts runes, not bytes", func(t *testing.T) {
		tests := []struct {
			name  string
			query string
			want  int
		}{
			{"cyrillic within limit", strings.Repeat("я", maxSearchQueryLen), http.StatusOK},
			{"cyrillic over limit", strings.Repeat("я", maxSearchQueryLen+1), http.StatusBadRequest},
			{"emoji within limit", strings.Repeat("😀", maxSearchQueryLen), http.StatusOK},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				h := newHTTPTestHandler(t, nil, seedArticles)
				target := "/api/articles/search?" + url.Values{"q": {tc.query}}.Encode()
				w := performRequest(t, func(r *gin.Engine) {
					r.GET("/api/articles/search", h.SearchArticles)
				}, http.MethodGet, target, nil)
				if w.Code != tc.want {
					t.Fatalf("status = %d, want %d", w.Code, tc.want)
				}
			})
		}
	})

	t.Run("results capped at maxSearchResults", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, func(h *ArticleHandler) {
			articles := make([]Article, maxSearchResults+10)
			for i := range articles {
				articles[i] = Article{
					ID:        fmt.Sprintf("a%d", i),
					Title:     "Go",
					Content:   "go",
					CreatedAt: "2025-01-01T00:00:00Z",
				}
			}
			h.cache.Set("public_articles_processed", articles)
		})
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/search", h.SearchArticles)
		}, http.MethodGet, "/api/articles/search?q=go", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var got []Article
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(got) != maxSearchResults {
			t.Errorf("len = %d, want %d", len(got), maxSearchResults)
		}
	})

	t.Run("api error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/search", h.SearchArticles)
		}, http.MethodGet, "/api/articles/search?q=go", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch articles") {
			t.Errorf("body = %s", w.Body.String())
		}
	})
}

func TestGetArticlesFeed(t *testing.T) {
	seedFeedArticles := func(h *ArticleHandler) {
		h.cache.Set("public_articles_processed", []Article{
			{ID: "1", Title: "One", CollectionID: "c1", Content: "body 1", CreatedAt: "2025-01-01T00:00:00Z"},
			{ID: "2", Title: "Two", CollectionID: "c1", Content: "body 2", CreatedAt: "2025-01-02T00:00:00Z"},
			{ID: "3", Title: "Three", CollectionID: "c1", Content: "body 3", CreatedAt: "2025-01-03T00:00:00Z"},
			{ID: "4", Title: "Four", CollectionID: "c2", Content: "body 4", CreatedAt: "2025-01-04T00:00:00Z"},
			{ID: "5", Title: "Five", CollectionID: "c2", Content: "body 5", CreatedAt: "2025-01-05T00:00:00Z"},
		})
	}

	feedIDs := func(articles []Article) string {
		ids := make([]string, len(articles))
		for i, a := range articles {
			ids[i] = a.ID
		}
		return strings.Join(ids, ",")
	}

	t.Run("defaults", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedFeedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var resp FeedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 5 || resp.Page != 1 || resp.Limit != 10 {
			t.Errorf("meta = total:%d page:%d limit:%d, want 5/1/10", resp.Total, resp.Page, resp.Limit)
		}
		if len(resp.Articles) != 5 {
			t.Fatalf("articles len = %d, want 5", len(resp.Articles))
		}
		if feedIDs(resp.Articles) != "1,2,3,4,5" {
			t.Errorf("ids = %s", feedIDs(resp.Articles))
		}
		for _, a := range resp.Articles {
			if a.Content != "" {
				t.Errorf("article %s content not cleared", a.ID)
			}
		}
	})

	t.Run("pagination", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedFeedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed?page=2&limit=2", nil)
		var resp FeedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 5 || resp.Page != 2 || resp.Limit != 2 {
			t.Errorf("meta = total:%d page:%d limit:%d", resp.Total, resp.Page, resp.Limit)
		}
		if feedIDs(resp.Articles) != "3,4" {
			t.Errorf("ids = %s, want 3,4", feedIDs(resp.Articles))
		}
	})

	t.Run("invalid limits and pages fall back to defaults", func(t *testing.T) {
		tests := []struct {
			name      string
			query     string
			wantPage  int
			wantLimit int
		}{
			{"limit zero", "?limit=0", 1, 10},
			{"limit over max", "?limit=101", 1, 10},
			{"limit non numeric", "?limit=abc", 1, 10},
			{"page zero", "?page=0", 1, 10},
			{"page negative", "?page=-3", 1, 10},
			{"page non numeric", "?page=abc", 1, 10},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				h := newHTTPTestHandler(t, nil, seedFeedArticles)
				w := performRequest(t, func(r *gin.Engine) {
					r.GET("/api/articles/feed", h.GetArticlesFeed)
				}, http.MethodGet, "/api/articles/feed"+tt.query, nil)
				var resp FeedResponse
				if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
				if resp.Page != tt.wantPage || resp.Limit != tt.wantLimit {
					t.Errorf("page/limit = %d/%d, want %d/%d", resp.Page, resp.Limit, tt.wantPage, tt.wantLimit)
				}
			})
		}
	})

	t.Run("collection filter", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedFeedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed?collection=c2", nil)
		var resp FeedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 2 || feedIDs(resp.Articles) != "4,5" {
			t.Errorf("total=%d ids=%s, want 2 and 4,5", resp.Total, feedIDs(resp.Articles))
		}
	})

	t.Run("collection filter with no matches returns empty array", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedFeedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed?collection=nonexistent", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(w.Body.String(), `"articles":[]`) {
			t.Errorf("body = %s, want articles:[] (not null)", w.Body.String())
		}
		var resp FeedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 0 || len(resp.Articles) != 0 {
			t.Errorf("total=%d len=%d, want 0/0", resp.Total, len(resp.Articles))
		}
	})

	t.Run("page past end clamps to empty", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedFeedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed?page=99&limit=10", nil)
		var resp FeedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 5 || resp.Page != 99 || len(resp.Articles) != 0 {
			t.Errorf("got total=%d page=%d len=%d", resp.Total, resp.Page, len(resp.Articles))
		}
	})

	t.Run("page overflow does not panic", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedFeedArticles)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed?page=9223372036854775807&limit=100", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		var resp FeedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if resp.Total != 5 || resp.Page != 9223372036854775807 || len(resp.Articles) != 0 {
			t.Errorf("got total=%d page=%d len=%d", resp.Total, resp.Page, len(resp.Articles))
		}
	})

	t.Run("api error returns 500", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		w := performRequest(t, func(r *gin.Engine) {
			r.GET("/api/articles/feed", h.GetArticlesFeed)
		}, http.MethodGet, "/api/articles/feed", nil)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch articles") {
			t.Errorf("body = %s", w.Body.String())
		}
	})
}

func TestFetchAllOutlineListPagination(t *testing.T) {
	docs := make([]OutlineDocument, 250)
	for i := range docs {
		docs[i] = OutlineDocument{
			ID:           fmt.Sprintf("doc-%d", i),
			Title:        fmt.Sprintf("Doc %d", i),
			CollectionID: "c1",
			Text:         "content",
		}
	}

	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
		"/api/documents.list":   paginatedDocsRoute(docs),
	})
	h := newHTTPTestHandler(t, mock)

	got, err := h.fetchAllDocs()
	if err != nil {
		t.Fatalf("fetchAllDocs: %v", err)
	}
	if len(got) != 250 {
		t.Fatalf("docs len = %d, want 250", len(got))
	}
	if calls := mock.count("/api/documents.list"); calls != 3 {
		t.Errorf("documents.list calls = %d, want 3 (100+100+50)", calls)
	}
	if got[0].ID != "doc-0" || got[249].ID != "doc-249" {
		t.Errorf("first/last ids = %s/%s, want doc-0/doc-249", got[0].ID, got[249].ID)
	}
}

func TestMapToArticle(t *testing.T) {
	created := "2025-01-01T00:00:00Z"
	pub := "2025-02-01T00:00:00Z"

	tests := []struct {
		name            string
		doc             OutlineDocument
		collName        string
		level           int
		wantContent     string
		wantExcerpt     string
		wantPublishedAt string
		wantDraft       bool
		wantTags        []string
	}{
		{
			name: "prefers text over content",
			doc: OutlineDocument{
				ID: "1", Title: "T", Text: "Hello text", Content: "Ignored",
				CreatedAt: created, PublishedAt: &pub, Tags: []string{"go"},
				CollectionID: "c1",
			},
			collName:        "Blog",
			level:           2,
			wantContent:     "Hello text",
			wantExcerpt:     "Hello text",
			wantPublishedAt: pub,
			wantDraft:       false,
			wantTags:        []string{"go"},
		},
		{
			name: "falls back to content",
			doc: OutlineDocument{
				ID: "2", Title: "T", Text: "", Content: "From content",
				CreatedAt: created, PublishedAt: &pub, CollectionID: "c1",
			},
			collName:        "Blog",
			level:           0,
			wantContent:     "From content",
			wantExcerpt:     "From content",
			wantPublishedAt: pub,
			wantDraft:       false,
		},
		{
			name: "publishedAt nil falls back to createdAt and marks draft",
			doc: OutlineDocument{
				ID: "3", Title: "T", Text: "x",
				CreatedAt: created, PublishedAt: nil, CollectionID: "c1",
			},
			collName:        "Blog",
			level:           0,
			wantContent:     "x",
			wantExcerpt:     "x",
			wantPublishedAt: created,
			wantDraft:       true,
		},
		{
			name: "draft tag marks draft",
			doc: OutlineDocument{
				ID: "4", Title: "T", Text: "x",
				CreatedAt: created, PublishedAt: &pub, Tags: []string{"wip"},
				CollectionID: "c1",
			},
			collName:        "Blog",
			level:           0,
			wantContent:     "x",
			wantExcerpt:     "x",
			wantPublishedAt: pub,
			wantDraft:       true,
			wantTags:        []string{"wip"},
		},
	}

	h := &ArticleHandler{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			art := h.mapToArticle(tt.doc, tt.collName, tt.level)
			if art.ID != tt.doc.ID || art.Title != tt.doc.Title {
				t.Errorf("ID/Title = %q/%q", art.ID, art.Title)
			}
			if art.Content != tt.wantContent {
				t.Errorf("Content = %q, want %q", art.Content, tt.wantContent)
			}
			if art.Excerpt != tt.wantExcerpt {
				t.Errorf("Excerpt = %q, want %q", art.Excerpt, tt.wantExcerpt)
			}
			if art.PublishedAt != tt.wantPublishedAt {
				t.Errorf("PublishedAt = %q, want %q", art.PublishedAt, tt.wantPublishedAt)
			}
			if art.CreatedAt != created {
				t.Errorf("CreatedAt = %q, want %q", art.CreatedAt, created)
			}
			if art.CollectionName != tt.collName || art.CollectionID != tt.doc.CollectionID {
				t.Errorf("collection = %q/%q", art.CollectionName, art.CollectionID)
			}
			if art.Level != tt.level {
				t.Errorf("Level = %d, want %d", art.Level, tt.level)
			}
			if art.ReadTime < 1 {
				t.Errorf("ReadTime = %d, want >= 1", art.ReadTime)
			}
			if art.IsDraft != tt.wantDraft {
				t.Errorf("IsDraft = %v, want %v", art.IsDraft, tt.wantDraft)
			}
			if strings.Join(art.Tags, ",") != strings.Join(tt.wantTags, ",") {
				t.Errorf("Tags = %v, want %v", art.Tags, tt.wantTags)
			}
			if art.Children == nil || len(art.Children) != 0 {
				t.Errorf("Children = %v, want empty non-nil", art.Children)
			}
		})
	}
}

func TestFetchAllDocs(t *testing.T) {
	doc := OutlineDocument{ID: "d1", Title: "Doc"}

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("all_docs_raw", []OutlineDocument{doc})
		got, err := h.fetchAllDocs()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got[0].ID != "d1" {
			t.Errorf("got = %+v", got)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("missing cache fetches api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(doc),
		})
		h := newHTTPTestHandler(t, mock)
		got, err := h.fetchAllDocs()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got[0].ID != "d1" {
			t.Errorf("got = %+v", got)
		}
		if mock.count("/api/documents.list") != 1 {
			t.Errorf("calls = %d, want 1", mock.count("/api/documents.list"))
		}
	})

	t.Run("corrupted cache recomputes", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(doc),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("all_docs_raw", "corrupted")
		got, err := h.fetchAllDocs()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got[0].ID != "d1" {
			t.Errorf("got = %+v", got)
		}
		if mock.count("/api/documents.list") != 1 {
			t.Errorf("calls = %d, want 1", mock.count("/api/documents.list"))
		}
		cached, found := h.cache.Get("all_docs_raw")
		if !found {
			t.Fatal("expected cache to be repopulated")
		}
		if _, ok := cached.([]OutlineDocument); !ok {
			t.Errorf("cached type = %T, want []OutlineDocument", cached)
		}
	})

	t.Run("corrupted cache with api error returns error", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("all_docs_raw", "corrupted")
		if _, err := h.fetchAllDocs(); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestFetchCollectionsMap(t *testing.T) {
	coll := OutlineCollection{ID: "c1", Name: "Blog"}

	t.Run("cache hit skips api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("collections_map_raw", map[string]OutlineCollection{"c1": coll})
		got, err := h.fetchCollectionsMap()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got["c1"].Name != "Blog" {
			t.Errorf("got = %+v", got)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("missing cache fetches api", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(coll),
		})
		h := newHTTPTestHandler(t, mock)
		got, err := h.fetchCollectionsMap()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got["c1"].Name != "Blog" {
			t.Errorf("got = %+v", got)
		}
		if mock.count("/api/collections.list") != 1 {
			t.Errorf("calls = %d, want 1", mock.count("/api/collections.list"))
		}
	})

	t.Run("corrupted cache recomputes", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(coll),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("collections_map_raw", "corrupted")
		got, err := h.fetchCollectionsMap()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got["c1"].Name != "Blog" {
			t.Errorf("got = %+v", got)
		}
		if mock.count("/api/collections.list") != 1 {
			t.Errorf("calls = %d, want 1", mock.count("/api/collections.list"))
		}
		cached, found := h.cache.Get("collections_map_raw")
		if !found {
			t.Fatal("expected cache to be repopulated")
		}
		if _, ok := cached.(map[string]OutlineCollection); !ok {
			t.Errorf("cached type = %T", cached)
		}
	})

	t.Run("corrupted cache with api error returns error", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("collections_map_raw", "corrupted")
		if _, err := h.fetchCollectionsMap(); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestGetPublicArticlesCorruptedCache(t *testing.T) {
	pub := "2025-01-01T00:00:00Z"

	t.Run("recomputes on corrupted cache", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": collectionsRoute(OutlineCollection{ID: "c1", Name: "Blog"}),
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "d1", Title: "Doc", Text: "body",
				PublishedAt: &pub, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("public_articles_processed", "corrupted")
		got, err := h.getPublicArticles()
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(got) != 1 || got[0].ID != "d1" {
			t.Errorf("got = %+v", got)
		}
		if mock.count("/api/documents.list") != 1 || mock.count("/api/collections.list") != 1 {
			t.Errorf("calls collections=%d docs=%d, want 1/1",
				mock.count("/api/collections.list"), mock.count("/api/documents.list"))
		}
		cached, found := h.cache.Get("public_articles_processed")
		if !found {
			t.Fatal("expected cache to be repopulated")
		}
		if articles, ok := cached.([]Article); !ok || len(articles) != 1 {
			t.Errorf("cached = %T %v", cached, cached)
		}
	})

	t.Run("api error returns error", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		if _, err := h.getPublicArticles(); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestGetPublicArticle(t *testing.T) {
	seed := func(h *ArticleHandler) {
		h.cache.Set("public_articles_processed", []Article{
			{ID: "a", Title: "A"},
			{ID: "b", Title: "B"},
		})
	}

	t.Run("found", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seed)
		got, ok := h.GetPublicArticle("b")
		if !ok || got == nil {
			t.Fatal("expected article b")
		}
		if got.ID != "b" || got.Title != "B" {
			t.Errorf("got = %+v", got)
		}
	})

	t.Run("not found", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seed)
		got, ok := h.GetPublicArticle("missing")
		if ok || got != nil {
			t.Errorf("got = %+v, ok = %v", got, ok)
		}
	})

	t.Run("error returns not found", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		got, ok := h.GetPublicArticle("a")
		if ok || got != nil {
			t.Errorf("got = %+v, ok = %v, want nil/false", got, ok)
		}
	})
}

func TestCachedFetchStaleFallback(t *testing.T) {
	c := cache.New()
	var sf singleflight.Group
	c.SetStale("k", "value")
	got, err := cachedFetch(c, &sf, "k", func() (string, error) { return "", errors.New("source down") })
	if err != nil || got != "value" {
		t.Fatalf("got %q, err %v; want stale value, nil", got, err)
	}
}

func TestCachedFetchNotFoundSkipsStale(t *testing.T) {
	c := cache.New()
	var sf singleflight.Group
	c.SetStale("k", "value")
	_, err := cachedFetch(c, &sf, "k", func() (string, error) { return "", ErrOutlineNotFound })
	if !errors.Is(err, ErrOutlineNotFound) {
		t.Fatalf("err = %v, want ErrOutlineNotFound", err)
	}
	if _, found := c.GetStale("k"); found {
		t.Error("stale cache must be evicted on not-found so hidden content cannot resurrect")
	}
}

func TestFindPublicArticle(t *testing.T) {
	seed := func(h *ArticleHandler) {
		h.cache.Set("public_articles_processed", []Article{
			{ID: "a", Title: "A"},
		})
	}

	t.Run("found in list", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seed)
		got, err := h.FindPublicArticle("a")
		if err != nil || got == nil || got.ID != "a" {
			t.Fatalf("got %+v, err %v; want article a, nil", got, err)
		}
	})

	t.Run("not in list", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seed)
		got, err := h.FindPublicArticle("missing")
		if err != nil || got != nil {
			t.Fatalf("got %+v, err %v; want nil, nil", got, err)
		}
	})

	t.Run("source error", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/collections.list": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		got, err := h.FindPublicArticle("a")
		if err == nil || got != nil {
			t.Fatalf("got %+v, err %v; want nil, err", got, err)
		}
	})
}

func TestArticlePublicStatus(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	now := "2025-01-01T00:00:00Z"

	t.Run("servable document", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "a1", Title: "Hello", PublishedAt: &pub, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		ok, err := h.ArticlePublicStatus(context.Background(), "a1")
		if !ok || err != nil {
			t.Fatalf("ok = %v, err = %v; want true, nil", ok, err)
		}
	})

	t.Run("hidden document is not found", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "a1", Title: "Archived", PublishedAt: &pub, ArchivedAt: &now, CollectionID: "c1",
			}),
		})
		h := newHTTPTestHandler(t, mock)
		ok, err := h.ArticlePublicStatus(context.Background(), "a1")
		if ok || !errors.Is(err, ErrOutlineNotFound) {
			t.Fatalf("ok = %v, err = %v; want false, ErrOutlineNotFound", ok, err)
		}
	})

	t.Run("missing document is not found", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			},
		})
		h := newHTTPTestHandler(t, mock)
		ok, err := h.ArticlePublicStatus(context.Background(), "missing")
		if ok || !errors.Is(err, ErrOutlineNotFound) {
			t.Fatalf("ok = %v, err = %v; want false, ErrOutlineNotFound", ok, err)
		}
	})

	t.Run("source down returns error", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock)
		ok, err := h.ArticlePublicStatus(context.Background(), "a1")
		if ok || err == nil {
			t.Fatalf("ok = %v, err = %v; want false, err", ok, err)
		}
	})
}

func TestResolveArticlePage(t *testing.T) {
	pub := "2025-02-01T00:00:00Z"
	now := "2025-01-01T00:00:00Z"

	seedOther := func(h *ArticleHandler) {
		h.cache.Set("public_articles_processed", []Article{{ID: "other", Title: "O"}})
	}

	t.Run("in cached list serves without fresh check", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "a1", PublishedAt: &pub, CollectionID: "c1"}),
		})
		h := newHTTPTestHandler(t, mock, func(h *ArticleHandler) {
			h.cache.Set("public_articles_processed", []Article{{ID: "a1", Title: "A"}})
		})
		if !h.ResolveArticlePage(context.Background(), "a1") {
			t.Fatal("expected true")
		}
		if mock.count("/api/documents.info") != 0 {
			t.Errorf("documents.info calls = %d, want 0 (cached list hit)", mock.count("/api/documents.info"))
		}
	})

	t.Run("not in list but exists serves after fresh check", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "a1", PublishedAt: &pub, CollectionID: "c1"}),
		})
		h := newHTTPTestHandler(t, mock, seedOther)
		if !h.ResolveArticlePage(context.Background(), "a1") {
			t.Fatal("expected true")
		}
		if mock.count("/api/documents.info") != 1 {
			t.Errorf("documents.info calls = %d, want 1", mock.count("/api/documents.info"))
		}
	})

	t.Run("hidden document returns false", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "a1", PublishedAt: &pub, ArchivedAt: &now, CollectionID: "c1"}),
		})
		h := newHTTPTestHandler(t, mock, seedOther)
		if h.ResolveArticlePage(context.Background(), "a1") {
			t.Fatal("expected false for hidden document")
		}
	})

	t.Run("missing document returns false", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			},
		})
		h := newHTTPTestHandler(t, mock, seedOther)
		if h.ResolveArticlePage(context.Background(), "missing") {
			t.Fatal("expected false for missing document")
		}
	})

	t.Run("source down serves page gracefully", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newHTTPTestHandler(t, mock, seedOther)
		if !h.ResolveArticlePage(context.Background(), "a1") {
			t.Fatal("expected true (graceful degradation when source is down)")
		}
	})

	t.Run("invalid id format returns false without outline call", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "a1", PublishedAt: &pub, CollectionID: "c1"}),
		})
		h := newHTTPTestHandler(t, mock, seedOther)
		for _, id := range []string{
			"",
			"..",
			"../secret",
			"a/b",
			"bad id",
			strings.Repeat("a", 129),
		} {
			if h.ResolveArticlePage(context.Background(), id) {
				t.Errorf("ResolveArticlePage(%q) = true, want false", id)
			}
		}
		if got := mock.count("/api/documents.info"); got != 0 {
			t.Errorf("documents.info calls = %d, want 0 for invalid ids", got)
		}
	})

	t.Run("not-found result is negatively cached for 60s", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			},
		})
		h := newHTTPTestHandler(t, mock, seedOther)
		now := time.Now()
		h.now = func() time.Time { return now }

		if h.ResolveArticlePage(context.Background(), "missing") {
			t.Fatal("expected false for missing document")
		}
		if got := mock.count("/api/documents.info"); got != 1 {
			t.Fatalf("documents.info calls = %d, want 1", got)
		}

		now = now.Add(30 * time.Second)
		if h.ResolveArticlePage(context.Background(), "missing") {
			t.Fatal("expected false from negative cache")
		}
		if got := mock.count("/api/documents.info"); got != 1 {
			t.Errorf("documents.info calls within negative-cache window = %d, want 1", got)
		}

		now = now.Add(31 * time.Second)
		if h.ResolveArticlePage(context.Background(), "missing") {
			t.Fatal("expected false after negative-cache expiry")
		}
		if got := mock.count("/api/documents.info"); got != 2 {
			t.Errorf("documents.info calls after negative-cache expiry = %d, want 2", got)
		}
	})

	t.Run("concurrent uncached lookups are coalesced", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(50 * time.Millisecond)
				okData(w, OutlineDocument{ID: "a1", PublishedAt: &pub, CollectionID: "c1"})
			},
		})
		h := newHTTPTestHandler(t, mock, seedOther)

		const n = 10
		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan bool, n)
		wg.Add(n)
		for i := 0; i < n; i++ {
			go func() {
				defer wg.Done()
				<-start
				results <- h.ResolveArticlePage(context.Background(), "a1")
			}()
		}
		close(start)
		wg.Wait()
		close(results)
		for ok := range results {
			if !ok {
				t.Error("expected true for existing article")
			}
		}
		if got := mock.count("/api/documents.info"); got != 1 {
			t.Errorf("documents.info calls = %d, want 1 (singleflight should coalesce)", got)
		}
	})

	t.Run("negative cache size is bounded", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, seedOther)
		const limit = 1024
		for i := 0; i < limit+50; i++ {
			h.markPageNotFound(fmt.Sprintf("missing-%d", i))
		}
		h.stateMu.Lock()
		size := len(h.pageNotFoundUntil)
		h.stateMu.Unlock()
		if size > limit {
			t.Errorf("negative cache size = %d, want <= %d", size, limit)
		}
		if !h.isPageNotFoundCached(fmt.Sprintf("missing-%d", limit+49)) {
			t.Error("latest missing id should remain negatively cached")
		}
	})
}
