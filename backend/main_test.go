package main

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"nikitaredko-backend/cache"
	"nikitaredko-backend/handlers"
)

func TestStaticFilePathAllowsNormalFiles(t *testing.T) {
	base := t.TempDir()
	got, ok := staticFilePath(base, "/assets/app.js")
	if !ok {
		t.Fatal("expected ok for normal path")
	}
	absBase, _ := filepath.Abs(base)
	if want := filepath.Join(absBase, "assets", "app.js"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestStaticFilePathAllowsDotDotInNames: имя файла с ".." внутри (не сегмент)
// — легитимный путь; отсев подстроки ".." отбраковывал бы его ложно.
func TestStaticFilePathAllowsDotDotInNames(t *testing.T) {
	base := t.TempDir()
	got, ok := staticFilePath(base, "/foo..bar")
	if !ok {
		t.Fatal("expected ok for legitimate name containing '..'")
	}
	absBase, _ := filepath.Abs(base)
	if want := filepath.Join(absBase, "foo..bar"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestStaticFilePathNeverEscapesBase(t *testing.T) {
	base := t.TempDir()
	absBase, _ := filepath.Abs(base)
	attacks := []string{
		"/../../etc/passwd",
		"/..",
		"/../..",
		"/assets/../../../etc/shadow",
		"/..%2F..%2Fetc/passwd",
		"/..\\..\\windows\\system32",
	}
	for _, p := range attacks {
		got, ok := staticFilePath(base, p)
		if !ok {
			continue
		}
		if got != absBase && !strings.HasPrefix(got, absBase+string(os.PathSeparator)) {
			t.Errorf("staticFilePath(%q) = %q escapes base %q", p, got, absBase)
		}
	}
}

func TestNewHTTPServerTimeouts(t *testing.T) {
	h := http.NewServeMux()
	srv := newHTTPServer(":8080", h)
	if srv.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", srv.Addr)
	}
	if srv.Handler != h {
		t.Error("Handler not set")
	}
	if srv.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 10s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 30*time.Second {
		t.Errorf("ReadTimeout = %v, want 30s", srv.ReadTimeout)
	}
	// WriteTimeout должен перекрывать attachmentClient.Timeout (120s) плюс
	// запись до 50 МБ ответа, иначе скачивание вложения обрывается на 60s.
	if srv.WriteTimeout != 3*time.Minute {
		t.Errorf("WriteTimeout = %v, want 3m (must cover attachment download timeout)", srv.WriteTimeout)
	}
	if srv.IdleTimeout != 120*time.Second {
		t.Errorf("IdleTimeout = %v, want 120s", srv.IdleTimeout)
	}
}

func TestWarnIfWebhookSecretUnconfigured(t *testing.T) {
	var buf strings.Builder
	oldOutput := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(oldOutput) })

	t.Run("empty secret warns", func(t *testing.T) {
		buf.Reset()
		t.Setenv("OUTLINE_WEBHOOK_SECRET", "")
		warnIfWebhookSecretUnconfigured()
		if !strings.Contains(buf.String(), "OUTLINE_WEBHOOK_SECRET") {
			t.Errorf("expected warning about missing secret, got %q", buf.String())
		}
	})

	t.Run("whitespace-only secret warns", func(t *testing.T) {
		buf.Reset()
		t.Setenv("OUTLINE_WEBHOOK_SECRET", "   ")
		warnIfWebhookSecretUnconfigured()
		if !strings.Contains(buf.String(), "OUTLINE_WEBHOOK_SECRET") {
			t.Errorf("expected warning for whitespace-only secret, got %q", buf.String())
		}
	})

	t.Run("configured secret is silent", func(t *testing.T) {
		buf.Reset()
		t.Setenv("OUTLINE_WEBHOOK_SECRET", "s3cret")
		warnIfWebhookSecretUnconfigured()
		if buf.Len() != 0 {
			t.Errorf("expected no warning, got %q", buf.String())
		}
	})
}

func TestServeStaticFile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	file := filepath.Join(dir, "sw.js")
	if err := os.WriteFile(file, []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	t.Run("serves file with cache control", func(t *testing.T) {
		r := gin.New()
		r.GET("/sw.js", serveStaticFile(file, "no-cache"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", cc)
		}
	})

	t.Run("head request gets cache control", func(t *testing.T) {
		r := gin.New()
		r.HEAD("/sw.js", serveStaticFile(file, "no-cache"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/sw.js", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", cc)
		}
	})

	t.Run("missing file returns 404", func(t *testing.T) {
		r := gin.New()
		r.GET("/missing.js", serveStaticFile(filepath.Join(dir, "missing.js"), "no-cache"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/missing.js", nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})
}

func TestAssetsHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	assetsDir := filepath.Join(dir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "app-abc123.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	t.Run("serves asset with immutable cache", func(t *testing.T) {
		r := gin.New()
		r.GET("/assets/*filepath", assetsHandler(dir))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/app-abc123.js", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Errorf("Cache-Control = %q, want immutable", cc)
		}
	})

	t.Run("directory request returns 404 without listing", func(t *testing.T) {
		r := gin.New()
		r.GET("/assets/*filepath", assetsHandler(dir))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/", nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if strings.Contains(w.Body.String(), "app-abc123") {
			t.Errorf("directory listing leaked: %s", w.Body.String())
		}
	})

	t.Run("missing asset returns 404", func(t *testing.T) {
		r := gin.New()
		r.GET("/assets/*filepath", assetsHandler(dir))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})
}

func TestNewNoRouteHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("api paths return json 404", func(t *testing.T) {
		r := gin.New()
		r.NoRoute(newNoRouteHandler(nil, nil, nil))
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("Content-Type = %q, want JSON", ct)
		}
	})

	t.Run("dotted paths that are not static files return plain 404", func(t *testing.T) {
		r := gin.New()
		r.NoRoute(newNoRouteHandler(nil, nil, nil))
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/assets/missing-chunk.js", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); strings.Contains(ct, "text/html") {
			t.Errorf("Content-Type = %q, want non-HTML", ct)
		}
	})

	t.Run("article id containing a dot resolves as article page", func(t *testing.T) {
		c := cache.New()
		c.Set("public_articles_processed", []handlers.Article{{ID: "foo.bar", Title: "Dot"}})
		ah := handlers.NewArticleHandler(c)

		r := gin.New()
		r.NoRoute(newNoRouteHandler(nil, nil, ah))
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/articles/foo.bar", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 for public article id with dot; body=%s", w.Code, w.Body.String())
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Errorf("Content-Type = %q, want HTML article page", ct)
		}
	})
}

func TestLoadConfig(t *testing.T) {
	oldWriter := gin.DefaultWriter
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Cleanup(func() {
		gin.SetMode(gin.TestMode)
		gin.DefaultWriter = oldWriter
		_ = os.Chdir(oldDir)
	})

	t.Run("GIN_MODE release", func(t *testing.T) {
		t.Setenv("GIN_MODE", "release")
		t.Setenv("PRODUCTION", "")
		gin.SetMode(gin.TestMode)
		gin.DefaultWriter = oldWriter

		loadConfig()

		if gin.Mode() != gin.ReleaseMode {
			t.Errorf("mode = %q, want release", gin.Mode())
		}
		if gin.DefaultWriter == io.Discard {
			t.Errorf("DefaultWriter = io.Discard, want access logs preserved in production")
		}
	})

	t.Run("PRODUCTION true", func(t *testing.T) {
		t.Setenv("GIN_MODE", "")
		t.Setenv("PRODUCTION", "true")
		gin.SetMode(gin.TestMode)
		gin.DefaultWriter = oldWriter

		loadConfig()

		if gin.Mode() != gin.ReleaseMode {
			t.Errorf("mode = %q, want release", gin.Mode())
		}
		if gin.DefaultWriter == io.Discard {
			t.Errorf("DefaultWriter = io.Discard, want access logs preserved in production")
		}
	})

	t.Run("non production keeps mode", func(t *testing.T) {
		t.Setenv("GIN_MODE", "")
		t.Setenv("PRODUCTION", "")
		if err := os.Chdir(t.TempDir()); err != nil {
			t.Fatalf("chdir: %v", err)
		}
		gin.SetMode(gin.TestMode)
		gin.DefaultWriter = oldWriter

		loadConfig()
		if err := os.Chdir(oldDir); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}

		if gin.Mode() != gin.TestMode {
			t.Errorf("mode = %q, want test", gin.Mode())
		}
	})
}
