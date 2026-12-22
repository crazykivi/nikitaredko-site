package handlers

import (
	"bytes"
	"fmt"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"nikitaredko-backend/cache"
)

// Общий HTML-шаблон для тестов
const testHTMLTemplate = `<html><head>
<title>nikitaredko</title>
<meta name="description" content="Default" />
<meta property="og:title" content="Default" />
<meta property="og:description" content="Default" />
<meta property="og:url" content="Default" />
<meta property="og:type" content="website" />
<meta property="og:image" content="Default" />
</head><body></body></html>`

func TestInjectStaticSEO(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name           string
		path           string
		host           string
		meta           [2]string
		mustContain    []string
		mustNotContain []string
	}{
		{
			name: "about page with russian meta",
			path: "/about",
			host: "nikitaredko.ru",
			meta: [2]string{"Обо мне | Nikita Redko", "Кто я такой."},
			mustContain: []string{
				"Обо мне | Nikita Redko",
				"Кто я такой.",
				"http://nikitaredko.ru/about",
			},
			mustNotContain: []string{
				">nikitaredko<",
			},
		},
		{
			name: "uses page",
			path: "/uses",
			host: "example.com",
			meta: [2]string{"Uses | Nikita Redko", "Моё рабочее место."},
			mustContain: []string{
				"Uses | Nikita Redko",
				"Моё рабочее место.",
				"http://example.com/uses",
			},
			mustNotContain: []string{
				">nikitaredko<",
			},
		},
		{
			name: "replaces all old meta values",
			path: "/about",
			host: "test.ru",
			meta: [2]string{"New Title", "New Description"},
			mustContain: []string{
				"<title>New Title</title>",
				`<meta name="description" content="New Description" />`,
				`<meta property="og:title" content="New Title" />`,
				`<meta property="og:description" content="New Description" />`,
				`<meta property="og:url" content="http://test.ru/about" />`,
			},
			mustNotContain: []string{
				">nikitaredko<",
				`name="description" content="Default"`,
				`og:title" content="Default"`,
				`og:description" content="Default"`,
				`og:url" content="Default"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", tt.path, nil)
			c.Request.Host = tt.host

			result := string(injectStaticSEO([]byte(testHTMLTemplate), tt.meta, c))

			for _, substr := range tt.mustContain {
				if !strings.Contains(result, substr) {
					t.Errorf("result should contain %q\n\ngot: %s", substr, result)
				}
			}
			for _, substr := range tt.mustNotContain {
				if strings.Contains(result, substr) {
					t.Errorf("result should NOT contain %q\n\ngot: %s", substr, result)
				}
			}
		})
	}
}

func TestInjectArticleSEO(t *testing.T) {
	gin.SetMode(gin.TestMode)

	longExcerpt := strings.Repeat("а", 300)

	tests := []struct {
		name           string
		article        *Article
		host           string
		forwardedProto string
		mustContain    []string
		mustNotContain []string
	}{
		{
			name: "basic article with http",
			article: &Article{
				ID:          "abc123",
				Title:       "Тестовая статья",
				Excerpt:     "Краткое описание статьи.",
				PublishedAt: "2025-01-01T00:00:00Z",
			},
			host: "nikitaredko.ru",
			mustContain: []string{
				"Тестовая статья | Nikita Redko",
				"Краткое описание статьи.",
				`og:type" content="article"`,
				"application/ld+json",
				"http://nikitaredko.ru/articles/abc123",
			},
			mustNotContain: []string{
				">nikitaredko<",
			},
		},
		{
			name: "article with https via X-Forwarded-Proto",
			article: &Article{
				ID:          "secure-article",
				Title:       "Secure Article",
				Excerpt:     "Description.",
				PublishedAt: "2025-01-01T00:00:00Z",
			},
			host:           "nikitaredko.ru",
			forwardedProto: "https",
			mustContain: []string{
				"https://nikitaredko.ru/articles/secure-article",
				`<meta property="og:url" content="https://nikitaredko.ru/articles/secure-article" />`,
			},
			mustNotContain: []string{
				"http://nikitaredko.ru/articles/secure-article",
			},
		},
		{
			name: "truncates long excerpt to 200 chars",
			article: &Article{
				ID:          "long",
				Title:       "Long Article",
				Excerpt:     longExcerpt,
				PublishedAt: "2025-01-01T00:00:00Z",
			},
			host: "test.ru",
			mustNotContain: []string{
				longExcerpt,
			},
			mustContain: []string{
				strings.Repeat("а", 200) + "...",
			},
		},
		{
			name: "JSON-LD contains article schema",
			article: &Article{
				ID:          "jsonld-test",
				Title:       "JSON-LD Test",
				Excerpt:     "Test excerpt",
				PublishedAt: "2025-06-15T10:00:00Z",
			},
			host: "example.com",
			mustContain: []string{
				`"@type":"Article"`,
				`"headline":"JSON-LD Test"`,
				`"description":"Test excerpt"`,
				`"datePublished":"2025-06-15T10:00:00Z"`,
				`"@type":"Person"`,
				`"name":"Nikita Redko"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &ArticleHandler{}

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "/articles/"+tt.article.ID, nil)
			c.Request.Host = tt.host
			if tt.forwardedProto != "" {
				c.Request.Header.Set("X-Forwarded-Proto", tt.forwardedProto)
			}

			result := string(h.injectArticleSEO([]byte(testHTMLTemplate), tt.article, c))

			for _, substr := range tt.mustContain {
				if !strings.Contains(result, substr) {
					t.Errorf("result should contain %q\n\ngot: %s", substr, result)
				}
			}
			for _, substr := range tt.mustNotContain {
				if strings.Contains(result, substr) {
					t.Errorf("result should NOT contain %q\n\ngot: %s", substr, result)
				}
			}
		})
	}
}

func TestInjectArticleContent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	template := `<html><head></head><body><div id="app"></div><script type="module" src="/src/main.ts"></script></body></html>`

	t.Run("renders markdown inside app container", func(t *testing.T) {
		article := &Article{
			ID:          "abc123",
			Title:       "Тестовая <статья>",
			Content:     "# Заголовок\n\nПервый абзац.\n\n:::warning\nВнимание\n:::\n\n- пункт 1\n- пункт 2\n",
			PublishedAt: "2025-01-01T00:00:00Z",
			ReadTime:    5,
			Tags:        []string{"go", "vue"},
		}

		result := string(injectArticleContent([]byte(template), article))

		mustContain := []string{
			`<div id="app"><article class="article-static">`,
			`<h1>Тестовая &lt;статья&gt;</h1>`,
			`<time datetime="2025-01-01T00:00:00Z">2025-01-01T00:00:00Z</time>`,
			`5 мин чтения`,
			`<li>go</li>`,
			`<h1>Заголовок</h1>`,
			`<p>Первый абзац.</p>`,
			`<p>Внимание</p>`,
			`<li>пункт 1</li>`,
			`</article></div>`,
		}
		for _, substr := range mustContain {
			if !strings.Contains(result, substr) {
				t.Errorf("result should contain %q\n\ngot: %s", substr, result)
			}
		}

		if strings.Contains(result, ":::warning") || strings.Contains(result, ":::") {
			t.Errorf("container markers should be stripped\n\ngot: %s", result)
		}
	})

	t.Run("drops raw html from markdown", func(t *testing.T) {
		article := &Article{
			ID:      "xss",
			Title:   "XSS",
			Content: "Текст\n\n<script>alert(1)</script>\n",
		}

		result := string(injectArticleContent([]byte(template), article))
		if strings.Contains(result, "<script>alert(1)</script>") {
			t.Errorf("raw html should not be rendered\n\ngot: %s", result)
		}
	})

	t.Run("keeps html unchanged when app marker missing", func(t *testing.T) {
		article := &Article{ID: "abc", Title: "Title", Content: "Text"}
		input := `<html><body><div id="root"></div></body></html>`

		result := string(injectArticleContent([]byte(input), article))
		if result != input {
			t.Errorf("template without #app marker should be unchanged\n\ngot: %s", result)
		}
	})
}

func TestRenderAboutStaticHTML(t *testing.T) {
	resp := AboutResponse{
		Intro: "Первый абзац\n<script>alert(1)</script>",
		Facts: []AboutFact{
			{Value: "10+", Label: "лет опыта <b>"},
		},
		Career: []CareerStage{
			{
				Period:      "2020 — н.в.",
				Role:        "Разработчик <x>",
				Company:     "Company",
				Description: "Описание",
				Highlights:  []string{"Highlight &"},
			},
		},
		Stack: []StackGroup{
			{
				Title:       "Go",
				Description: "Desc",
				Items: []StackItem{
					{Name: "Go <lang>", Description: "Язык", URL: "https://go.dev"},
					{Name: "Evil", Description: "x", URL: "javascript:alert(1)"},
				},
			},
		},
		LastUpdated: "2025-01-01T00:00:00Z",
	}

	result := renderAboutStaticHTML(resp)

	mustContain := []string{
		`<main class="about-static">`,
		`<h1>Привет, я Никита</h1>`,
		`<p>Первый абзац</p>`,
		`&lt;script&gt;alert(1)&lt;/script&gt;`,
		`<time datetime="2025-01-01T00:00:00Z">2025-01-01T00:00:00Z</time>`,
		`<strong>10+</strong> — лет опыта &lt;b&gt;`,
		`<h3>Разработчик &lt;x&gt;</h3>`,
		`<li>Highlight &amp;</li>`,
		`<a href="https://go.dev" rel="noopener noreferrer">Go &lt;lang&gt;</a>`,
		`<li>Evil — x</li>`,
	}
	for _, substr := range mustContain {
		if !strings.Contains(result, substr) {
			t.Errorf("result should contain %q\n\ngot: %s", substr, result)
		}
	}

	mustNotContain := []string{
		"<script>alert(1)</script>",
		`href="javascript:`,
	}
	for _, substr := range mustNotContain {
		if strings.Contains(result, substr) {
			t.Errorf("result should NOT contain %q\n\ngot: %s", substr, result)
		}
	}
}

func TestRenderUsesStaticHTML(t *testing.T) {
	resp := UsesResponse{
		Categories: []UsesCategory{
			{
				Title:       "Железо <h>",
				Description: "Описание",
				Items: []UsesItem{
					{Name: "Mac", Description: "Ноутбук", URL: "https://apple.com"},
					{Name: "Evil", Description: "x", URL: "javascript:alert(1)"},
				},
			},
		},
		LastUpdated: "2025-02-02T00:00:00Z",
	}

	result := renderUsesStaticHTML(resp)

	mustContain := []string{
		`<main class="uses-static">`,
		`<h1>Что я использую</h1>`,
		`<time datetime="2025-02-02T00:00:00Z">2025-02-02T00:00:00Z</time>`,
		`<h2>Железо &lt;h&gt;</h2>`,
		`<a href="https://apple.com" rel="noopener noreferrer">Mac</a>`,
		`<h3>Evil</h3>`,
	}
	for _, substr := range mustContain {
		if !strings.Contains(result, substr) {
			t.Errorf("result should contain %q\n\ngot: %s", substr, result)
		}
	}

	mustNotContain := []string{
		"<h>Железо",
		`href="javascript:`,
	}
	for _, substr := range mustNotContain {
		if strings.Contains(result, substr) {
			t.Errorf("result should NOT contain %q\n\ngot: %s", substr, result)
		}
	}
}

func TestServeStaticPage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	template := `<html><head>
<title>nikitaredko</title>
<meta name="description" content="Default" />
</head><body><div id="app"></div></body></html>`

	h := &ArticleHandler{indexHTML: []byte(template)}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/about", nil)
	c.Request.Host = "nikitaredko.ru"

	h.serveStaticPage(c, `<main class="about-static"><h1>Привет</h1></main>`)

	result := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	for _, substr := range []string{
		`<title>Обо мне | Nikita Redko</title>`,
		`<div id="app"><main class="about-static"><h1>Привет</h1></main></div>`,
	} {
		if !strings.Contains(result, substr) {
			t.Errorf("result should contain %q\n\ngot: %s", substr, result)
		}
	}
}

func TestRenderArticlesListStaticHTML(t *testing.T) {
	articles := []Article{
		{
			ID:             "abc-123",
			Title:          "Первая <статья>",
			Excerpt:        "Краткое\nописание <b>",
			CreatedAt:      "2025-01-01T00:00:00Z",
			ReadTime:       5,
			Tags:           []string{"go", "vue <3"},
			CollectionName: "Dev",
		},
	}

	result := renderArticlesListStaticHTML(articles, len(articles), 1, articlesListPageSize, "")

	mustContain := []string{
		`<main class="articles-static">`,
		`<h1>Все статьи</h1>`,
		`<p>Всего: 1</p>`,
		`<a href="/articles/abc-123">Первая &lt;статья&gt;</a>`,
		`<time datetime="2025-01-01T00:00:00Z">2025-01-01</time>`,
		`Dev &middot; 5 мин чтения`,
		`<p>Краткое описание &lt;b&gt;</p>`,
		`<li>go</li>`,
		`<li>vue &lt;3</li>`,
	}
	for _, substr := range mustContain {
		if !strings.Contains(result, substr) {
			t.Errorf("result should contain %q\n\ngot: %s", substr, result)
		}
	}

	if strings.Contains(result, "<статья>") || strings.Contains(result, "<b>") {
		t.Errorf("raw html should be escaped\n\ngot: %s", result)
	}

	if strings.Contains(result, "articles-static-pagination") {
		t.Errorf("single page list should not contain pagination\n\ngot: %s", result)
	}

	t.Run("empty list", func(t *testing.T) {
		empty := renderArticlesListStaticHTML(nil, 0, 1, articlesListPageSize, "")
		if !strings.Contains(empty, "<p>Пока нет статей</p>") {
			t.Errorf("expected empty message, got: %s", empty)
		}
	})

	t.Run("empty filtered list", func(t *testing.T) {
		empty := renderArticlesListStaticHTML(nil, 0, 1, articlesListPageSize, "c1")
		if !strings.Contains(empty, "<h1>Статьи в категории</h1>") ||
			!strings.Contains(empty, "<p>В этой категории пока нет статей</p>") {
			t.Errorf("expected filtered empty message, got: %s", empty)
		}
	})

	t.Run("pagination links", func(t *testing.T) {
		pageArticles := []Article{{ID: "p2-item", Title: "Статья 11"}}
		paginated := renderArticlesListStaticHTML(pageArticles, 25, 2, articlesListPageSize, "")

		for _, substr := range []string{
			`<p>Всего: 25</p>`,
			`<p>Страница 2 из 3</p>`,
			`<a rel="prev" href="/articles">Назад</a>`,
			`<span aria-current="page">2</span>`,
			`<a href="/articles?page=3">3</a>`,
			`<a rel="next" href="/articles?page=3">Вперед</a>`,
			`<a href="/articles/p2-item">Статья 11</a>`,
		} {
			if !strings.Contains(paginated, substr) {
				t.Errorf("result should contain %q\n\ngot: %s", substr, paginated)
			}
		}
	})

	t.Run("pagination keeps collection", func(t *testing.T) {
		paginated := renderArticlesListStaticHTML([]Article{{ID: "x", Title: "X"}}, 30, 1, articlesListPageSize, "c1")

		for _, substr := range []string{
			`<p>Страница 1 из 3</p>`,
			`<a href="/articles?collection=c1&amp;page=2">2</a>`,
			`<a rel="next" href="/articles?collection=c1&amp;page=2">Вперед</a>`,
		} {
			if !strings.Contains(paginated, substr) {
				t.Errorf("result should contain %q\n\ngot: %s", substr, paginated)
			}
		}
		if strings.Contains(paginated, "rel=\"prev\"") {
			t.Errorf("first page should not contain prev link\n\ngot: %s", paginated)
		}
	})
}

func TestServeArticlesPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CACHE_TTL_MINUTES", "30")

	template := `<html><head>
<title>nikitaredko</title>
<meta name="description" content="Default" />
</head><body><div id="app"></div></body></html>`

	h := &ArticleHandler{
		cache:     cache.New(),
		indexHTML: []byte(template),
	}
	h.cache.Set("public_articles_processed", []Article{
		{ID: "aa", Title: "Первая", CollectionID: "c1", CollectionName: "Go"},
		{ID: "bb", Title: "Вторая", CollectionID: "c2", CollectionName: "Vue"},
	})

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/articles?collection=c1", nil)
	c.Request.Host = "nikitaredko.ru"

	h.ServeArticlesPage(c)

	result := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	for _, substr := range []string{
		`<title>Статьи | Nikita Redko</title>`,
		`<h1>Статьи в категории</h1>`,
		`<a href="/articles/aa">Первая</a>`,
	} {
		if !strings.Contains(result, substr) {
			t.Errorf("result should contain %q\n\ngot: %s", substr, result)
		}
	}
	if strings.Contains(result, `/articles/bb`) {
		t.Errorf("other collection article should be filtered out\n\ngot: %s", result)
	}
}

func TestServeArticlesPagePagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CACHE_TTL_MINUTES", "30")

	template := `<html><head>
<title>nikitaredko</title>
<meta name="description" content="Default" />
</head><body><div id="app"></div></body></html>`

	articles := make([]Article, 0, 25)
	for i := 1; i <= 25; i++ {
		articles = append(articles, Article{
			ID:    fmt.Sprintf("a%02d", i),
			Title: fmt.Sprintf("Статья %d", i),
		})
	}

	tests := []struct {
		name           string
		url            string
		mustContain    []string
		mustNotContain []string
	}{
		{
			name: "first page",
			url:  "/articles",
			mustContain: []string{
				`<p>Всего: 25</p>`,
				`<p>Страница 1 из 3</p>`,
				`<a href="/articles/a01">Статья 1</a>`,
				`<a rel="next" href="/articles?page=2">Вперед</a>`,
			},
			mustNotContain: []string{
				`/articles/a11"`,
				`rel="prev"`,
			},
		},
		{
			name: "second page",
			url:  "/articles?page=2",
			mustContain: []string{
				`<p>Страница 2 из 3</p>`,
				`<a rel="prev" href="/articles">Назад</a>`,
				`<a href="/articles/a11">Статья 11</a>`,
				`<a href="/articles/a20">Статья 20</a>`,
				`<a rel="next" href="/articles?page=3">Вперед</a>`,
			},
			mustNotContain: []string{
				`/articles/a01"`,
				`/articles/a21"`,
			},
		},
		{
			name: "out of range page clamped to last",
			url:  "/articles?page=99",
			mustContain: []string{
				`<p>Страница 3 из 3</p>`,
				`<a rel="prev" href="/articles?page=2">Назад</a>`,
				`<a href="/articles/a25">Статья 25</a>`,
			},
			mustNotContain: []string{
				`/articles/a20"`,
				`rel="next"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &ArticleHandler{
				cache:     cache.New(),
				indexHTML: []byte(template),
			}
			h.cache.Set("public_articles_processed", articles)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", tt.url, nil)
			c.Request.Host = "nikitaredko.ru"

			h.ServeArticlesPage(c)

			result := w.Body.String()
			if w.Code != 200 {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			for _, substr := range tt.mustContain {
				if !strings.Contains(result, substr) {
					t.Errorf("result should contain %q\n\ngot: %s", substr, result)
				}
			}
			for _, substr := range tt.mustNotContain {
				if strings.Contains(result, substr) {
					t.Errorf("result should NOT contain %q\n\ngot: %s", substr, result)
				}
			}
		})
	}
}

func TestIsHTTPURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{"https url", "https://example.com", true},
		{"http url", "http://example.com", true},
		{"ftp url", "ftp://example.com", false},
		{"protocol relative", "//example.com", false},
		{"no scheme", "example.com", false},
		{"uppercase scheme", "HTTPS://example.com", false},
		{"empty", "", false},
		{"javascript scheme", "javascript:alert(1)", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isHTTPURL(tt.raw); got != tt.want {
				t.Errorf("isHTTPURL(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestRenderArticleMarkdown(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantExact   string
		mustContain []string
		mustExclude []string
	}{
		{
			name:      "empty content",
			content:   "",
			wantExact: "",
		},
		{
			name:      "whitespace only",
			content:   "   \n\t ",
			wantExact: "",
		},
		{
			name:        "bold markdown",
			content:     "**bold**",
			mustContain: []string{"<strong>bold</strong>"},
		},
		{
			name:        "heading markdown",
			content:     "# Heading",
			mustContain: []string{"<h1>Heading</h1>"},
		},
		{
			name:        "markdown link",
			content:     "[x](https://example.com)",
			mustContain: []string{`<a href="https://example.com">x</a>`},
		},
		{
			name:        "raw html is omitted",
			content:     "<script>alert(1)</script>",
			mustContain: []string{"raw HTML omitted"},
			mustExclude: []string{"<script>alert"},
		},
		{
			name:        "container marker lines removed",
			content:     "::: note\ntext\n:::",
			mustContain: []string{"text"},
			mustExclude: []string{":::", "note"},
		},
		{
			name:        "hard wraps insert br",
			content:     "line1\nline2",
			mustContain: []string{"line1<br", "line2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := renderArticleMarkdown(tt.content)
			if tt.wantExact != "" || tt.content == "" || strings.TrimSpace(tt.content) == "" {
				if got != tt.wantExact {
					t.Errorf("renderArticleMarkdown() = %q, want %q", got, tt.wantExact)
				}
			}
			for _, substr := range tt.mustContain {
				if !strings.Contains(got, substr) {
					t.Errorf("result should contain %q, got %q", substr, got)
				}
			}
			for _, substr := range tt.mustExclude {
				if strings.Contains(got, substr) {
					t.Errorf("result should NOT contain %q, got %q", substr, got)
				}
			}
		})
	}
}

func TestServeFrontend(t *testing.T) {
	doServe := func(t *testing.T, h *ArticleHandler, path string) *httptest.ResponseRecorder {
		t.Helper()
		return performRequest(t, func(r *gin.Engine) {
			r.NoRoute(h.ServeFrontend)
		}, "GET", path, nil)
	}

	t.Run("empty index html returns 404", func(t *testing.T) {
		h := &ArticleHandler{}
		w := doServe(t, h, "/")
		if w.Code != 404 {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if strings.Contains(w.Body.String(), `<div id="app">`) {
			t.Errorf("404 body should not contain frontend markup: %q", w.Body.String())
		}
	})

	t.Run("plain path serves base html", func(t *testing.T) {
		h := &ArticleHandler{indexHTML: []byte(testIndexWithAppMarker)}
		w := doServe(t, h, "/some-path")
		if w.Code != 200 {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", cc)
		}
		if w.Body.String() != testIndexWithAppMarker {
			t.Errorf("body altered unexpectedly: %s", w.Body.String())
		}
	})

	t.Run("static pages get seo", func(t *testing.T) {
		tests := []struct {
			path      string
			wantTitle string
		}{
			{"/about", `<title>Обо мне | Nikita Redko</title>`},
			{"/uses", `<title>Uses | Nikita Redko</title>`},
			{"/articles", `<title>Статьи | Nikita Redko</title>`},
		}
		for _, tt := range tests {
			t.Run(tt.path, func(t *testing.T) {
				h := &ArticleHandler{indexHTML: []byte(testIndexWithAppMarker)}
				w := doServe(t, h, tt.path)
				if w.Code != 200 {
					t.Fatalf("status = %d, want 200", w.Code)
				}
				if !strings.Contains(w.Body.String(), tt.wantTitle) {
					t.Errorf("body should contain %q, body=%s", tt.wantTitle, w.Body.String())
				}
			})
		}
	})

	t.Run("article route injects seo and content", func(t *testing.T) {
		ch := newTestCache(t)
		ch.Set("public_articles_processed", []Article{{
			ID:             "aa",
			Title:          "Test Article",
			Excerpt:        "Desc",
			Content:        "**hi**",
			CreatedAt:      "2025-01-01T00:00:00Z",
			PublishedAt:    "2025-01-02T00:00:00Z",
			ReadTime:       1,
			Tags:           []string{"go"},
			CollectionName: "Blog",
		}})
		h := &ArticleHandler{indexHTML: []byte(testIndexWithAppMarker), cache: ch}
		w := doServe(t, h, "/articles/aa")
		if w.Code != 200 {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		body := w.Body.String()
		for _, substr := range []string{
			`<title>Test Article | Nikita Redko</title>`,
			`<article class="article-static">`,
			`<strong>hi</strong>`,
			`content="http://example.com/api/og/aa"`,
		} {
			if !strings.Contains(body, substr) {
				t.Errorf("body should contain %q\n\nbody=%s", substr, body)
			}
		}
	})

	t.Run("unknown article serves base html", func(t *testing.T) {
		ch := newTestCache(t)
		ch.Set("public_articles_processed", []Article{})
		h := &ArticleHandler{indexHTML: []byte(testIndexWithAppMarker), cache: ch}
		w := doServe(t, h, "/articles/unknown")
		if w.Code != 200 {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		body := w.Body.String()
		if body != testIndexWithAppMarker {
			t.Errorf("body should be unchanged, body=%s", body)
		}
	})
}

func TestValidateSEOTemplate(t *testing.T) {
	var buf bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(oldWriter)
	})

	ValidateSEOTemplate([]byte("<html></html>"))
	if !strings.Contains(buf.String(), "missing SEO patterns") {
		t.Errorf("expected missing patterns warning, log=%q", buf.String())
	}

	buf.Reset()
	ValidateSEOTemplate([]byte(testHTMLTemplate))
	if !strings.Contains(buf.String(), "validated: all") {
		t.Errorf("expected validated log, log=%q", buf.String())
	}
}

func TestSEORegexMatchRealIndexHTML(t *testing.T) {
	content, err := os.ReadFile("../../index.html")
	if err != nil {
		t.Skipf("index.html not found at ../../index.html, skipping: %v", err)
	}

	for _, r := range seoRegexes {
		if !r.re.Match(content) {
			t.Errorf("SEO regex %q does not match real index.html — update the regex or the template", r.name)
		}
	}
}
