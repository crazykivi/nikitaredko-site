package cache

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// signedRequest строит запрос с валидной подписью Outline (Outline-Signature).
func signedRequest(payload, secret string) *http.Request {
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write([]byte(payload))
	req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Outline-Signature", "t="+ts+",s="+hex.EncodeToString(mac.Sum(nil)))
	return req
}

func TestWebhookHandler_NoSecret_Rejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"documents.update","model":"document","action":"update","data":{},"timestamp":""}`
	req := httptest.NewRequest("POST", "/webhook", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")

	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503 (fail-closed without secret)", w.Code)
	}
}

func TestWebhookHandler_QuerySecret_Rejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"test","model":"document","action":"update","data":{},"timestamp":""}`
	req := httptest.NewRequest("POST", "/webhook?secret=mysecret", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")

	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403 (query secret no longer accepted)", w.Code)
	}
}

func TestWebhookHandler_ValidPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"documents.update","model":"document","action":"update","data":{},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
}

func TestWebhookHandler_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	r.ServeHTTP(w, signedRequest("not json", "mysecret"))

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestWebhookHandler_WithSecret_Valid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"test","model":"document","action":"update","data":{},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
}

func TestWebhookHandler_WithSecret_Invalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"test","model":"document","action":"update","data":{},"timestamp":""}`
	// Подпись, сделанная другим секретом — должна быть отклонена.
	r.ServeHTTP(w, signedRequest(payload, "wrongsecret"))

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
}

func TestWebhookHandler_FlushesCache(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()
	c.Set("articles_list", []string{"a", "b"})

	if _, found := c.Get("articles_list"); !found {
		t.Fatal("cache should have data before webhook")
	}

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"documents.update","model":"document","action":"update","data":{},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if _, found := c.Get("articles_list"); found {
		t.Error("cache should be flushed after webhook")
	}
}

func TestWebhookHandler_KeepsAttachments(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()
	c.Set("articles_list", []string{"a", "b"})
	c.Set("attachment_abc", "binary-data")

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"documents.update","model":"document","action":"update","data":{},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if _, found := c.Get("articles_list"); found {
		t.Error("content cache should be invalidated after webhook")
	}
	if _, found := c.Get("attachment_abc"); !found {
		t.Error("attachment cache should survive webhook invalidation")
	}
}

// TestWebhookHandler_TargetedInvalidation проверяет, что событие по одному
// документу не сбрасывает весь контент: удаляются кэш и stale только этого
// документа, производные списки/фиды и его OG-картинка, а кэш и stale других
// статей и вложения переживают вебхук.
func TestWebhookHandler_TargetedInvalidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()
	c.Set("article_doc1", "fresh-1")
	c.SetStale("article_doc1", "stale-1")
	c.Set("article_other", "fresh-other")
	c.SetStale("article_other", "stale-other")
	c.Set("og_doc1", []byte("og-1"))
	c.Set("og_other", []byte("og-other"))
	c.Set("all_docs_raw", []string{"doc1", "other"})
	c.Set("articles_list", []string{"doc1", "other"})
	c.Set("articles_structured", []string{"doc1", "other"})
	c.Set("search_index", []string{"doc1", "other"})
	c.SetStale("search_index", []string{"doc1", "other"})
	c.Set("public_articles_processed", []string{"doc1", "other"})
	c.Set("rss_feed", "<rss/>")
	c.Set("rss_feed:host-a", "<rss/>")
	c.Set("sitemap_feed", "<urlset/>")
	c.Set("about_page", "about")
	c.Set("uses_page", "uses")
	c.Set("collections_map_raw", "collections")
	c.Set("attachment_abc", "binary-data")

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-1","name":"documents.update","model":"document","action":"update","data":{"id":"doc1","title":"Doc","collectionId":"c1"},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	for _, key := range []string{
		"article_doc1", "og_doc1", "all_docs_raw", "articles_list",
		"articles_structured", "search_index", "public_articles_processed",
		"rss_feed", "rss_feed:host-a", "sitemap_feed",
	} {
		if _, found := c.Get(key); found {
			t.Errorf("fresh key %q should be evicted", key)
		}
	}
	for _, key := range []string{"article_doc1", "search_index"} {
		if _, found := c.GetStale(key); found {
			t.Errorf("stale key %q should be evicted", key)
		}
	}

	// Кэш и stale других статей, их OG и вложения не должны страдать от
	// изменения чужого документа.
	for _, tc := range []struct {
		key  string
		want interface{}
	}{
		{"article_other", "fresh-other"},
		{"og_other", []byte("og-other")},
		{"collections_map_raw", "collections"},
		{"attachment_abc", "binary-data"},
	} {
		if got, found := c.Get(tc.key); !found || stringify(got) != stringify(tc.want) {
			t.Errorf("key %q = (%v, %v), want (%v, true)", tc.key, got, found, tc.want)
		}
	}
	if got, found := c.GetStale("article_other"); !found || got != "stale-other" {
		t.Errorf("stale article_other = (%v, %v), want (stale-other, true)", got, found)
	}
}

func stringify(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return ""
	}
}

func TestWebhookHandler_CollectionEventFlushesContent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()
	c.Set("article_doc1", "fresh-1")
	c.SetStale("article_doc1", "stale-1")
	c.Set("article_other", "fresh-other")
	c.SetStale("article_other", "stale-other")
	c.Set("attachment_abc", "binary-data")

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-2","name":"collections.update","model":"collection","action":"update","data":{"id":"c1","name":"Blog"},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if _, found := c.Get("article_other"); found {
		t.Error("collection event should flush all article cache")
	}
	if _, found := c.GetStale("article_other"); found {
		t.Error("collection event should flush all stale article cache")
	}
	if _, found := c.Get("attachment_abc"); !found {
		t.Error("attachment cache should survive collection event")
	}
}

func TestWebhookHandler_DocumentWithoutIDFallsBackToFlush(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()
	c.Set("article_doc1", "fresh-1")
	c.Set("article_other", "fresh-other")
	c.SetStale("article_other", "stale-other")

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-3","name":"documents.update","model":"document","action":"update","data":{},"timestamp":""}`
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if _, found := c.Get("article_other"); found {
		t.Error("document event without id should flush all article cache")
	}
	if _, found := c.GetStale("article_other"); found {
		t.Error("document event without id should flush all stale cache")
	}
}

// TestWebhookHandler_DuplicateEventIgnored проверяет, что повторная доставка
// одного и того же события (тот же event.ID) внутри окна реплея не приводит
// к повторной инвалидации кэша: вторая доставка отвечает status=duplicate,
// а данные, засеванные между доставками, переживают её.
func TestWebhookHandler_DuplicateEventIgnored(t *testing.T) {
	gin.SetMode(gin.TestMode)
	os.Setenv("OUTLINE_WEBHOOK_SECRET", "mysecret")
	defer os.Unsetenv("OUTLINE_WEBHOOK_SECRET")

	c := New()

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.POST("/webhook", c.WebhookHandler)

	payload := `{"id":"evt-dup","name":"documents.update","model":"document","action":"update","data":{"id":"doc1","title":"Doc","collectionId":"c1"},"timestamp":""}`

	// Первая доставка — обрабатывается штатно.
	r.ServeHTTP(w, signedRequest(payload, "mysecret"))
	if w.Code != http.StatusOK {
		t.Fatalf("first delivery: status = %d, want 200", w.Code)
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"status":"ok"`)) {
		t.Errorf("first delivery body = %s, want status=ok", w.Body.String())
	}

	// Между доставками засеваем кэш — он должен пережить реплей.
	c.Set("article_doc1", "fresh-after-first")

	// Вторая доставка того же события (подпись свежая, в пределах окна).
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, signedRequest(payload, "mysecret"))
	if w2.Code != http.StatusOK {
		t.Fatalf("second delivery: status = %d, want 200", w2.Code)
	}
	if !bytes.Contains(w2.Body.Bytes(), []byte(`"status":"duplicate"`)) {
		t.Errorf("second delivery body = %s, want status=duplicate", w2.Body.String())
	}

	// Инвалидация от первой доставки уже прошла; реплей не должен ничего
	// сбрасывать повторно — данные между доставками уцелели.
	if _, found := c.Get("article_doc1"); !found {
		t.Error("duplicate delivery must not re-invalidate cache")
	}
}

func TestHealthCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)

	c := New()
	c.Set("test", "value")

	w := httptest.NewRecorder()
	_, r := gin.CreateTestContext(w)
	r.GET("/health", c.HealthCheck)

	req := httptest.NewRequest("GET", "/health", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"enabled":true`)) {
		t.Error("health check should show enabled=true")
	}
}

func TestVerifyOutlineSignature(t *testing.T) {
	secret := "webhook-secret"
	body := []byte(`{"id":"evt-1","name":"documents.update"}`)
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	goodSig := "t=" + ts + ",s=" + hex.EncodeToString(mac.Sum(nil))

	if !verifyOutlineSignature(goodSig, body, secret) {
		t.Error("valid signature must be accepted")
	}
	if verifyOutlineSignature(goodSig, []byte(`{"tampered":true}`), secret) {
		t.Error("tampered body must be rejected")
	}
	if verifyOutlineSignature("t=1,s=deadbeef", body, secret) {
		t.Error("expired signature must be rejected")
	}
	if verifyOutlineSignature("garbage", body, secret) {
		t.Error("malformed header must be rejected")
	}
}
