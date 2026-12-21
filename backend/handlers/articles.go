package handlers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	json "github.com/goccy/go-json"
	"golang.org/x/image/draw"
	"golang.org/x/sync/singleflight"

	"github.com/gin-gonic/gin"

	"nikitaredko-backend/cache"
)

var ErrOutlineNotFound = errors.New("outline resource not found")
var reAttachmentID = regexp.MustCompile(`^[a-zA-Z0-9\-_]+$`)

const maxCacheCorruptionRetries = 2
const attachmentCacheControl = "public, max-age=3600"

// defaultImageMaxWidth — максимальная ширина проксируемых изображений.
// Изображения шире этого значения уменьшаются на бэкенде.
const defaultImageMaxWidth = 1600

// maxImagePixels — защита от decompression-bomb: изображения с большим
// числом пикселей не декодируются (проходят как есть).
const maxImagePixels = 64_000_000

// imageMaxWidth читает IMAGE_MAX_WIDTH из окружения; по умолчанию 1600.
func imageMaxWidth() int {
	if v := os.Getenv("IMAGE_MAX_WIDTH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return defaultImageMaxWidth
}

// staleFallback возвращает последнюю удачную копию значения из stale-кэша,
// если она есть. Используется при недоступности Outline, чтобы отдать
// предыдущий контент вместо ошибки.
func staleFallback[T any](c *cache.Cache, key string) (T, bool) {
	v, ok := c.GetStale(key)
	if !ok {
		var zero T
		return zero, false
	}
	typed, ok := v.(T)
	if !ok {
		var zero T
		return zero, false
	}
	return typed, true
}

type ArticleHandler struct {
	outlineURL            string
	apiKey                string
	allowedCollectionsMap map[string]struct{}
	allowAllCollections   bool
	cache                 *cache.Cache
	httpClient            *http.Client
	sfGroup               singleflight.Group
	indexHTML             []byte
}

type OutlineResponse struct {
	OK   bool            `json:"ok"`
	Data json.RawMessage `json:"data"`
}

type OutlineCollection struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Icon        string `json:"icon"`
}

type OutlineDocument struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Text             string   `json:"text"`
	Content          string   `json:"content"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
	PublishedAt      *string  `json:"publishedAt"`
	Tags             []string `json:"tags"`
	CollectionID     string   `json:"collectionId"`
	ParentDocumentID *string  `json:"parentDocumentId"`
	ArchivedAt       *string  `json:"archivedAt"`
	DeletedAt        *string  `json:"deletedAt"`
}

type Article struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Excerpt        string    `json:"excerpt"`
	Content        string    `json:"content,omitempty"`
	CreatedAt      string    `json:"createdAt"`
	PublishedAt    string    `json:"publishedAt"`
	ReadTime       int       `json:"readTime"`
	Tags           []string  `json:"tags"`
	CollectionID   string    `json:"collectionId"`
	CollectionName string    `json:"collectionName"`
	IsDraft        bool      `json:"isDraft"`
	Children       []Article `json:"children,omitempty"`
	Level          int       `json:"level"`
}

type CollectionWithArticles struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Color        string    `json:"color"`
	Icon         string    `json:"icon"`
	Articles     []Article `json:"articles"`
	ArticleCount int       `json:"articleCount"`
}

type FeedResponse struct {
	Articles []Article `json:"articles"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	Limit    int       `json:"limit"`
}

type AttachmentCache struct {
	Body        []byte
	ContentType string
	ETag        string
	Headers     map[string]string
}

func (h *ArticleHandler) callOutlineAPI(ctx context.Context, endpoint string, body map[string]interface{}) (json.RawMessage, error) {
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	url := h.outlineURL + endpoint
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+h.apiKey)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrOutlineNotFound
	}

	var outlineResp OutlineResponse
	if err := json.Unmarshal(respBody, &outlineResp); err != nil {
		return nil, err
	}

	if !outlineResp.OK {
		log.Printf("Outline API error: %s", string(respBody))

		if bytes.Contains(respBody, []byte("not_found")) ||
			bytes.Contains(respBody, []byte("Not Found")) {
			return nil, ErrOutlineNotFound
		}

		return nil, fmt.Errorf("outline API returned not ok")
	}

	return outlineResp.Data, nil
}

func (h *ArticleHandler) isHidden(doc OutlineDocument) bool {
	return doc.ArchivedAt != nil || doc.DeletedAt != nil || h.isDraft(doc)
}

func (h *ArticleHandler) isDraft(doc OutlineDocument) bool {
	if doc.PublishedAt == nil {
		return true
	}

	for _, tag := range doc.Tags {
		tagLower := strings.ToLower(tag)
		if tagLower == "draft" || tagLower == "wip" {
			return true
		}
	}

	content := doc.Text
	if content == "" {
		content = doc.Content
	}
	contentLower := strings.ToLower(content)
	if strings.Contains(contentLower, "<!-- draft -->") ||
		strings.Contains(contentLower, "<!-- wip -->") ||
		strings.Contains(contentLower, "[draft]") ||
		strings.Contains(contentLower, "[wip]") {
		return true
	}

	return false
}

var (
	reFencedCode     = regexp.MustCompile("(?s)```.*?```")
	reInlineCode     = regexp.MustCompile("`[^`]*`")
	reMarkdownSyntax = regexp.MustCompile(`[#*_\[\]\(\)!>~\-]`)
)

func calculateReadTime(content string) int {
	codeMatches := reFencedCode.FindAllString(content, -1)
	codeLines := 0
	for _, block := range codeMatches {
		lines := strings.Count(block, "\n")
		if lines > 2 {
			codeLines += lines - 2
		}
	}
	text := reFencedCode.ReplaceAllString(content, "")
	text = reInlineCode.ReplaceAllString(text, "")
	text = reMarkdownSyntax.ReplaceAllString(text, " ")
	words := strings.Fields(text)
	wordCount := len(words)
	textMinutes := float64(wordCount) / 200.0
	codeMinutes := float64(codeLines) / 20.0

	totalMinutes := textMinutes + codeMinutes

	readTime := int(math.Ceil(totalMinutes))
	if readTime < 1 {
		return 1
	}

	return readTime
}

func (h *ArticleHandler) mapToArticle(doc OutlineDocument, collectionName string, level int) Article {
	content := doc.Text
	if content == "" {
		content = doc.Content
	}

	excerpt := getExcerpt(content)

	publishedAt := doc.CreatedAt
	if doc.PublishedAt != nil {
		publishedAt = *doc.PublishedAt
	}

	readTime := calculateReadTime(content)

	return Article{
		ID:             doc.ID,
		Title:          doc.Title,
		Excerpt:        excerpt,
		Content:        content,
		CreatedAt:      doc.CreatedAt,
		PublishedAt:    publishedAt,
		ReadTime:       readTime,
		Tags:           doc.Tags,
		CollectionID:   doc.CollectionID,
		CollectionName: collectionName,
		IsDraft:        h.isDraft(doc),
		Level:          level,
		Children:       []Article{},
	}
}

func getExcerpt(content string) string {
	lines := strings.Split(content, "\n")
	var excerptLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		isHeading := false

		hashCount := 0
		for _, ch := range trimmed {
			if ch == '#' {
				hashCount++
			} else {
				break
			}
		}

		if hashCount > 0 && hashCount <= 6 {
			if len(trimmed) == hashCount {
				isHeading = true
			} else {
				nextChar := trimmed[hashCount]
				if nextChar == ' ' || nextChar == '\t' {
					isHeading = true
				}
			}
		}

		if isHeading {
			break
		}
		excerptLines = append(excerptLines, line)
	}

	excerpt := strings.TrimSpace(strings.Join(excerptLines, "\n"))

	runes := []rune(excerpt)
	if len(runes) > 0 {
		if len(runes) > 200 {
			return string(runes[:200]) + "..."
		}
		return excerpt
	}

	contentRunes := []rune(content)
	if len(contentRunes) > 200 {
		return string(contentRunes[:200]) + "..."
	}
	return content
}

type articleTreeNode struct {
	article  Article
	children []*articleTreeNode
}

func (h *ArticleHandler) buildArticleTree(docs []OutlineDocument, collectionsMap map[string]OutlineCollection) []Article {
	nodes := make(map[string]*articleTreeNode)
	for _, doc := range docs {
		if h.isHidden(doc) {
			continue
		}
		coll, ok := collectionsMap[doc.CollectionID]
		if !ok || !h.isCollectionAllowed(coll.Name) {
			continue
		}
		article := h.mapToArticle(doc, coll.Name, 0)
		nodes[doc.ID] = &articleTreeNode{article: article}
	}

	for _, doc := range docs {
		node, exists := nodes[doc.ID]
		if !exists || doc.ParentDocumentID == nil {
			continue
		}
		if parent, ok := nodes[*doc.ParentDocumentID]; ok {
			parent.children = append(parent.children, node)
		}
	}

	rootArticles := make([]Article, 0, len(nodes))
	for _, doc := range docs {
		node, exists := nodes[doc.ID]
		if !exists {
			continue
		}
		if doc.ParentDocumentID == nil {
			rootArticles = append(rootArticles, h.materializeArticleNode(node, 0))
			continue
		}
		if _, parentVisible := nodes[*doc.ParentDocumentID]; !parentVisible {
			rootArticles = append(rootArticles, h.materializeArticleNode(node, 0))
		}
	}

	return rootArticles
}

// materializeArticleNode converts the pointer-based tree into a value-based
// Article tree, assigning Level by walking down from the root. Each node has
// at most one parent, so the parent graph is functional: cycles can never
// reach a root, and recursion terminates.
func (h *ArticleHandler) materializeArticleNode(node *articleTreeNode, level int) Article {
	article := node.article
	article.Level = level
	if len(node.children) > 0 {
		children := make([]Article, 0, len(node.children))
		for _, child := range node.children {
			children = append(children, h.materializeArticleNode(child, level+1))
		}
		article.Children = children
	}
	return article
}

func countAllArticles(articles []Article) int {
	count := len(articles)
	for _, article := range articles {
		count += countAllArticles(article.Children)
	}
	return count
}

func (h *ArticleHandler) fetchCollectionsMap() (map[string]OutlineCollection, error) {
	return h.fetchCollectionsMapSafe(0)
}

func (h *ArticleHandler) fetchCollectionsMapSafe(depth int) (map[string]OutlineCollection, error) {
	cacheKey := "collections_map_raw"
	if cached, found := h.cache.Get(cacheKey); found {
		m, ok := cached.(map[string]OutlineCollection)
		if ok {
			log.Printf("[Cache] HIT: %s", cacheKey)
			return m, nil
		}
		h.cache.Delete(cacheKey)
		if depth < maxCacheCorruptionRetries {
			log.Printf("[Cache] CORRUPTED: %s (type %T), retry %d/%d",
				cacheKey, cached, depth+1, maxCacheCorruptionRetries)
			return h.fetchCollectionsMapSafe(depth + 1)
		}
		log.Printf("[Cache] CORRUPTED: %s after %d retries, bypassing cache",
			cacheKey, maxCacheCorruptionRetries)
		return h.fetchCollectionsFromAPI(cacheKey)
	}
	log.Printf("[Cache] MISS: %s", cacheKey)
	return h.fetchCollectionsFromAPI(cacheKey)
}

const (
	outlineListLimit = 100
	outlineMaxPages  = 1000
)

// fetchAllOutlineList fetches every item from an Outline list endpoint,
// paginating via offset until a short page signals the end. Outline caps
// limit at 100, so a single request would silently drop older items.
func fetchAllOutlineList[T any](h *ArticleHandler, endpoint string) ([]T, error) {
	var all []T
	offset := 0
	for page := 0; page < outlineMaxPages; page++ {
		body := map[string]interface{}{"limit": outlineListLimit, "offset": offset}
		data, err := h.callOutlineAPI(context.Background(), endpoint, body)
		if err != nil {
			return nil, err
		}
		var batch []T
		if err := json.Unmarshal(data, &batch); err != nil {
			return nil, fmt.Errorf("unmarshal %s: %w", endpoint, err)
		}
		all = append(all, batch...)
		if len(batch) < outlineListLimit {
			break
		}
		offset += outlineListLimit
	}
	return all, nil
}

func (h *ArticleHandler) fetchCollectionsFromAPI(cacheKey string) (map[string]OutlineCollection, error) {
	result, err, _ := h.sfGroup.Do("fetch_collections", func() (interface{}, error) {
		if cached, found := h.cache.Get(cacheKey); found {
			if m, ok := cached.(map[string]OutlineCollection); ok {
				log.Printf("[Cache] HIT (double-check): %s", cacheKey)
				return m, nil
			}
			h.cache.Delete(cacheKey)
		}

		collections, err := fetchAllOutlineList[OutlineCollection](h, "/api/collections.list")
		if err != nil {
			return nil, fmt.Errorf("fetch collections from outline: %w", err)
		}

		m := make(map[string]OutlineCollection, len(collections))
		for _, c := range collections {
			m[c.ID] = c
		}

		h.cache.Set(cacheKey, m)
		h.cache.SetStale(cacheKey, m)
		log.Printf("[Cache] SET: %s (%d items)", cacheKey, len(m))
		return m, nil
	})

	if err != nil {
		if m, ok := staleFallback[map[string]OutlineCollection](h.cache, cacheKey); ok {
			log.Printf("[Cache] STALE fallback: %s (outline unavailable)", cacheKey)
			return m, nil
		}
		return nil, err
	}

	m, ok := result.(map[string]OutlineCollection)
	if !ok {
		return nil, fmt.Errorf("unexpected type from singleflight: %T", result)
	}
	return m, nil
}

func (h *ArticleHandler) fetchAllDocs() ([]OutlineDocument, error) {
	return h.fetchAllDocsSafe(0)
}

func (h *ArticleHandler) fetchAllDocsSafe(depth int) ([]OutlineDocument, error) {
	cacheKey := "all_docs_raw"
	if cached, found := h.cache.Get(cacheKey); found {
		docs, ok := cached.([]OutlineDocument)
		if ok {
			log.Printf("[Cache] HIT: %s", cacheKey)
			return docs, nil
		}

		h.cache.Delete(cacheKey)
		if depth < maxCacheCorruptionRetries {
			log.Printf("[Cache] CORRUPTED: %s (type %T), retry %d/%d",
				cacheKey, cached, depth+1, maxCacheCorruptionRetries)
			return h.fetchAllDocsSafe(depth + 1)
		}
		log.Printf("[Cache] CORRUPTED: %s after %d retries, bypassing cache",
			cacheKey, maxCacheCorruptionRetries)
		return h.fetchDocsFromAPI(cacheKey)
	}

	log.Printf("[Cache] MISS: %s", cacheKey)
	return h.fetchDocsFromAPI(cacheKey)
}

func (h *ArticleHandler) fetchDocsFromAPI(cacheKey string) ([]OutlineDocument, error) {
	result, err, _ := h.sfGroup.Do("fetch_docs", func() (interface{}, error) {
		if cached, found := h.cache.Get(cacheKey); found {
			if docs, ok := cached.([]OutlineDocument); ok {
				log.Printf("[Cache] HIT (double-check): %s", cacheKey)
				return docs, nil
			}
			h.cache.Delete(cacheKey)
		}

		docs, err := fetchAllOutlineList[OutlineDocument](h, "/api/documents.list")
		if err != nil {
			return nil, fmt.Errorf("fetch docs from outline: %w", err)
		}

		h.cache.Set(cacheKey, docs)
		h.cache.SetStale(cacheKey, docs)
		log.Printf("[Cache] SET: %s (%d items)", cacheKey, len(docs))
		return docs, nil
	})

	if err != nil {
		if docs, ok := staleFallback[[]OutlineDocument](h.cache, cacheKey); ok {
			log.Printf("[Cache] STALE fallback: %s (outline unavailable)", cacheKey)
			return docs, nil
		}
		return nil, err
	}
	docs, ok := result.([]OutlineDocument)
	if !ok {
		return nil, fmt.Errorf("unexpected type from singleflight: %T", result)
	}
	return docs, nil
}

func (h *ArticleHandler) ListCollections(c *gin.Context) {
	cacheKey := "collections_list"

	if cached, found := h.cache.Get(cacheKey); found {
		log.Printf("[Cache] HIT: %s", cacheKey)
		c.JSON(http.StatusOK, cached)
		return
	}
	log.Printf("[Cache] MISS: %s", cacheKey)

	collectionsMap, err := h.fetchCollectionsMap()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch collections"})
		return
	}

	filtered := []OutlineCollection{}
	for _, coll := range collectionsMap {
		if h.isCollectionAllowed(coll.Name) {
			filtered = append(filtered, coll)
		}
	}

	h.cache.Set(cacheKey, filtered)
	c.JSON(http.StatusOK, filtered)
}

func (h *ArticleHandler) ListArticles(c *gin.Context) {
	cacheKey := "articles_list"

	if cached, found := h.cache.Get(cacheKey); found {
		log.Printf("[Cache] HIT: %s", cacheKey)
		c.JSON(http.StatusOK, cached)
		return
	}
	log.Printf("[Cache] MISS: %s", cacheKey)

	collectionsMap, err := h.fetchCollectionsMap()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch collections"})
		return
	}

	docs, err := h.fetchAllDocs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch articles"})
		return
	}

	articles := h.buildArticleTree(docs, collectionsMap)
	stripContent(articles)
	h.cache.Set(cacheKey, articles)
	c.JSON(http.StatusOK, articles)
}

func flattenArticles(articles []Article) []Article {
	var result []Article
	for _, article := range articles {
		result = append(result, article)
		if len(article.Children) > 0 {
			result = append(result, flattenArticles(article.Children)...)
		}
	}
	return result
}

func stripContent(articles []Article) {
	for i := range articles {
		articles[i].Content = ""
		if len(articles[i].Children) > 0 {
			stripContent(articles[i].Children)
		}
	}
}

func (h *ArticleHandler) ListArticlesStructured(c *gin.Context) {
	cacheKey := "articles_structured"
	if cached, found := h.cache.Get(cacheKey); found {
		log.Printf("[Cache] HIT: %s", cacheKey)
		c.JSON(http.StatusOK, cached)
		return
	}
	log.Printf("[Cache] MISS: %s", cacheKey)

	collectionsMap, err := h.fetchCollectionsMap()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch collections"})
		return
	}

	docs, err := h.fetchAllDocs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch articles"})
		return
	}

	collectionDocs := make(map[string][]OutlineDocument)
	for _, doc := range docs {
		if h.isHidden(doc) {
			continue
		}
		if _, ok := collectionsMap[doc.CollectionID]; !ok {
			continue
		}
		if !h.isCollectionAllowed(collectionsMap[doc.CollectionID].Name) {
			continue
		}
		collectionDocs[doc.CollectionID] = append(collectionDocs[doc.CollectionID], doc)
	}

	result := []CollectionWithArticles{}
	for _, coll := range collectionsMap {
		if !h.isCollectionAllowed(coll.Name) {
			continue
		}
		docs := collectionDocs[coll.ID]
		articles := h.buildArticleTree(docs, collectionsMap)
		stripContent(articles)
		allArticles := flattenArticles(articles)
		articleCount := len(allArticles)

		result = append(result, CollectionWithArticles{
			ID:           coll.ID,
			Name:         coll.Name,
			Color:        coll.Color,
			Icon:         coll.Icon,
			Articles:     articles,
			ArticleCount: articleCount,
		})
	}

	h.cache.Set(cacheKey, result)
	c.JSON(http.StatusOK, result)
}

func (h *ArticleHandler) GetArticle(c *gin.Context) {
	id := c.Param("id")
	cacheKey := "article_" + id
	if cached, found := h.cache.Get(cacheKey); found {
		log.Printf("[Cache] HIT: %s", cacheKey)
		c.JSON(http.StatusOK, cached)
		return
	}
	log.Printf("[Cache] MISS: %s", cacheKey)

	body := map[string]interface{}{
		"id": id,
	}
	data, err := h.callOutlineAPI(c.Request.Context(), "/api/documents.info", body)
	if err != nil {
		if errors.Is(err, ErrOutlineNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "Article not found",
			})
			return
		}
		if article, ok := staleFallback[Article](h.cache, cacheKey); ok {
			log.Printf("[Cache] STALE fallback: %s (outline unavailable)", cacheKey)
			c.JSON(http.StatusOK, article)
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "Failed to fetch article",
		})
		return
	}

	var doc OutlineDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "Failed to parse article",
		})
		return
	}
	if doc.ID == "" {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Article not found",
		})
		return
	}

	allowed, collectionName, err := h.canServeDocument(doc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to verify article",
		})
		return
	}
	if !allowed {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Article not found",
		})
		return
	}

	article := h.mapToArticle(doc, collectionName, 0)

	h.cache.Set(cacheKey, article)
	h.cache.SetStale(cacheKey, article)
	c.JSON(http.StatusOK, article)
}

func (h *ArticleHandler) canServeDocument(doc OutlineDocument) (bool, string, error) {
	if h.isHidden(doc) {
		return false, "", nil
	}

	collectionsMap, err := h.fetchCollectionsMap()
	if err != nil {
		if !h.allowAllCollections {
			return false, "", err
		}
		return true, "", nil
	}

	coll, ok := collectionsMap[doc.CollectionID]
	if !ok {
		if !h.allowAllCollections {
			return false, "", nil
		}
		return true, "", nil
	}

	if !h.isCollectionAllowed(coll.Name) {
		return false, "", nil
	}

	return true, coll.Name, nil
}

func hasTag(tags []string, target string) bool {
	for _, t := range tags {
		if t == target {
			return true
		}
	}
	return false
}

// searchEntry — статья с заранее нормализованными (lowercase) заголовком
// и контентом для быстрого поиска без ToLower на каждый запрос.
type searchEntry struct {
	article      Article
	lowerTitle   string
	lowerContent string
}

// getSearchIndex возвращает нормализованный поисковый индекс, кэшируемый
// под ключом "search_index". Индекс строится один раз из getPublicArticles.
func (h *ArticleHandler) getSearchIndex() ([]searchEntry, error) {
	cacheKey := "search_index"
	if cached, found := h.cache.Get(cacheKey); found {
		if idx, ok := cached.([]searchEntry); ok {
			log.Printf("[Cache] HIT: %s", cacheKey)
			return idx, nil
		}
		log.Printf("[Cache] CORRUPTED: %s (type %T), deleting", cacheKey, cached)
		h.cache.Delete(cacheKey)
	}

	result, err, _ := h.sfGroup.Do("search_index", func() (interface{}, error) {
		if cached, found := h.cache.Get(cacheKey); found {
			if idx, ok := cached.([]searchEntry); ok {
				return idx, nil
			}
			h.cache.Delete(cacheKey)
		}

		articles, err := h.getPublicArticles()
		if err != nil {
			return nil, err
		}

		idx := make([]searchEntry, 0, len(articles))
		for _, art := range articles {
			idx = append(idx, searchEntry{
				article:      art,
				lowerTitle:   strings.ToLower(art.Title),
				lowerContent: strings.ToLower(art.Content),
			})
		}

		h.cache.Set(cacheKey, idx)
		log.Printf("[Cache] SET: %s (%d entries)", cacheKey, len(idx))
		return idx, nil
	})

	if err != nil {
		return nil, err
	}
	idx, ok := result.([]searchEntry)
	if !ok {
		return nil, fmt.Errorf("unexpected type from singleflight in getSearchIndex: %T", result)
	}
	return idx, nil
}

func (h *ArticleHandler) SearchArticles(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusOK, []Article{})
		return
	}

	index, err := h.getSearchIndex()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch articles"})
		return
	}

	queryLower := strings.ToLower(query)
	var results []Article

	for _, entry := range index {
		titleMatch := strings.Contains(entry.lowerTitle, queryLower)
		contentMatch := strings.Contains(entry.lowerContent, queryLower)

		if titleMatch || contentMatch {
			res := entry.article
			res.Content = ""
			res.Tags = make([]string, len(entry.article.Tags))
			copy(res.Tags, entry.article.Tags)
			if titleMatch {
				res.Tags = append(res.Tags, "title-match")
			}
			results = append(results, res)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		iTitle := hasTag(results[i].Tags, "title-match")
		jTitle := hasTag(results[j].Tags, "title-match")
		if iTitle && !jTitle {
			return true
		}
		if !iTitle && jTitle {
			return false
		}
		return results[i].CreatedAt > results[j].CreatedAt
	})

	c.JSON(http.StatusOK, results)
}

func (h *ArticleHandler) getPublicArticles() ([]Article, error) {
	cacheKey := "public_articles_processed"
	if cached, found := h.cache.Get(cacheKey); found {
		if articles, ok := cached.([]Article); ok {
			return articles, nil
		}
		log.Printf("[Cache] CORRUPTED: %s (type %T), deleting", cacheKey, cached)
		h.cache.Delete(cacheKey)
	}

	result, err, _ := h.sfGroup.Do("public_articles", func() (interface{}, error) {
		if cached, found := h.cache.Get(cacheKey); found {
			if articles, ok := cached.([]Article); ok {
				return articles, nil
			}
			h.cache.Delete(cacheKey)
		}

		collectionsMap, err := h.fetchCollectionsMap()
		if err != nil {
			return nil, err
		}
		docs, err := h.fetchAllDocs()
		if err != nil {
			return nil, err
		}

		articles := make([]Article, 0, len(docs))
		for _, doc := range docs {
			if h.isHidden(doc) {
				continue
			}
			coll, ok := collectionsMap[doc.CollectionID]
			if !ok || !h.isCollectionAllowed(coll.Name) {
				continue
			}
			art := h.mapToArticle(doc, coll.Name, 0)
			articles = append(articles, art)
		}
		sort.Slice(articles, func(i, j int) bool {
			return articles[i].CreatedAt > articles[j].CreatedAt
		})

		h.cache.Set(cacheKey, articles)
		return articles, nil
	})

	if err != nil {
		return nil, err
	}
	articles, ok := result.([]Article)
	if !ok {
		return nil, fmt.Errorf("unexpected type from singleflight in getPublicArticles: %T", result)
	}

	return articles, nil
}

func (h *ArticleHandler) GetArticlesFeed(c *gin.Context) {
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")
	collectionID := c.Query("collection")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	allArticles, err := h.getPublicArticles()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch articles"})
		return
	}

	var feedArticles []Article
	for _, art := range allArticles {
		if collectionID != "" && art.CollectionID != collectionID {
			continue
		}
		art.Content = ""
		feedArticles = append(feedArticles, art)
	}

	total := len(feedArticles)
	maxPage := (total + limit - 1) / limit
	if maxPage < 1 {
		maxPage = 1
	}
	if page > maxPage {
		c.JSON(http.StatusOK, FeedResponse{
			Articles: []Article{},
			Total:    total,
			Page:     page,
			Limit:    limit,
		})
		return
	}

	start := (page - 1) * limit
	end := start + limit
	if end > total {
		end = total
	}

	c.JSON(http.StatusOK, FeedResponse{
		Articles: feedArticles[start:end],
		Total:    total,
		Page:     page,
		Limit:    limit,
	})
}

func NewArticleHandler(cacheManager *cache.Cache) *ArticleHandler {
	allowedMap := make(map[string]struct{})
	if collections := os.Getenv("OUTLINE_ALLOWED_COLLECTIONS"); collections != "" {
		for _, c := range strings.Split(collections, ",") {
			trimmed := strings.TrimSpace(c)
			if trimmed != "" {
				allowedMap[strings.ToLower(trimmed)] = struct{}{}
			}
		}
	}

	httpClient := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 20,
			MaxConnsPerHost:     50,
			IdleConnTimeout:     90 * time.Second,
			DisableCompression:  false,
			TLSHandshakeTimeout: 5 * time.Second,
		},
	}

	indexHTML, err := os.ReadFile("./dist/index.html")
	if err != nil {
		log.Printf("[Static] Warning: index.html not found: %v", err)
		indexHTML = []byte("<html><body>Not built</body></html>")
	} else {
		log.Printf("[Static] index.html cached in memory (%d bytes)", len(indexHTML))
		ValidateSEOTemplate(indexHTML)
	}

	return &ArticleHandler{
		outlineURL:            os.Getenv("OUTLINE_API_URL"),
		apiKey:                os.Getenv("OUTLINE_API_KEY"),
		allowedCollectionsMap: allowedMap,
		allowAllCollections:   len(allowedMap) == 0,
		cache:                 cacheManager,
		httpClient:            httpClient,
		indexHTML:             indexHTML,
	}
}

func (h *ArticleHandler) isCollectionAllowed(name string) bool {
	if h.allowAllCollections {
		return true
	}
	_, ok := h.allowedCollectionsMap[strings.ToLower(name)]
	return ok
}

// optimizeImage уменьшает слишком большие JPEG/PNG изображения до
// imageMaxWidth(). Возвращает исходные байты, если изображение достаточно
// маленькое, формат не поддерживается, декодирование не удалось, число
// пикселей слишком велико (защита от decompression-bomb) или результат
// перекодировки не меньше исходного.
func optimizeImage(body []byte, contentType string) ([]byte, string) {
	ct := strings.ToLower(contentType)
	var format string
	switch {
	case strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg"):
		format = "jpeg"
	case strings.Contains(ct, "png"):
		format = "png"
	default:
		return body, contentType
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return body, contentType
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return body, contentType
	}
	maxW := imageMaxWidth()
	if cfg.Width <= maxW {
		return body, contentType
	}

	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return body, contentType
	}

	newHeight := int(float64(cfg.Height) * float64(maxW) / float64(cfg.Width))
	if newHeight < 1 {
		newHeight = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, maxW, newHeight))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

	var buf bytes.Buffer
	if format == "jpeg" {
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
			return body, contentType
		}
	} else if err := png.Encode(&buf, dst); err != nil {
		return body, contentType
	}
	if buf.Len() >= len(body) {
		return body, contentType
	}

	newCT := contentType
	if format == "jpeg" {
		newCT = "image/jpeg"
	}
	return buf.Bytes(), newCT
}

func (h *ArticleHandler) ProxyOutlineAttachment(c *gin.Context) {
	id := c.Query("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing id parameter"})
		return
	}
	if !reAttachmentID.MatchString(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid id format"})
		return
	}

	cacheKey := "attachment_" + id
	if cached, found := h.cache.Get(cacheKey); found {
		if data, ok := cached.(*AttachmentCache); ok {
			if data.ETag != "" && c.GetHeader("If-None-Match") == data.ETag {
				c.Header("Cache-Control", attachmentCacheControl)
				c.Header("ETag", data.ETag)
				c.Status(http.StatusNotModified)
				return
			}
			for k, v := range data.Headers {
				c.Header(k, v)
			}
			c.Data(http.StatusOK, data.ContentType, data.Body)
			return
		}
		h.cache.Delete(cacheKey)
	}

	url := h.outlineURL + "/api/attachments.redirect?id=" + id
	req, err := http.NewRequestWithContext(c.Request.Context(), "GET", url, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create request"})
		return
	}
	req.Header.Set("Authorization", "Bearer "+h.apiKey)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to fetch attachment"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.Status(resp.StatusCode)
		return
	}

	const maxAttachmentSize = 50 << 20 // 50 MB

	limited := io.LimitReader(resp.Body, maxAttachmentSize+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to read attachment"})
		return
	}
	if len(body) > maxAttachmentSize {
		c.JSON(http.StatusGatewayTimeout, gin.H{"error": "Attachment too large"})
		return
	}
	if len(body) == 0 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Empty attachment from upstream"})
		return
	}

	contentType := resp.Header.Get("Content-Type")

	body, contentType = optimizeImage(body, contentType)

	sum := sha256.Sum256(body)
	etag := fmt.Sprintf(`"att-%s"`, hex.EncodeToString(sum[:16]))

	if c.GetHeader("If-None-Match") == etag {
		c.Header("Cache-Control", attachmentCacheControl)
		c.Header("ETag", etag)
		c.Status(http.StatusNotModified)
		return
	}

	h.cache.Set(cacheKey, &AttachmentCache{
		Body:        body,
		ContentType: contentType,
		ETag:        etag,
		Headers: map[string]string{
			"Cache-Control": attachmentCacheControl,
			"ETag":          etag,
		},
	})

	c.Header("Cache-Control", attachmentCacheControl)
	c.Header("ETag", etag)
	c.Data(http.StatusOK, contentType, body)
}

func (h *ArticleHandler) GetPublicArticle(id string) (*Article, bool) {
	articles, err := h.getPublicArticles()
	if err != nil {
		return nil, false
	}
	for i := range articles {
		if articles[i].ID == id {
			return &articles[i], true
		}
	}
	return nil, false
}
