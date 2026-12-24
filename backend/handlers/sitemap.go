package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/gin-gonic/gin"
)

type SitemapURL struct {
	Loc        string
	LastMod    string
	ChangeFreq string
	Priority   string
}

type SitemapData struct {
	URLs []SitemapURL
}

const sitemapTemplateSrc = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
{{range .URLs}}
  <url>
    <loc>{{xmlEscape .Loc}}</loc>
    {{if .LastMod}}<lastmod>{{.LastMod}}</lastmod>{{end}}
    <changefreq>{{.ChangeFreq}}</changefreq>
    <priority>{{.Priority}}</priority>
  </url>
{{end}}
</urlset>`

var sitemapTmpl = template.Must(template.New("sitemap").Funcs(template.FuncMap{
	"xmlEscape": xmlEscape,
}).Parse(sitemapTemplateSrc))

func (h *ArticleHandler) GetSitemap(c *gin.Context) {
	cacheKey, cacheable := h.feedCacheKey(c, "sitemap_feed")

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

	var urls []SitemapURL

	// Статические страницы не имеют достоверной даты изменения — lastmod опускается
	// (поле необязательное в протоколе sitemap), вместо фейкового time.Now().
	urls = append(urls, SitemapURL{
		Loc:        baseURL + "/",
		ChangeFreq: "daily",
		Priority:   "1.0",
	})
	urls = append(urls, SitemapURL{
		Loc:        baseURL + "/articles",
		ChangeFreq: "daily",
		Priority:   "0.9",
	})
	urls = append(urls, SitemapURL{
		Loc:        baseURL + "/about",
		ChangeFreq: "monthly",
		Priority:   "0.7",
	})
	urls = append(urls, SitemapURL{
		Loc:        baseURL + "/uses",
		ChangeFreq: "monthly",
		Priority:   "0.6",
	})

	type articleEntry struct {
		id         string
		recencyKey string
	}
	var articles []articleEntry

	for _, doc := range docs {
		if h.isHidden(doc) {
			continue
		}
		coll, ok := collectionsMap[doc.CollectionID]
		if !ok || !h.isCollectionAllowed(coll.Name) {
			continue
		}
		articles = append(articles, articleEntry{
			id:         doc.ID,
			recencyKey: documentRecencyKey(doc),
		})
	}

	sort.Slice(articles, func(i, j int) bool {
		return articles[i].recencyKey > articles[j].recencyKey
	})

	for _, article := range articles {
		lastMod := parseDateForSitemap(article.recencyKey)
		urls = append(urls, SitemapURL{
			Loc:        fmt.Sprintf("%s/articles/%s", baseURL, article.id),
			LastMod:    lastMod,
			ChangeFreq: "weekly",
			Priority:   "0.8",
		})
	}

	data := SitemapData{URLs: urls}

	var buf strings.Builder
	if err := sitemapTmpl.Execute(&buf, data); err != nil {
		c.XML(http.StatusInternalServerError, gin.H{"error": "Failed to execute template"})
		return
	}

	sitemapXML := buf.String()
	if cacheable {
		h.cache.Set(cacheKey, sitemapXML)
	}
	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.String(http.StatusOK, sitemapXML)
}

// parseDateForSitemap форматирует дату для lastmod. При битом вводе возвращает
// пустую строку (lastmod опускается), а не фейковую «сегодняшнюю» дату.
func parseDateForSitemap(dateStr string) string {
	t, err := time.Parse(time.RFC3339, dateStr)
	if err != nil {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}
