package handlers

import (
	"bytes"
	"encoding/json"
	"html"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
)

var (
	reTitle    = regexp.MustCompile(`<title>[^<]*</title>`)
	reMetaDesc = regexp.MustCompile(`<meta name="description" content="[^"]*"[^>]*/?>`)
	reOgTitle  = regexp.MustCompile(`<meta property="og:title" content="[^"]*"[^>]*/?>`)
	reOgDesc   = regexp.MustCompile(`<meta property="og:description" content="[^"]*"[^>]*/?>`)
	reOgURL    = regexp.MustCompile(`<meta property="og:url" content="[^"]*"[^>]*/?>`)
	reOgType   = regexp.MustCompile(`<meta property="og:type" content="[^"]*"[^>]*/?>`)
	reOgImage  = regexp.MustCompile(`<meta property="og:image" content="[^"]*"[^>]*/?>`)
	seoRegexes = []struct {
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
	"/about": {"Обо мне | Nikita Redko", "Кто я такой: карьерный путь, технологии и факты."},
	"/uses":  {"Uses | Nikita Redko", "Моё рабочее место: железо, софт и инструменты."},
}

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
	s = reOgImage.ReplaceAllString(s, `<meta property="og:image" content="`+esc(scheme+"://"+host+"/api/og/"+a.ID)+`" />`)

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

	c.Data(http.StatusOK, "text/html; charset=utf-8", body)
}

func isHTTPURL(raw string) bool {
	return strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://")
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

	return []byte(s)
}
