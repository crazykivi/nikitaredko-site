package handlers

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/gin-gonic/gin"
)

type RSSItem struct {
	Title       string
	Link        string
	Description string
	PubDate     string
	GUID        string
}

type RSSData struct {
	Title       string
	Link        string
	Description string
	LastBuild   string
	Items       []RSSItem
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func xmlCDATA(s string) string {
	return strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>")
}

const maxFeedHostVariants = 8
const rssTemplateSrc = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>{{xmlEscape .Title}}</title>
    <link>{{xmlEscape .Link}}</link>
    <description>{{xmlEscape .Description}}</description>
    <lastBuildDate>{{xmlEscape .LastBuild}}</lastBuildDate>
    <atom:link href="{{xmlEscape .Link}}/api/rss.xml" rel="self" type="application/rss+xml"/>
    {{range .Items}}
    <item>
      <title><![CDATA[{{xmlCDATA .Title}}]]></title>
      <link>{{xmlEscape .Link}}</link>
      <description><![CDATA[{{xmlCDATA .Description}}]]></description>
      {{if .PubDate}}<pubDate>{{xmlEscape .PubDate}}</pubDate>{{end}}
      <guid isPermaLink="false">{{xmlEscape .GUID}}</guid>
    </item>
    {{end}}
  </channel>
</rss>`

var rssTmpl = template.Must(template.New("rss").Funcs(template.FuncMap{
	"xmlEscape": xmlEscape,
	"xmlCDATA":  xmlCDATA,
}).Parse(rssTemplateSrc))

// siteBaseURL возвращает канонический URL сайта для фидов. Переменная окружения
// SITE_URL имеет приоритет (единый канонический URL для всех хостов); иначе —
// схема и хост запроса (фолбэк для локальной разработки и нескольких доменов).
func siteBaseURL(c *gin.Context) string {
	if u := strings.TrimRight(strings.TrimSpace(os.Getenv("SITE_URL")), "/"); u != "" {
		return u
	}
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, c.Request.Host)
}

// feedCacheKeySuffix изолирует кэш фидов по хосту, когда SITE_URL не задан:
// фид, собранный для одного хоста, не отдаётся другому хосту. При заданном
// SITE_URL канонический URL общий, поэтому ключ глобальный.
func feedCacheKeySuffix(c *gin.Context) string {
	if strings.TrimSpace(os.Getenv("SITE_URL")) != "" {
		return ""
	}
	return ":" + c.Request.Host
}

func (h *ArticleHandler) feedCacheKey(c *gin.Context, base string) (string, bool) {
	if strings.TrimSpace(os.Getenv("SITE_URL")) != "" {
		return base, true
	}
	host := c.Request.Host
	key := base + ":" + host
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	if h.feedHosts == nil {
		h.feedHosts = make(map[string]time.Time)
	}
	if _, ok := h.feedHosts[host]; !ok && len(h.feedHosts) >= maxFeedHostVariants {
		var oldestHost string
		var oldestTime time.Time
		for k, t := range h.feedHosts {
			if oldestHost == "" || t.Before(oldestTime) {
				oldestHost, oldestTime = k, t
			}
		}
		delete(h.feedHosts, oldestHost)
		h.cache.Evict("rss_feed:" + oldestHost)
		h.cache.Evict("sitemap_feed:" + oldestHost)
	}
	h.feedHosts[host] = h.currentTime()
	return key, true
}

func (h *ArticleHandler) GetRSS(c *gin.Context) {
	cacheKey, cacheable := h.feedCacheKey(c, "rss_feed")

	if cacheable {
		if cached, found := h.cache.Get(cacheKey); found {
			if s, ok := cached.(string); ok {
				log.Printf("[Cache] HIT: %s", cacheKey)
				c.Header("Content-Type", "application/xml; charset=utf-8")
				c.String(http.StatusOK, s)
				return
			}
			log.Printf("[Cache] CORRUPTED: %s (type %T), deleting", cacheKey, cached)
			h.cache.Delete(cacheKey)
		}
	}

	log.Printf("[Cache] MISS: %s", cacheKey)
	baseURL := siteBaseURL(c)

	collectionsMap, err := h.fetchCollectionsMap()
	if err != nil {
		c.XML(http.StatusInternalServerError, gin.H{"error": "Failed to fetch collections"})
		return
	}

	docs, err := h.fetchAllDocs()
	if err != nil {
		c.XML(http.StatusInternalServerError, gin.H{"error": "Failed to fetch articles"})
		return
	}

	var articles []Article
	for _, doc := range docs {
		if h.isHidden(doc) {
			continue
		}
		coll, ok := collectionsMap[doc.CollectionID]
		if !ok || !h.isCollectionAllowed(coll.Name) {
			continue
		}
		article := h.mapToArticle(doc, coll.Name, 0)
		article.Content = ""
		articles = append(articles, article)
	}

	sort.Slice(articles, func(i, j int) bool {
		return articles[i].CreatedAt > articles[j].CreatedAt
	})

	limit := 20
	if len(articles) > limit {
		articles = articles[:limit]
	}

	var items []RSSItem
	for _, article := range articles {
		link := fmt.Sprintf("%s/articles/%s", baseURL, article.ID)
		items = append(items, RSSItem{
			Title:       article.Title,
			Link:        link,
			Description: article.Excerpt,
			PubDate:     parseDateForRSS(article.CreatedAt),
			GUID:        article.ID,
		})
	}

	siteTitle := os.Getenv("SITE_TITLE")
	if siteTitle == "" {
		siteTitle = "Nikita Redko - Блог"
	}

	siteDesc := os.Getenv("SITE_DESCRIPTION")
	if siteDesc == "" {
		siteDesc = "Блог Никиты Редко: статьи о разработке, проектах, мыслях вслух и всём подряд."
	}

	data := RSSData{
		Title:       siteTitle,
		Link:        baseURL,
		Description: siteDesc,
		LastBuild:   time.Now().UTC().Format(time.RFC1123Z),
		Items:       items,
	}

	var buf strings.Builder
	if err := rssTmpl.Execute(&buf, data); err != nil {
		c.XML(http.StatusInternalServerError, gin.H{"error": "Failed to execute template"})
		return
	}

	rssXML := buf.String()
	if cacheable {
		h.cache.Set(cacheKey, rssXML)
	}

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.String(http.StatusOK, rssXML)
}

// parseDateForRSS форматирует дату для pubDate. При битом вводе возвращает
// пустую строку (pubDate опускается), а не фейковую «текущую» дату.
func parseDateForRSS(dateStr string) string {
	t, err := time.Parse(time.RFC3339, dateStr)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC1123Z)
}
