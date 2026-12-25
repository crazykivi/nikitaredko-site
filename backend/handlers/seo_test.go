package handlers

import (
	"image/png"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStaticSEOCanonicalAndSocialMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/about", nil)
	c.Request.Host = "nikitaredko.ru"
	c.Request.Header.Set("X-Forwarded-Proto", "https")

	result := string(injectStaticSEO([]byte(testHTMLTemplate), [2]string{"Обо мне | Nikita Redko", "Описание"}, c))

	expected := []string{
		`<link rel="canonical" href="https://nikitaredko.ru/about" />`,
		`<meta property="og:image:width" content="1200" />`,
		`<meta property="og:image:height" content="630" />`,
		`<meta property="og:locale" content="ru_RU" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
	}
	for _, want := range expected {
		if !strings.Contains(result, want) {
			t.Errorf("static prerender should contain %q\n\ngot: %s", want, result)
		}
	}
}

func TestStaticSEOReplacesExistingCanonical(t *testing.T) {
	gin.SetMode(gin.TestMode)

	template := strings.Replace(testHTMLTemplate, "</head>",
		`<link rel="canonical" href="https://old.example/" />`+"\n</head>", 1)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/uses", nil)
	c.Request.Host = "nikitaredko.ru"

	result := string(injectStaticSEO([]byte(template), [2]string{"Uses | Nikita Redko", "Описание"}, c))

	if !strings.Contains(result, `<link rel="canonical" href="http://nikitaredko.ru/uses" />`) {
		t.Errorf("canonical should point to current page\n\ngot: %s", result)
	}
	if strings.Contains(result, "https://old.example/") {
		t.Errorf("old canonical must be replaced\n\ngot: %s", result)
	}
}

func TestArticleSEOCanonicalAndSocialMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)

	article := &Article{
		ID:          "abc123",
		Title:       "Тестовая статья",
		Excerpt:     "Описание.",
		PublishedAt: "2025-01-01T00:00:00Z",
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/articles/abc123", nil)
	c.Request.Host = "nikitaredko.ru"
	c.Request.Header.Set("X-Forwarded-Proto", "https")

	h := &ArticleHandler{}
	result := string(h.injectArticleSEO([]byte(testHTMLTemplate), article, c))

	expected := []string{
		`<link rel="canonical" href="https://nikitaredko.ru/articles/abc123" />`,
		`<meta property="og:image" content="https://nikitaredko.ru/api/og/abc123" />`,
		`<meta property="og:image:width" content="1200" />`,
		`<meta property="og:image:height" content="630" />`,
		`<meta property="og:locale" content="ru_RU" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
	}
	for _, want := range expected {
		if !strings.Contains(result, want) {
			t.Errorf("article prerender should contain %q\n\ngot: %s", want, result)
		}
	}
}

func TestIndexHTMLSEOTags(t *testing.T) {
	content, err := os.ReadFile("../../index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	html := string(content)

	expected := []string{
		`<html lang="ru">`,
		`<link rel="canonical" href="https://nikitaredko.ru/" />`,
		`<meta property="og:image" content="https://nikitaredko.ru/og-default.png" />`,
		`<meta property="og:image:width" content="1200" />`,
		`<meta property="og:image:height" content="630" />`,
		`<meta property="og:locale" content="ru_RU" />`,
		`<meta name="twitter:card" content="summary_large_image" />`,
	}
	for _, want := range expected {
		if !strings.Contains(html, want) {
			t.Errorf("index.html should contain %q", want)
		}
	}
	if strings.Contains(html, "og:image\" content=\"https://nikitaredko.ru/favicon.svg\"") {
		t.Errorf("default og:image must not point to SVG favicon")
	}
}

func TestDefaultOGImageAsset(t *testing.T) {
	f, err := os.Open("../../public/og-default.png")
	if err != nil {
		t.Fatalf("open default OG image: %v", err)
	}
	defer f.Close()

	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("decode default OG image: %v", err)
	}
	if cfg.Width != 1200 || cfg.Height != 630 {
		t.Errorf("default OG image size = %dx%d, want 1200x630", cfg.Width, cfg.Height)
	}
}

func TestRobotsTxtDoesNotExposeAPI(t *testing.T) {
	content, err := os.ReadFile("../../public/robots.txt")
	if err != nil {
		t.Fatalf("read robots.txt: %v", err)
	}
	robots := string(content)

	forbidden := []string{
		"Allow: /api/articles/",
		"Allow: /api/cache/health",
	}
	for _, bad := range forbidden {
		if strings.Contains(robots, bad) {
			t.Errorf("robots.txt must not contain %q", bad)
		}
	}
	if !strings.Contains(robots, "Disallow: /api/") {
		t.Errorf("robots.txt should disallow /api/ by default")
	}
}
