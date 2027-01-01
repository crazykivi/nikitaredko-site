package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"nikitaredko-backend/cache"
	"nikitaredko-backend/handlers"
	"nikitaredko-backend/middleware"
)

var serveStatic = flag.Bool("s", false, "Serve static files from ./dist")

func main() {
	loadConfig()
	warnIfWebhookSecretUnconfigured()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), middleware.SecurityHeaders())

	_ = r.SetTrustedProxies(nil)
	if trustedProxies := os.Getenv("TRUSTED_PROXIES"); trustedProxies != "" {
		proxies := strings.Split(trustedProxies, ",")
		for i := range proxies {
			proxies[i] = strings.TrimSpace(proxies[i])
		}
		_ = r.SetTrustedProxies(proxies)
	}

	corsOrigins := []string{"http://localhost:5173", "http://localhost:3000", "https://localhost"}
	if envOrigins := os.Getenv("ALLOW_CORS"); envOrigins != "" {
		corsOrigins = []string{}
		for _, origin := range strings.Split(envOrigins, ",") {
			trimmed := strings.TrimSpace(origin)
			if trimmed != "" {
				corsOrigins = append(corsOrigins, trimmed)
			}
		}
	}

	r.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	cacheManager := cache.New()
	articleHandler := handlers.NewArticleHandler(cacheManager)
	cacheManager.OnInvalidate = articleHandler.ForgetArticleState
	cacheManager.OnFlush = articleHandler.ForgetAllState
	usesHandler := handlers.NewUsesHandler(articleHandler, cacheManager)
	aboutHandler := handlers.NewAboutHandler(articleHandler, cacheManager)

	rlSearch := middleware.NewIPRateLimiter(30, 5)      // поиск (самое тяжелое)
	rlWebhook := middleware.NewIPRateLimiter(60, 10)    // вебхуки от Outline
	rlAttachment := middleware.NewIPRateLimiter(60, 10) // прокси аттачментов
	rlRead := middleware.NewIPRateLimiter(120, 20)      // чтение статей
	rlDefault := middleware.NewIPRateLimiter(180, 30)   // всё остальное

	api := r.Group("/api")
	{
		// ЛЕГКИЙ ЛИМИТ
		api.GET("/collections", rlDefault.Middleware(), articleHandler.ListCollections)
		api.GET("/articles", rlDefault.Middleware(), articleHandler.ListArticles)
		api.GET("/articles/structured", rlDefault.Middleware(), articleHandler.ListArticlesStructured)
		api.GET("/articles/feed", rlDefault.Middleware(), articleHandler.GetArticlesFeed)
		api.GET("/rss.xml", rlDefault.Middleware(), articleHandler.GetRSS)
		api.GET("/uses", rlDefault.Middleware(), usesHandler.GetUses)
		api.GET("/about", rlDefault.Middleware(), aboutHandler.GetAbout)
		// СРЕДНИЙ ЛИМИТ
		api.GET("/articles/:id", rlRead.Middleware(), articleHandler.GetArticle)
		// СТРОГИЙ ЛИМИТ
		api.GET("/articles/search", rlSearch.Middleware(), articleHandler.SearchArticles)

		// ПРОКСИ ДЛЯ КАРТИНОК
		api.GET("/attachments.redirect", rlAttachment.Middleware(), articleHandler.ProxyOutlineAttachment)

		// OG-КАРТИНКИ ДЛЯ СОЦСЕТЕЙ
		api.GET("/og/:id", rlRead.Middleware(), articleHandler.GetOGImage)

		// CACHE
		api.POST("/webhook/outline", rlWebhook.Middleware(), cacheManager.WebhookHandler)
		api.GET("/cache/health", rlDefault.Middleware(), cacheManager.HealthCheck)
	}
	r.GET("/sitemap.xml", rlDefault.Middleware(), articleHandler.GetSitemap)
	r.HEAD("/sitemap.xml", rlDefault.Middleware(), articleHandler.GetSitemap)

	shouldServeStatic := *serveStatic
	if !shouldServeStatic {
		if envVal := os.Getenv("SERVE_STATIC"); envVal == "true" {
			shouldServeStatic = true
		}
	}

	if shouldServeStatic {
		if _, err := os.Stat("./dist"); err == nil {
			registerStaticRoutes(r, "./dist")
			r.NoRoute(newNoRouteHandler(aboutHandler, usesHandler, articleHandler))
			log.Println("[Static] Serving frontend from ./dist")
		} else {
			log.Println("[Static] No ./dist folder found, API-only mode")
		}
	} else {
		log.Println("[Static] Static serving disabled")
	}

	srv := newHTTPServer(":"+port, r)

	go func() {
		log.Printf("Server starting on port %s (mode: %s)", port, gin.Mode())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown:", err)
	}

	log.Println("Server exited gracefully")
}

func loadConfig() {
	isProduction := os.Getenv("GIN_MODE") == "release" || os.Getenv("PRODUCTION") == "true"

	if isProduction {
		gin.SetMode(gin.ReleaseMode)
		return
	}

	if err := godotenv.Load(); err != nil {
		log.Println("[Config] .env not found, using system environment variables")
	}
}

// warnIfWebhookSecretUnconfigured logs a warning when the webhook secret is
// not set: without it the webhook endpoint fails closed (503) and cache
// invalidation relies solely on TTL expiry.
func warnIfWebhookSecretUnconfigured() {
	if strings.TrimSpace(os.Getenv("OUTLINE_WEBHOOK_SECRET")) == "" {
		log.Println("[Config] WARNING: OUTLINE_WEBHOOK_SECRET is not set; webhook invalidation is disabled (fail-closed 503) and cache updates rely on TTL expiry only")
	}
}

// newHTTPServer строит http.Server с консервативными таймаутами: защита от
// slowloris-подобных атак и зависших соединений (ReadHeaderTimeout режет
// медленную отправку заголовков, Read/Write — тело запроса/ответа,
// IdleTimeout — переиспользование keep-alive соединений).
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Должен перекрывать attachmentClient.Timeout (120s) и запись до 50 МБ.
		WriteTimeout: 3 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}
}

// Cache-Control политики для статических файлов.
const (
	// Хэшированные ассеты Vite контентно-адресованы — можно кэшировать навсегда.
	assetsCacheControl = "public, max-age=31536000, immutable"
	// Service worker обязан перезапрашиваться при каждой проверке.
	swCacheControl = "no-cache"
	// Прочие статические файлы (favicon, robots, manifest) могут меняться — короткий кэш.
	staticCacheControl = "public, max-age=3600"
)

// serveStaticFile отдаёт один файл с заданным Cache-Control (GET и HEAD).
// Отсутствующий файл или директория — 404.
func serveStaticFile(filePath, cacheControl string) gin.HandlerFunc {
	return func(c *gin.Context) {
		info, err := os.Stat(filePath)
		if err != nil || info.IsDir() {
			c.String(http.StatusNotFound, "not found")
			return
		}
		c.Header("Cache-Control", cacheControl)
		c.File(filePath)
	}
}

// assetsHandler отдаёт хэшированные ассеты из baseDir с immutable-кэшем.
// Запросы-директории и попытки traversal — 404 (directory listing отключён).
func assetsHandler(baseDir string) gin.HandlerFunc {
	return func(c *gin.Context) {
		filePath, ok := staticFilePath(baseDir, c.Request.URL.Path)
		if !ok {
			c.String(http.StatusNotFound, "not found")
			return
		}
		info, err := os.Stat(filePath)
		if err != nil || info.IsDir() {
			c.String(http.StatusNotFound, "not found")
			return
		}
		c.Header("Cache-Control", assetsCacheControl)
		c.File(filePath)
	}
}

// registerStaticRoutes регистрирует раздачу статических файлов с корректными
// кэш-политиками. Все маршруты обрабатывают и GET, и HEAD (иначе HEAD-запросы
// падают в NoRoute без Cache-Control).
func registerStaticRoutes(r *gin.Engine, distDir string) {
	assets := assetsHandler(distDir)
	r.GET("/assets/*filepath", assets)
	r.HEAD("/assets/*filepath", assets)

	singleFiles := []struct {
		route string
		file  string
		cache string
	}{
		{"/favicon.svg", filepath.Join(distDir, "favicon.svg"), staticCacheControl},
		{"/robots.txt", filepath.Join(distDir, "robots.txt"), staticCacheControl},
		{"/sw.js", filepath.Join(distDir, "sw.js"), swCacheControl},
		{"/manifest.webmanifest", filepath.Join(distDir, "manifest.webmanifest"), staticCacheControl},
	}
	for _, f := range singleFiles {
		h := serveStaticFile(f.file, f.cache)
		r.GET(f.route, h)
		r.HEAD(f.route, h)
	}
}

// newNoRouteHandler строит обработчик для путей, не совпавших ни с одним
// маршрутом. Ключевое поведение: неизвестные пути больше не получают HTML-оболочку
// (SPA shell) — иначе неизвестная статья или отсутствующий JS-чанк отдаётся
// как 200 с HTML, что ломает lazy-импорты фронтенда и маскирует 404 от краулеров.
func newNoRouteHandler(aboutHandler *handlers.AboutHandler, usesHandler *handlers.UsesHandler, articleHandler *handlers.ArticleHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// API-маршруты всегда отвечают JSON-404, никогда HTML-оболочкой.
		if strings.HasPrefix(path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		// /articles/<id>: проверяем раньше ветки «путь с точкой», иначе id
		// вроде foo.bar ошибочно считается отсутствующим статическим файлом.
		// Оболочку отдаём только если статья реально публична (свежая проверка
		// в обход кэша списка). Иначе — честный 404.
		if id, ok := strings.CutPrefix(path, "/articles/"); ok && id != "" && !strings.Contains(id, "/") {
			if !articleHandler.ResolveArticlePage(c.Request.Context(), id) {
				c.String(http.StatusNotFound, "not found")
				return
			}
			articleHandler.ServeFrontend(c)
			return
		}

		// Путь с точкой, не резолвящийся в статический файл, — отсутствующий
		// ассет (например, lazy-чанк JS). HTML вместо JS ломает фронтенд —
		// отдаём честный 404.
		if len(path) > 1 && strings.Contains(path, ".") {
			if filePath, ok := staticFilePath("./dist", path); ok {
				if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
					c.File(filePath)
					return
				}
			}
			c.String(http.StatusNotFound, "not found")
			return
		}

		switch path {
		case "/about":
			aboutHandler.ServePage(c)
			return
		case "/uses":
			usesHandler.ServePage(c)
			return
		case "/articles":
			articleHandler.ServeArticlesPage(c)
			return
		}

		articleHandler.ServeFrontend(c)
	}
}

func staticFilePath(baseDir, urlPath string) (string, bool) {
	// filepath.Clean нейтрализует ..-сегменты, а проверка abs-префикса ниже
	// гарантирует, что итоговый путь остаётся внутри baseDir. Отдельный
	// отсев подстроки ".." избыточен и отбраковывает легитимные имена
	// вроде foo..bar.js.
	clean := filepath.Clean("/" + urlPath)
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", false
	}
	absFull, err := filepath.Abs(filepath.Join(baseDir, clean))
	if err != nil {
		return "", false
	}
	if absFull != absBase && !strings.HasPrefix(absFull, absBase+string(os.PathSeparator)) {
		return "", false
	}
	return absFull, true
}
