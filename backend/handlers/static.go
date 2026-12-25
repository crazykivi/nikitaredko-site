package handlers

import (
	"bytes"
	"encoding/json"
	"html"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
)

// Regexes для prerender-инъекции SEO-тегов. Они устойчивы к порядку
// атрибутов и наличию/отсутствию content: матчится любой <meta> с нужным
// name/property. \s (а не \b) перед name/property исключает ложные срабатывания
// на data-name и подобных атрибутах. Замена всегда подставляет канонический тег.
// Полный SSR/SSG — долгосрочная альтернатива этому regex-подходу.
var (
	reTitle    = regexp.MustCompile(`<title>[^<]*</title>`)
	reMetaDesc = regexp.MustCompile(`<meta[^>]*\sname="description"[^>]*>`)
	reOgTitle  = regexp.MustCompile(`<meta[^>]*\sproperty="og:title"[^>]*>`)
	reOgDesc   = regexp.MustCompile(`<meta[^>]*\sproperty="og:description"[^>]*>`)
	reOgURL    = regexp.MustCompile(`<meta[^>]*\sproperty="og:url"[^>]*>`)
	reOgType   = regexp.MustCompile(`<meta[^>]*\sproperty="og:type"[^>]*>`)
	reOgImage  = regexp.MustCompile(`<meta[^>]*\sproperty="og:image"[^>]*>`)

	reCanonical     = regexp.MustCompile(`<link[^>]*\srel="canonical"[^>]*>`)
	reOgImageWidth  = regexp.MustCompile(`<meta[^>]*\sproperty="og:image:width"[^>]*>`)
	reOgImageHeight = regexp.MustCompile(`<meta[^>]*\sproperty="og:image:height"[^>]*>`)
	reOgLocale      = regexp.MustCompile(`<meta[^>]*\sproperty="og:locale"[^>]*>`)
	reTwitterCard   = regexp.MustCompile(`<meta[^>]*\sname="twitter:card"[^>]*>`)
	reTwitterTitle  = regexp.MustCompile(`<meta[^>]*\sname="twitter:title"[^>]*>`)
	reTwitterDesc   = regexp.MustCompile(`<meta[^>]*\sname="twitter:description"[^>]*>`)
	reTwitterImage  = regexp.MustCompile(`<meta[^>]*\sname="twitter:image"[^>]*>`)
	seoRegexes      = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"title", reTitle},
		{"meta_desc", reMetaDesc},
		{"og_title", reOgTitle},
		{"og_desc", reOgDesc},
		{"og_url", reOgURL},
		{"og_type", reOgType},
		{"og_image", reOgImage},
	}
)

const appMountMarker = `<div id="app"></div>`

// replaceOrAppendTag заменяет тег по regex, а если его нет в шаблоне —
// добавляет перед </head>, чтобы prerender не терял социальные метаданные.
func replaceOrAppendTag(s string, re *regexp.Regexp, tag string) string {
	if re.MatchString(s) {
		return re.ReplaceAllStringFunc(s, func(string) string { return tag })
	}
	return strings.Replace(s, "</head>", tag+"\n</head>", 1)
}

// Содержимое Outline рендерится на сервере для краулеров и AI-агентов,
// которые не выполняют JS. Vue при монтировании очищает #app и заменяет его.
var (
	staticMarkdown = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(goldmarkhtml.WithHardWraps()),
	)
	reContainerMarker = regexp.MustCompile(`(?m)^:::(?:\s*[A-Za-z-]+)?\s*$`)
)

var staticPagesSEO = map[string][2]string{
	"/about":    {"Обо мне | Nikita Redko", "Кто я такой: карьерный путь, технологии и факты."},
	"/uses":     {"Uses | Nikita Redko", "Моё рабочее место: железо, софт и инструменты."},
	"/articles": {"Статьи | Nikita Redko", "Статьи о разработке, архитектуре и инструментах."},
}

// htmlCacheControl — HTML-оболочка и prerender-страницы генерируются динамически
// (SEO-инъекции, состав статей), поэтому кэш должен перезапрашиваться у сервера.
const htmlCacheControl = "no-cache"

func (h *ArticleHandler) ServeFrontend(c *gin.Context) {
	if len(h.indexHTML) == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	body := make([]byte, len(h.indexHTML))
	copy(body, h.indexHTML)

	path := c.Request.URL.Path
	if strings.HasPrefix(path, "/articles/") {
		id := strings.TrimPrefix(path, "/articles/")
		if article, ok := h.GetPublicArticle(id); ok {
			body = h.injectArticleSEO(body, article, c)
			body = injectArticleContent(body, article)
		}
	} else if meta, ok := staticPagesSEO[path]; ok {
		body = injectStaticSEO(body, meta, c)
	}

	c.Header("Cache-Control", htmlCacheControl)
	c.Data(http.StatusOK, "text/html; charset=utf-8", body)
}

func ValidateSEOTemplate(htmlContent []byte) {
	missing := []string{}
	for _, r := range seoRegexes {
		if !r.re.Match(htmlContent) {
			missing = append(missing, r.name)
		}
	}
	if len(missing) > 0 {
		log.Printf("[SEO] WARNING: index.html missing SEO patterns: %v — regex replacement will be silently skipped for these tags", missing)
	} else {
		log.Printf("[SEO] index.html validated: all %d SEO patterns found", len(seoRegexes))
	}
}

func (h *ArticleHandler) injectArticleSEO(htmlBody []byte, a *Article, c *gin.Context) []byte {
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := c.Request.Host
	pageURL := scheme + "://" + host + "/articles/" + a.ID

	title := a.Title + " | Nikita Redko"
	desc := strings.TrimSpace(strings.ReplaceAll(a.Excerpt, "\n", " "))
	if r := []rune(desc); len(r) > 200 {
		desc = string(r[:200]) + "..."
	}
	esc := html.EscapeString

	s := string(htmlBody)
	s = reTitle.ReplaceAllString(s, "<title>"+esc(title)+"</title>")
	s = reMetaDesc.ReplaceAllString(s, `<meta name="description" content="`+esc(desc)+`" />`)
	s = reOgTitle.ReplaceAllString(s, `<meta property="og:title" content="`+esc(title)+`" />`)
	s = reOgDesc.ReplaceAllString(s, `<meta property="og:description" content="`+esc(desc)+`" />`)
	s = reOgURL.ReplaceAllString(s, `<meta property="og:url" content="`+esc(pageURL)+`" />`)
	s = reOgType.ReplaceAllString(s, `<meta property="og:type" content="article" />`)
	ogImageURL := scheme + "://" + host + "/api/og/" + a.ID
	s = reOgImage.ReplaceAllString(s, `<meta property="og:image" content="`+esc(ogImageURL)+`" />`)
	s = replaceOrAppendTag(s, reCanonical, `<link rel="canonical" href="`+esc(pageURL)+`" />`)
	s = replaceOrAppendTag(s, reOgImageWidth, `<meta property="og:image:width" content="1200" />`)
	s = replaceOrAppendTag(s, reOgImageHeight, `<meta property="og:image:height" content="630" />`)
	s = replaceOrAppendTag(s, reOgLocale, `<meta property="og:locale" content="ru_RU" />`)
	s = replaceOrAppendTag(s, reTwitterCard, `<meta name="twitter:card" content="summary_large_image" />`)
	s = replaceOrAppendTag(s, reTwitterTitle, `<meta name="twitter:title" content="`+esc(title)+`" />`)
	s = replaceOrAppendTag(s, reTwitterDesc, `<meta name="twitter:description" content="`+esc(desc)+`" />`)
	s = replaceOrAppendTag(s, reTwitterImage, `<meta name="twitter:image" content="`+esc(ogImageURL)+`" />`)

	ld, _ := json.Marshal(map[string]interface{}{
		"@context":         "https://schema.org",
		"@type":            "Article",
		"headline":         a.Title,
		"description":      desc,
		"datePublished":    a.PublishedAt,
		"author":           map[string]string{"@type": "Person", "name": "Nikita Redko"},
		"mainEntityOfPage": pageURL,
	})
	s = strings.Replace(s, "</head>",
		"<script type=\"application/ld+json\">"+string(ld)+"</script>\n</head>", 1)

	return []byte(s)
}

func injectArticleContent(htmlBody []byte, a *Article) []byte {
	if a == nil {
		return htmlBody
	}
	return injectPageContent(htmlBody, renderArticleStaticHTML(a))
}

func injectPageContent(htmlBody []byte, innerHTML string) []byte {
	if innerHTML == "" || !bytes.Contains(htmlBody, []byte(appMountMarker)) {
		return htmlBody
	}
	return bytes.Replace(htmlBody,
		[]byte(appMountMarker),
		[]byte(`<div id="app">`+innerHTML+`</div>`),
		1)
}

func (h *ArticleHandler) serveStaticPage(c *gin.Context, contentHTML string) {
	if len(h.indexHTML) == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	body := make([]byte, len(h.indexHTML))
	copy(body, h.indexHTML)

	if meta, ok := staticPagesSEO[c.Request.URL.Path]; ok {
		body = injectStaticSEO(body, meta, c)
	}
	body = injectPageContent(body, contentHTML)

	c.Header("Cache-Control", htmlCacheControl)
	c.Data(http.StatusOK, "text/html; charset=utf-8", body)
}

func isHTTPURL(raw string) bool {
	return strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://")
}

// Количество статей на странице списка — должно совпадать с limit во фронте.
const articlesListPageSize = 10

// ServeArticlesPage отдаёт список статей в HTML для краулеров и AI-агентов.
func (h *ArticleHandler) ServeArticlesPage(c *gin.Context) {
	articles, err := h.getPublicArticles()
	if err != nil {
		h.ServeFrontend(c)
		return
	}

	collectionID := c.Query("collection")
	filtered := make([]Article, 0, len(articles))
	for _, article := range articles {
		if collectionID != "" && article.CollectionID != collectionID {
			continue
		}
		filtered = append(filtered, article)
	}

	total := len(filtered)
	page := 1
	if parsed, err := strconv.Atoi(c.Query("page")); err == nil && parsed > 1 {
		page = parsed
	}
	totalPages := (total + articlesListPageSize - 1) / articlesListPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}

	start := (page - 1) * articlesListPageSize
	if start > total {
		start = total
	}
	end := start + articlesListPageSize
	if end > total {
		end = total
	}

	h.serveStaticPage(c, renderArticlesListStaticHTML(filtered[start:end], total, page, articlesListPageSize, collectionID))
}

func renderArticlesListStaticHTML(articles []Article, total, page, pageSize int, collectionID string) string {
	esc := html.EscapeString
	filtered := collectionID != ""
	if pageSize < 1 {
		pageSize = articlesListPageSize
	}
	if page < 1 {
		page = 1
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
		if page > totalPages {
			page = totalPages
		}
	}

	pageURL := func(p int) string {
		query := url.Values{}
		if collectionID != "" {
			query.Set("collection", collectionID)
		}
		if p > 1 {
			query.Set("page", strconv.Itoa(p))
		}
		if len(query) == 0 {
			return "/articles"
		}
		return "/articles?" + query.Encode()
	}

	var b strings.Builder

	b.WriteString(`<main class="articles-static">`)
	if filtered {
		b.WriteString(`<h1>Статьи в категории</h1>`)
	} else {
		b.WriteString(`<h1>Все статьи</h1>`)
	}

	if total == 0 {
		if filtered {
			b.WriteString(`<p>В этой категории пока нет статей</p>`)
		} else {
			b.WriteString(`<p>Пока нет статей</p>`)
		}
		b.WriteString(`</main>`)
		return b.String()
	}

	b.WriteString(`<p>Всего: `)
	b.WriteString(strconv.Itoa(total))
	b.WriteString(`</p>`)
	if totalPages > 1 {
		b.WriteString(`<p>Страница `)
		b.WriteString(strconv.Itoa(page))
		b.WriteString(` из `)
		b.WriteString(strconv.Itoa(totalPages))
		b.WriteString(`</p>`)
	}
	b.WriteString(`<ul class="articles-static-list">`)

	for _, article := range articles {
		b.WriteString(`<li><article>`)
		b.WriteString(`<h2><a href="/articles/`)
		b.WriteString(esc(url.PathEscape(article.ID)))
		b.WriteString(`">`)
		b.WriteString(esc(article.Title))
		b.WriteString(`</a></h2>`)

		var meta []string
		date := article.CreatedAt
		if date == "" {
			date = article.PublishedAt
		}
		if date != "" {
			displayDate := date
			if idx := strings.Index(displayDate, "T"); idx > 0 {
				displayDate = displayDate[:idx]
			}
			meta = append(meta, `<time datetime="`+esc(date)+`">`+esc(displayDate)+`</time>`)
		}
		if article.CollectionName != "" {
			meta = append(meta, esc(article.CollectionName))
		}
		if article.ReadTime > 0 {
			meta = append(meta, strconv.Itoa(article.ReadTime)+" мин чтения")
		}
		if len(meta) > 0 {
			b.WriteString(`<p class="article-meta">`)
			b.WriteString(strings.Join(meta, " &middot; "))
			b.WriteString(`</p>`)
		}

		if excerpt := strings.Join(strings.Fields(article.Excerpt), " "); excerpt != "" {
			b.WriteString(`<p>`)
			b.WriteString(esc(excerpt))
			b.WriteString(`</p>`)
		}

		if len(article.Tags) > 0 {
			b.WriteString(`<ul class="article-tags">`)
			for _, tag := range article.Tags {
				b.WriteString(`<li>`)
				b.WriteString(esc(tag))
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ul>`)
		}

		b.WriteString(`</article></li>`)
	}

	b.WriteString(`</ul>`)

	if totalPages > 1 {
		b.WriteString(`<nav class="articles-static-pagination" aria-label="Страницы">`)
		if page > 1 {
			b.WriteString(`<a rel="prev" href="` + esc(pageURL(page-1)) + `">Назад</a>`)
		}
		lastWasGap := false
		for i := 1; i <= totalPages; i++ {
			if i != 1 && i != totalPages && (i < page-2 || i > page+2) {
				if !lastWasGap {
					b.WriteString(`<span>…</span>`)
					lastWasGap = true
				}
				continue
			}
			lastWasGap = false
			if i == page {
				b.WriteString(`<span aria-current="page">` + strconv.Itoa(i) + `</span>`)
			} else {
				b.WriteString(`<a href="` + esc(pageURL(i)) + `">` + strconv.Itoa(i) + `</a>`)
			}
		}
		if page < totalPages {
			b.WriteString(`<a rel="next" href="` + esc(pageURL(page+1)) + `">Вперед</a>`)
		}
		b.WriteString(`</nav>`)
	}

	b.WriteString(`</main>`)
	return b.String()
}

func renderArticleStaticHTML(a *Article) string {
	esc := html.EscapeString
	var b strings.Builder

	b.WriteString(`<article class="article-static">`)
	b.WriteString(`<h1>` + esc(a.Title) + `</h1>`)

	var meta []string
	date := a.PublishedAt
	if date == "" {
		date = a.CreatedAt
	}
	if date != "" {
		meta = append(meta, `<time datetime="`+esc(date)+`">`+esc(date)+`</time>`)
	}
	if a.ReadTime > 0 {
		meta = append(meta, strconv.Itoa(a.ReadTime)+" мин чтения")
	}
	if len(meta) > 0 {
		b.WriteString(`<p class="article-meta">` + strings.Join(meta, " &bull; ") + `</p>`)
	}

	if len(a.Tags) > 0 {
		b.WriteString(`<ul class="article-tags">`)
		for _, tag := range a.Tags {
			b.WriteString(`<li>` + esc(tag) + `</li>`)
		}
		b.WriteString(`</ul>`)
	}

	b.WriteString(`<div class="article-body">`)
	b.WriteString(renderArticleMarkdown(a.Content))
	b.WriteString(`</div></article>`)

	return b.String()
}

func renderArticleMarkdown(content string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}

	cleaned := reContainerMarker.ReplaceAllString(content, "")
	var buf bytes.Buffer
	if err := staticMarkdown.Convert([]byte(cleaned), &buf); err != nil {
		return ""
	}
	return buf.String()
}

func injectStaticSEO(htmlBody []byte, meta [2]string, c *gin.Context) []byte {
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	pageURL := scheme + "://" + c.Request.Host + c.Request.URL.Path

	s := string(htmlBody)
	s = reTitle.ReplaceAllString(s, "<title>"+html.EscapeString(meta[0])+"</title>")
	s = reMetaDesc.ReplaceAllString(s, `<meta name="description" content="`+html.EscapeString(meta[1])+`" />`)
	s = reOgTitle.ReplaceAllString(s, `<meta property="og:title" content="`+html.EscapeString(meta[0])+`" />`)
	s = reOgDesc.ReplaceAllString(s, `<meta property="og:description" content="`+html.EscapeString(meta[1])+`" />`)
	s = reOgURL.ReplaceAllString(s, `<meta property="og:url" content="`+html.EscapeString(pageURL)+`" />`)
	s = replaceOrAppendTag(s, reCanonical, `<link rel="canonical" href="`+html.EscapeString(pageURL)+`" />`)
	s = replaceOrAppendTag(s, reOgImageWidth, `<meta property="og:image:width" content="1200" />`)
	s = replaceOrAppendTag(s, reOgImageHeight, `<meta property="og:image:height" content="630" />`)
	s = replaceOrAppendTag(s, reOgLocale, `<meta property="og:locale" content="ru_RU" />`)
	s = replaceOrAppendTag(s, reTwitterCard, `<meta name="twitter:card" content="summary_large_image" />`)
	s = replaceOrAppendTag(s, reTwitterTitle, `<meta name="twitter:title" content="`+html.EscapeString(meta[0])+`" />`)
	s = replaceOrAppendTag(s, reTwitterDesc, `<meta name="twitter:description" content="`+html.EscapeString(meta[1])+`" />`)

	return []byte(s)
}
