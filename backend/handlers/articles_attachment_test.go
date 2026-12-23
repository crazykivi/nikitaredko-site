package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func attachmentRoute(body, contentType string, status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(status)
		if body != "" {
			_, _ = w.Write([]byte(body))
		}
	}
}

func expectedAttachmentETag(body []byte) string {
	sum := sha256.Sum256(body)
	return fmt.Sprintf(`"att-%s"`, hex.EncodeToString(sum[:16]))
}

func doAttachmentRequest(t *testing.T, h *ArticleHandler, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return performRequest(t, func(r *gin.Engine) {
		r.GET("/api/attachments.redirect", h.ProxyOutlineAttachment)
	}, http.MethodGet, target, headers)
}

func TestProxyOutlineAttachment(t *testing.T) {
	t.Run("missing id", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect", nil)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Missing id parameter") {
			t.Errorf("body = %s", w.Body.String())
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("invalid id format", func(t *testing.T) {
		ids := []string{"a b", "../x", "a/b", "<script>", "a.b"}
		for _, id := range ids {
			t.Run(id, func(t *testing.T) {
				mock := newOutlineMock(t, map[string]http.HandlerFunc{})
				h := newHTTPTestHandler(t, mock)
				target := "/api/attachments.redirect?" + url.Values{"id": {id}}.Encode()
				w := doAttachmentRequest(t, h, target, nil)
				if w.Code != http.StatusBadRequest {
					t.Fatalf("status = %d, want 400", w.Code)
				}
				if !strings.Contains(w.Body.String(), "Invalid id format") {
					t.Errorf("body = %s", w.Body.String())
				}
				if mock.total() != 0 {
					t.Errorf("upstream calls = %d, want 0", mock.total())
				}
			})
		}
	})

	t.Run("success and cache behavior", func(t *testing.T) {
		body := "hello attachment"
		etag := expectedAttachmentETag([]byte(body))
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute(body, "image/png", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		target := "/api/attachments.redirect?id=att1"

		w := doAttachmentRequest(t, h, target, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		if w.Body.String() != body {
			t.Errorf("body = %q, want %q", w.Body.String(), body)
		}
		if ct := w.Header().Get("Content-Type"); ct != "image/png" {
			t.Errorf("Content-Type = %q, want image/png", ct)
		}
		if cc := w.Header().Get("Cache-Control"); cc != attachmentCacheControl {
			t.Errorf("Cache-Control = %q, want %q", cc, attachmentCacheControl)
		}
		if got := w.Header().Get("ETag"); got != etag {
			t.Errorf("ETag = %q, want %q", got, etag)
		}
		if mock.count("/api/attachments.redirect") != 1 {
			t.Errorf("upstream calls = %d, want 1", mock.count("/api/attachments.redirect"))
		}

		w = doAttachmentRequest(t, h, target, map[string]string{"If-None-Match": etag})
		if w.Code != http.StatusNotModified {
			t.Fatalf("status = %d, want 304", w.Code)
		}
		if w.Body.Len() != 0 {
			t.Errorf("body = %q, want empty", w.Body.String())
		}
		if got := w.Header().Get("ETag"); got != etag {
			t.Errorf("304 ETag = %q, want %q", got, etag)
		}
		if cc := w.Header().Get("Cache-Control"); cc != attachmentCacheControl {
			t.Errorf("304 Cache-Control = %q", cc)
		}
		if mock.count("/api/attachments.redirect") != 1 {
			t.Errorf("upstream calls after 304 = %d, want 1", mock.count("/api/attachments.redirect"))
		}

		w = doAttachmentRequest(t, h, target, map[string]string{"If-None-Match": `"other"`})
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Body.String() != body {
			t.Errorf("cached body = %q, want %q", w.Body.String(), body)
		}
		if mock.count("/api/attachments.redirect") != 1 {
			t.Errorf("upstream calls after cache hit = %d, want 1", mock.count("/api/attachments.redirect"))
		}
	})

	t.Run("cache hit with empty etag still serves body", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("attachment_noetag", &AttachmentCache{
			Body:        []byte("cached body"),
			ContentType: "text/plain",
			ETag:        "",
			Headers:     map[string]string{"X-Test": "yes"},
		})
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=noetag", map[string]string{"If-None-Match": `"whatever"`})
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Body.String() != "cached body" {
			t.Errorf("body = %q", w.Body.String())
		}
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
			t.Errorf("Content-Type = %q", w.Header().Get("Content-Type"))
		}
		if w.Header().Get("X-Test") != "yes" {
			t.Errorf("X-Test = %q, want yes", w.Header().Get("X-Test"))
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("corrupted cache entry is replaced", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute("fresh", "text/plain", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		h.cache.Set("attachment_bad", 123)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=bad", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Body.String() != "fresh" {
			t.Errorf("body = %q, want fresh", w.Body.String())
		}
		if mock.count("/api/attachments.redirect") != 1 {
			t.Errorf("upstream calls = %d, want 1", mock.count("/api/attachments.redirect"))
		}
		cached, found := h.cache.Get("attachment_bad")
		if !found {
			t.Fatal("expected cache to be repopulated")
		}
		if _, ok := cached.(*AttachmentCache); !ok {
			t.Errorf("cached type = %T, want *AttachmentCache", cached)
		}
	})

	t.Run("upstream not found is proxied", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute("", "", http.StatusNotFound),
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=att1", nil)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if w.Body.Len() != 0 {
			t.Errorf("body = %q, want empty", w.Body.String())
		}
	})

	t.Run("upstream auth failures return 502", func(t *testing.T) {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
			t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
				mock := newOutlineMock(t, map[string]http.HandlerFunc{
					"/api/attachments.redirect": attachmentRoute("", "", status),
				})
				h := newHTTPTestHandler(t, mock)
				w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=att1", nil)
				if w.Code != http.StatusBadGateway {
					t.Fatalf("status = %d, want 502", w.Code)
				}
				if !strings.Contains(w.Body.String(), "Failed to fetch attachment") {
					t.Errorf("body = %s", w.Body.String())
				}
			})
		}
	})

	t.Run("network error returns 502", func(t *testing.T) {
		h := newHTTPTestHandler(t, nil, func(h *ArticleHandler) {
			h.outlineURL = "http://127.0.0.1:0"
			h.httpClient = &http.Client{}
		})
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=att1", nil)
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to fetch attachment") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("empty upstream body returns 502", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute("", "image/png", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=att1", nil)
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Empty attachment from upstream") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("too large attachment returns 413", func(t *testing.T) {
		const maxAttachmentSize = 50 << 20
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.WriteHeader(http.StatusOK)
				chunk := make([]byte, 1<<20)
				remaining := int64(maxAttachmentSize + 1)
				for remaining > 0 {
					n := int64(len(chunk))
					if n > remaining {
						n = remaining
					}
					if _, err := w.Write(chunk[:n]); err != nil {
						return
					}
					remaining -= n
				}
			},
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=big", nil)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Attachment too large") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("cold cache with matching If-None-Match returns 304 without caching", func(t *testing.T) {
		body := "abc"
		etag := expectedAttachmentETag([]byte(body))
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute(body, "text/plain", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=abc1", map[string]string{"If-None-Match": etag})
		if w.Code != http.StatusNotModified {
			t.Fatalf("status = %d, want 304, body=%s", w.Code, w.Body.String())
		}
		if got := w.Header().Get("ETag"); got != etag {
			t.Errorf("ETag = %q, want %q", got, etag)
		}
		if cc := w.Header().Get("Cache-Control"); cc != attachmentCacheControl {
			t.Errorf("Cache-Control = %q", cc)
		}
		if mock.count("/api/attachments.redirect") != 1 {
			t.Errorf("upstream calls = %d, want 1", mock.count("/api/attachments.redirect"))
		}
		if _, found := h.cache.Get("attachment_abc1"); found {
			t.Error("cache should not be populated on 304")
		}
	})

	t.Run("forwards upstream Content-Disposition", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/pdf")
				w.Header().Set("Content-Disposition", `attachment; filename="report.pdf"`)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("pdf-bytes"))
			},
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=doc1", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if cd := w.Header().Get("Content-Disposition"); cd != `attachment; filename="report.pdf"` {
			t.Errorf("Content-Disposition = %q", cd)
		}
	})

	t.Run("large attachment is served but not cached", func(t *testing.T) {
		body := bytes.Repeat([]byte("x"), 6<<20) // 6 MB > maxCacheableAttachmentSize (5 MB)
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute(string(body), "application/octet-stream", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=large", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if w.Body.Len() != len(body) {
			t.Errorf("body length = %d, want %d", w.Body.Len(), len(body))
		}
		if _, found := h.cache.Get("attachment_large"); found {
			t.Error("attachment > 5 MB should not be cached")
		}
	})

	t.Run("unsafe content type gets sandbox and nosniff", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute("<svg></svg>", "image/svg+xml", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=svg", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
			t.Errorf("Content-Security-Policy = %q, want sandbox", csp)
		}
		if nso := w.Header().Get("X-Content-Type-Options"); nso != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", nso)
		}
	})

	t.Run("safe content type has no sandbox", func(t *testing.T) {
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/attachments.redirect": attachmentRoute("img", "image/png", http.StatusOK),
		})
		h := newHTTPTestHandler(t, mock)
		w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=img", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if csp := w.Header().Get("Content-Security-Policy"); csp != "" {
			t.Errorf("Content-Security-Policy = %q, want empty for safe type", csp)
		}
		if nso := w.Header().Get("X-Content-Type-Options"); nso != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", nso)
		}
	})
}

func TestProxyOutlineAttachment_Singleflight(t *testing.T) {
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/attachments.redirect": func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("payload"))
		},
	})
	h := newHTTPTestHandler(t, mock)

	// Общий engine; SetMode один раз до горутин (иначе гонка на глобальной переменной).
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/attachments.redirect", h.ProxyOutlineAttachment)

	const n = 10
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodGet, "/api/attachments.redirect?id=sf1", nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
		}()
	}
	close(start)
	wg.Wait()

	if got := mock.count("/api/attachments.redirect"); got != 1 {
		t.Errorf("upstream calls = %d, want 1 (singleflight should coalesce)", got)
	}
}
