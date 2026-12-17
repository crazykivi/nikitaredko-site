package handlers

import (
	"context"
	"errors"
	"html"
	"log"
	"net/http"
	"os"
	"strings"

	json "github.com/goccy/go-json"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"nikitaredko-backend/cache"

	"github.com/gin-gonic/gin"
)

type UsesItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url,omitempty"`
}

type UsesCategory struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Items       []UsesItem `json:"items"`
}

type UsesResponse struct {
	Categories  []UsesCategory `json:"categories"`
	LastUpdated string         `json:"lastUpdated"`
}

type UsesHandler struct {
	articleHandler *ArticleHandler
	cache          *cache.Cache
}

func NewUsesHandler(articleHandler *ArticleHandler, cacheManager *cache.Cache) *UsesHandler {
	return &UsesHandler{
		articleHandler: articleHandler,
		cache:          cacheManager,
	}
}

var errUsesNotFound = errors.New("Uses page not found in Outline")

func (h *UsesHandler) loadUses(ctx context.Context) (UsesResponse, error) {
	cacheKey := "uses_page"
	if cached, found := h.cache.Get(cacheKey); found {
		if response, ok := cached.(UsesResponse); ok {
			log.Printf("[Cache] HIT: %s", cacheKey)
			return response, nil
		}
		h.cache.Delete(cacheKey)
	}
	log.Printf("[Cache] MISS: %s", cacheKey)

	usesDocID := os.Getenv("USES_DOCUMENT_ID")

	var content string
	var updatedAt string

	if usesDocID != "" {
		body := map[string]interface{}{"id": usesDocID}
		data, err := h.articleHandler.callOutlineAPI(ctx, "/api/documents.info", body)
		if err != nil {
			return UsesResponse{}, errors.New("failed to fetch uses document")
		}
		var doc OutlineDocument
		if err := json.Unmarshal(data, &doc); err == nil {
			content = doc.Text
			if content == "" {
				content = doc.Content
			}
			updatedAt = doc.UpdatedAt
		}
	} else {
		docs, err := h.articleHandler.fetchAllDocs()
		if err != nil {
			return UsesResponse{}, errors.New("failed to fetch documents")
		}
		for _, doc := range docs {
			if strings.EqualFold(doc.Title, "Uses") || strings.EqualFold(doc.Title, "Setup") {
				content = doc.Text
				if content == "" {
					content = doc.Content
				}
				updatedAt = doc.UpdatedAt
				break
			}
		}
	}

	if content == "" {
		return UsesResponse{}, errUsesNotFound
	}

	response := UsesResponse{
		Categories:  parseUsesMarkdown(content),
		LastUpdated: updatedAt,
	}

	h.cache.Set(cacheKey, response)
	return response, nil
}

func (h *UsesHandler) GetUses(c *gin.Context) {
	response, err := h.loadUses(c.Request.Context())
	if err != nil {
		if errors.Is(err, errUsesNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, response)
}

// ServePage отдаёт HTML страницы с готовым содержимым для краулеров и AI-агентов.
func (h *UsesHandler) ServePage(c *gin.Context) {
	response, err := h.loadUses(c.Request.Context())
	if err != nil {
		h.articleHandler.ServeFrontend(c)
		return
	}
	h.articleHandler.serveStaticPage(c, renderUsesStaticHTML(response))
}

func renderUsesStaticHTML(resp UsesResponse) string {
	esc := html.EscapeString
	var b strings.Builder

	b.WriteString(`<main class="uses-static">`)
	b.WriteString(`<h1>Что я использую</h1>`)
	b.WriteString(`<p>Список железа, софта и инструментов, которые помогают мне кодить каждый день. `)
	b.WriteString(`Вдохновлено <a href="https://uses.tech/" rel="noopener noreferrer">uses.tech</a>.</p>`)

	if resp.LastUpdated != "" {
		b.WriteString(`<p class="page-updated"><time datetime="`)
		b.WriteString(esc(resp.LastUpdated))
		b.WriteString(`">`)
		b.WriteString(esc(resp.LastUpdated))
		b.WriteString(`</time></p>`)
	}

	for _, category := range resp.Categories {
		b.WriteString(`<section>`)
		b.WriteString(`<h2>`)
		b.WriteString(esc(category.Title))
		b.WriteString(`</h2>`)
		if category.Description != "" {
			b.WriteString(`<p>`)
			b.WriteString(esc(category.Description))
			b.WriteString(`</p>`)
		}
		if len(category.Items) > 0 {
			b.WriteString(`<ul>`)
			for _, item := range category.Items {
				b.WriteString(`<li>`)
				if isHTTPURL(item.URL) {
					b.WriteString(`<a href="`)
					b.WriteString(esc(item.URL))
					b.WriteString(`" rel="noopener noreferrer">`)
					b.WriteString(esc(item.Name))
					b.WriteString(`</a>`)
				} else {
					b.WriteString(`<h3>`)
					b.WriteString(esc(item.Name))
					b.WriteString(`</h3>`)
				}
				if item.Description != "" {
					b.WriteString(`<p>`)
					b.WriteString(esc(item.Description))
					b.WriteString(`</p>`)
				}
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ul>`)
		}
		b.WriteString(`</section>`)
	}

	b.WriteString(`</main>`)
	return b.String()
}

func parseUsesMarkdown(content string) []UsesCategory {
	var categories []UsesCategory
	var currentCategory *UsesCategory
	var currentItem *UsesItem

	md := goldmark.New(
		goldmark.WithExtensions(
			extension.NewLinkify(
				extension.WithLinkifyAllowedProtocols([]string{"http:", "https:"}),
			),
		),
	)
	reader := text.NewReader([]byte(content))
	doc := md.Parser().Parse(reader)
	source := []byte(content)

	flushItem := func() {
		if currentItem != nil && currentCategory != nil {
			currentCategory.Items = append(currentCategory.Items, *currentItem)
			currentItem = nil
		}
	}

	flushCategory := func() {
		flushItem()
		if currentCategory != nil {
			categories = append(categories, *currentCategory)
			currentCategory = nil
		}
	}

	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Heading:
			switch v.Level {
			case 1:
				return ast.WalkSkipChildren, nil
			case 2:
				flushCategory()
				title := renderNodeText(v, source)
				currentCategory = &UsesCategory{
					ID:    strings.ToLower(strings.ReplaceAll(title, " ", "-")),
					Title: title,
					Items: []UsesItem{},
				}
				return ast.WalkSkipChildren, nil
			case 3:
				flushItem()
				if currentCategory != nil {
					currentItem = &UsesItem{
						Name: renderNodeText(v, source),
					}
				}
				return ast.WalkSkipChildren, nil
			}
		case *ast.Paragraph, *ast.TextBlock:
			if _, isListItem := n.Parent().(*ast.ListItem); isListItem {
				return ast.WalkSkipChildren, nil
			}

			url := findFirstURL(v, source)
			cleanText := renderNodeTextSkipAutoLinks(v, source)

			switch {
			case currentCategory != nil && currentItem == nil:
				if currentCategory.Description != "" {
					currentCategory.Description += " "
				}
				currentCategory.Description += cleanText

			case currentItem != nil:
				if url != "" && currentItem.URL == "" {
					currentItem.URL = url
				}
				if cleanText != "" {
					if currentItem.Description != "" {
						currentItem.Description += " "
					}
					currentItem.Description += cleanText
				}
			}
			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})

	flushCategory()
	return categories
}
