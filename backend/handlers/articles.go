package handlers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/image/draw"
	"golang.org/x/sync/singleflight"

	"github.com/gin-gonic/gin"

	"nikitaredko-backend/cache"
)

var ErrOutlineNotFound = errors.New("outline resource not found")

// Sentinel-ошибки загрузки статьи: позволяют вызывающему маппить причину
// промаха кэша в конкретный HTTP-код, не раскрывая внутренности.
var (
	errArticleParse  = errors.New("parse article response")
	errArticleVerify = errors.New("verify article access")
)
var (
	reAttachmentID = regexp.MustCompile(`^[a-zA-Z0-9\-_]+$`)
	reArticleID    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// isValidArticleID проверяет формат id статьи до похода в Outline, чтобы
// произвольные URL не превращались в amplification-запросы к CMS.
func isValidArticleID(id string) bool {
	if strings.Contains(id, "..") {
		return false
	}
	return reArticleID.MatchString(id)
}

const attachmentCacheControl = "public, max-age=3600"

// maxAttachmentSize — максимальный размер проксируемого вложения.
const maxAttachmentSize = 50 << 20 // 50 MB

// maxCacheableAttachmentSize — вложения больше этого размера отдаются клиенту,
// но не кэшируются (чтобы не раздувать кэш на маленьком VPS).
const maxCacheableAttachmentSize = 5 << 20 // 5 MB

// maxConcurrentImageDecodes ограничивает число одновременных декодирований
// изображений: кадр 64 МП → ~256 МБ RGBA, поэтому без ограничения параллельные
// запросы могут выесть память на маленьком VPS (decompression-bomb / OOM).
const maxConcurrentImageDecodes = 4

const imageDecodeWaitTimeout = 5 * time.Second

var imageDecodeSem = make(chan struct{}, maxConcurrentImageDecodes)

var (
	errAttachmentTooLarge = errors.New("attachment too large")
	errAttachmentEmpty    = errors.New("empty attachment from upstream")
)

// attachmentUpstreamError переносит HTTP-статус ответа Outline на вложение,
// чтобы проксировать его клиенту без раскрытия внутренностей апстрима.
type attachmentUpstreamError struct {
	status int
}

func (e *attachmentUpstreamError) Error() string {
	return fmt.Sprintf("attachment upstream returned %d", e.status)
}

// maxOutlineResponseBytes ограничивает размер тела ответа Outline API,
// чтобы защищаться от раздутого/вредоносного ответа (io.ReadAll без лимита).
const maxOutlineResponseBytes = 32 << 20 // 32 MiB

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

// cachedFetch — единая обёртка «кэш + singleflight + stale-fallback» для
// загрузки типизированных значений из Outline. Заменяет дублирующиеся блоки
// cache+singleflight+corruption-retry:
//   - попадание в кэш с верным типом возвращается сразу;
//   - повреждённое значение (неверный тип) удаляется и перезагружается один
//     раз внутри singleflight — рекурсия corruption-retries не нужна;
//   - параллельные промахи сворачиваются в один запрос к источнику;
//   - при ошибке загрузки отдаётся последняя удачная копия из stale-кэша.
func cachedFetch[T any](c *cache.Cache, sf *singleflight.Group, key string, load func() (T, error)) (T, error) {
	var zero T

	if cached, found := c.Get(key); found {
		if typed, ok := cached.(T); ok {
			log.Printf("[Cache] HIT: %s", key)
			return typed, nil
		}
		log.Printf("[Cache] CORRUPTED: %s (type %T), refetching", key, cached)
		c.Delete(key)
	} else {
		log.Printf("[Cache] MISS: %s", key)
	}

	result, err, _ := sf.Do(key, func() (interface{}, error) {
		if cached, found := c.Get(key); found {
			if typed, ok := cached.(T); ok {
				log.Printf("[Cache] HIT (double-check): %s", key)
				return typed, nil
			}
			c.Delete(key)
		}
		v, err := load()
		if err != nil {
			return nil, err
		}
		c.Set(key, v)
		c.SetStale(key, v)
		log.Printf("[Cache] SET: %s", key)
		return v, nil
	})
	if err != nil {
		if errors.Is(err, ErrOutlineNotFound) || errors.Is(err, errAboutNotFound) || errors.Is(err, errUsesNotFound) {
			// Not-found — это definitive ответ источника (документ скрыт,
			// удалён или черновик). Вытесняем последнюю удачную копию, иначе
			// при следующей недоступности Outline она «восстанет» из stale.
			c.Evict(key)
			return zero, err
		}
		if stale, ok := staleFallback[T](c, key); ok {
			log.Printf("[Cache] STALE fallback: %s (source unavailable)", key)
			return stale, nil
		}
		return zero, err
	}

	typed, ok := result.(T)
	if !ok {
		return zero, fmt.Errorf("unexpected type from singleflight: %T", result)
	}
	return typed, nil
}

type ArticleHandler struct {
	outlineURL            string
	apiKey                string
	allowedCollectionsMap map[string]struct{}
	allowAllCollections   bool
	cache                 *cache.Cache
	httpClient            *http.Client
	attachmentClient      *http.Client
	sfGroup               singleflight.Group
	indexHTML             []byte
	stateMu               sync.Mutex
	verifiedAt            map[string]time.Time
	pageNotFoundUntil     map[string]time.Time
	feedHosts             map[string]time.Time
	now                   func() time.Time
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
	UpdatedAt      string    `json:"updatedAt,omitempty"`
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

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxOutlineResponseBytes))
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		// Настоящий 404 Outline несёт маркер not_found в теле. Голый 404
		// (например, от reverse-proxy при неверном OUTLINE_API_URL) не должен
		// маскироваться под «ресурс не найден» — это ошибка апстрима.
		if isNotFoundBody(respBody) {
			return nil, ErrOutlineNotFound
		}
		log.Printf("Outline API returned unexpected 404 for %s (check OUTLINE_API_URL)", endpoint)
		return nil, fmt.Errorf("outline API returned unexpected 404")
	}

	var outlineResp OutlineResponse
	if err := json.Unmarshal(respBody, &outlineResp); err != nil {
		return nil, err
	}

	if !outlineResp.OK {
		log.Printf("Outline API error: %s", truncateForLog(respBody, maxErrorLogBytes))

		if isNotFoundBody(respBody) {
			return nil, ErrOutlineNotFound
		}

		return nil, fmt.Errorf("outline API returned not ok")
	}

	return outlineResp.Data, nil
}

// maxErrorLogBytes ограничивает размер тела ошибки Outline в логах: тело может
// содержать чувствительные данные и лимитируется только maxOutlineResponseBytes.
const maxErrorLogBytes = 512

// truncateForLog возвращает тело ответа для лога, обрезая слишком длинные
// тела, чтобы не писать в логи мегабайты и возможные секреты.
func truncateForLog(body []byte, max int) string {
	if len(body) <= max {
		return string(body)
	}
	return fmt.Sprintf("%s…(truncated, %d bytes total)", body[:max], len(body))
}

// isNotFoundBody определяет, что тело ответа Outline указывает на отсутствующий
// ресурс (настоящий 404), а не на ошибку конфигурации/прокси.
func isNotFoundBody(body []byte) bool {
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return false
	}
	return resp.Error == "not_found"
}

func (h *ArticleHandler) isHidden(doc OutlineDocument) bool {
	return doc.ArchivedAt != nil || doc.DeletedAt != nil || h.isDraft(doc)
}

// isDraft определяет, что документ не должен отдаваться публично: не опубликован
// или помечен тегом draft/wip. Маркеры в теле ([draft]/[wip]/<!-- draft -->) больше
// не проверяются: статья про саму механику черновиков содержала бы эти подстроки
// и прятала бы сама себя. Управление черновиком — через тег или publishedAt.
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
		UpdatedAt:      doc.UpdatedAt,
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

var markdownImageRe = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)

// stripMarkdownImages убирает markdown-картинки (![alt](url)), чтобы в превью
// и мета-описаниях оставался только текст.
func stripMarkdownImages(s string) string {
	return markdownImageRe.ReplaceAllString(s, "")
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

		cleaned := strings.TrimSpace(stripMarkdownImages(line))
		if cleaned == "" {
			continue
		}
		excerptLines = append(excerptLines, cleaned)
	}

	excerpt := strings.Join(excerptLines, "\n")

	runes := []rune(excerpt)
	if len(runes) > 0 {
		if len(runes) > 200 {
			return string(runes[:200]) + "..."
		}
		return excerpt
	}

	fallback := stripMarkdownImages(content)
	contentRunes := []rune(fallback)
	if len(contentRunes) > 200 {
		return string(contentRunes[:200]) + "..."
	}
	return fallback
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
	return cachedFetch(h.cache, &h.sfGroup, "collections_map_raw", func() (map[string]OutlineCollection, error) {
		collections, err := fetchAllOutlineList[OutlineCollection](h, "/api/collections.list")
		if err != nil {
			return nil, fmt.Errorf("fetch collections from outline: %w", err)
		}

		m := make(map[string]OutlineCollection, len(collections))
		for _, c := range collections {
			m[c.ID] = c
		}
		return m, nil
	})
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

func (h *ArticleHandler) fetchAllDocs() ([]OutlineDocument, error) {
	return cachedFetch(h.cache, &h.sfGroup, "all_docs_raw", func() ([]OutlineDocument, error) {
		docs, err := fetchAllOutlineList[OutlineDocument](h, "/api/documents.list")
		if err != nil {
			return nil, fmt.Errorf("fetch docs from outline: %w", err)
		}
		return docs, nil
	})
}

// sortedCollections returns collections in a deterministic order (by name,
// then ID). Map iteration order is random, and the response is cached for
// the whole TTL, so an unsorted list would freeze a random order.
func sortedCollections(collectionsMap map[string]OutlineCollection) []OutlineCollection {
	out := make([]OutlineCollection, 0, len(collectionsMap))
	for _, coll := range collectionsMap {
		out = append(out, coll)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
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
	for _, coll := range sortedCollections(collectionsMap) {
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
	for _, coll := range sortedCollections(collectionsMap) {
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

// articleRevalidateInterval ограничивает частоту перепроверки доступа к
// закэшированной статье через documents.info: без этого каждый cache-hit
// превращался в запрос к Outline. Скрытие/удаление по-прежнему применяется
// сразу по вебхуку (точечная инвалидация), а без вебхука — не позже окна.
const articleRevalidateInterval = 30 * time.Second

// articlePageNotFoundTTL — окно негативного кэширования 404 для
// /articles/<id>: случайные/несуществующие URL не должны на каждый запрос
// ходить в Outline.
const articlePageNotFoundTTL = 60 * time.Second

// articlePageNotFoundCacheLimit ограничивает размер карты негативного кэша,
// чтобы поток случайных URL не раздувал память процесса.
const articlePageNotFoundCacheLimit = 1024

func (h *ArticleHandler) currentTime() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h *ArticleHandler) needsRevalidation(id string) bool {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	verified, ok := h.verifiedAt[id]
	if !ok {
		return true
	}
	return h.currentTime().Sub(verified) >= articleRevalidateInterval
}

func (h *ArticleHandler) isVerified(id string) bool {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	_, ok := h.verifiedAt[id]
	return ok
}

func (h *ArticleHandler) markVerified(id string) {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	if h.verifiedAt == nil {
		h.verifiedAt = make(map[string]time.Time)
	}
	h.verifiedAt[id] = h.currentTime()
}

func (h *ArticleHandler) forgetVerified(id string) {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	delete(h.verifiedAt, id)
}

func (h *ArticleHandler) isPageNotFoundCached(id string) bool {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	until, ok := h.pageNotFoundUntil[id]
	if !ok {
		return false
	}
	if !h.currentTime().Before(until) {
		delete(h.pageNotFoundUntil, id)
		return false
	}
	return true
}

func (h *ArticleHandler) markPageNotFound(id string) {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	if h.pageNotFoundUntil == nil {
		h.pageNotFoundUntil = make(map[string]time.Time)
	}
	now := h.currentTime()
	if _, exists := h.pageNotFoundUntil[id]; !exists && len(h.pageNotFoundUntil) >= articlePageNotFoundCacheLimit {
		for k, until := range h.pageNotFoundUntil {
			if !now.Before(until) {
				delete(h.pageNotFoundUntil, k)
			}
		}
		for len(h.pageNotFoundUntil) >= articlePageNotFoundCacheLimit {
			var oldestKey string
			var oldestUntil time.Time
			for k, until := range h.pageNotFoundUntil {
				if oldestKey == "" || until.Before(oldestUntil) {
					oldestKey = k
					oldestUntil = until
				}
			}
			delete(h.pageNotFoundUntil, oldestKey)
		}
	}
	h.pageNotFoundUntil[id] = now.Add(articlePageNotFoundTTL)
}

func (h *ArticleHandler) GetArticle(c *gin.Context) {
	id := c.Param("id")
	if !isValidArticleID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if h.isPageNotFoundCached(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	cacheKey := "article_" + id
	if cached, found := h.cache.Get(cacheKey); found {
		article, ok := cached.(Article)
		if !ok {
			log.Printf("[Cache] CORRUPTED: %s (type %T), refetching", cacheKey, cached)
			h.cache.Delete(cacheKey)
		} else {
			// Re-validate access: the article may have been unpublished/archived/
			// drafted since it was cached. Without the Outline webhook firing, the
			// cache would otherwise serve a hidden article for the whole TTL.
			// Проверяем не чаще окна ревалидации и под singleflight, чтобы не
			// устраивать поход в Outline на каждый cache-hit.
			if !h.needsRevalidation(id) {
				log.Printf("[Cache] HIT (recently verified): %s", cacheKey)
				c.JSON(http.StatusOK, article)
				return
			}

			result, err, _ := h.sfGroup.Do("verify:"+cacheKey, func() (interface{}, error) {
				servable, err := h.isArticleServable(context.Background(), id)
				if errors.Is(err, ErrOutlineNotFound) {
					// Документ удалён/скрыт: вытесняем fresh и stale, чтобы
					// статья не отдавалась из кэша и не «восстала» из stale.
					h.cache.Evict(cacheKey)
					h.forgetVerified(id)
					return false, nil
				}
				if err != nil {
					// Outline unavailable — serve the cached copy for resilience,
					// but back off retries for the revalidation window.
					log.Printf("[Cache] HIT revalidation failed for %s: %v (serving cached)", cacheKey, err)
					h.markVerified(id)
					return true, nil
				}
				if servable {
					h.markVerified(id)
					return true, nil
				}
				h.cache.Evict(cacheKey)
				h.forgetVerified(id)
				return false, nil
			})
			if err != nil {
				log.Printf("[Cache] HIT revalidation error for %s: %v (serving cached)", cacheKey, err)
				c.JSON(http.StatusOK, article)
				return
			}
			servable, _ := result.(bool)
			if !servable {
				log.Printf("[Cache] HIT but article no longer servable: %s", cacheKey)
				c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
				return
			}
			// Вебхук мог вытеснить запись, пока шла ревалидация. Если запись
			// ещё в кэше — отдаём самую свежую копию; иначе идём на miss.
			if fresh, ok := h.cache.Get(cacheKey); ok {
				if freshArticle, ok := fresh.(Article); ok {
					log.Printf("[Cache] HIT (revalidated): %s", cacheKey)
					c.JSON(http.StatusOK, freshArticle)
					return
				}
			}
		}
	}
	log.Printf("[Cache] MISS: %s", cacheKey)

	// singleflight: параллельные запросы одной статьи делают один вызов
	// documents.info, а не N. Контекст намеренно detached (Background):
	// результат общий для всех ожидающих и не зависит от отмены первого
	// вызывающего; httpClient.Timeout (15s) ограничивает ожидание.
	result, err, _ := h.sfGroup.Do(cacheKey, func() (interface{}, error) {
		return h.loadArticle(context.Background(), id)
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrOutlineNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
			return
		case errors.Is(err, errArticleParse):
			c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to parse article"})
			return
		case errors.Is(err, errArticleVerify):
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to verify article"})
			return
		}
		if article, ok := staleFallback[Article](h.cache, cacheKey); ok {
			log.Printf("[Cache] STALE fallback: %s (outline unavailable)", cacheKey)
			c.JSON(http.StatusOK, article)
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to fetch article"})
		return
	}

	article, ok := result.(Article)
	if !ok {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to fetch article"})
		return
	}
	c.JSON(http.StatusOK, article)
}

// loadArticle загружает статью из Outline, проверяет доступ и кладёт в кэш
// (fresh + stale). Ошибки нормализованы в sentinel-типы (ErrOutlineNotFound,
// errArticleParse, errArticleVerify) либо пробрасываются как есть, чтобы
// вызывающий мог маппить их в HTTP-коды и решать про stale-fallback.
func (h *ArticleHandler) loadArticle(ctx context.Context, id string) (Article, error) {
	cacheKey := "article_" + id
	body := map[string]interface{}{"id": id}
	data, err := h.callOutlineAPI(ctx, "/api/documents.info", body)
	if err != nil {
		if errors.Is(err, ErrOutlineNotFound) {
			h.cache.Evict(cacheKey)
			h.forgetVerified(id)
			h.markPageNotFound(id)
		}
		return Article{}, err
	}

	var doc OutlineDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return Article{}, errArticleParse
	}
	if doc.ID == "" {
		h.cache.Evict(cacheKey)
		h.forgetVerified(id)
		return Article{}, ErrOutlineNotFound
	}

	allowed, collectionName, err := h.canServeDocument(doc)
	if err != nil {
		return Article{}, errArticleVerify
	}
	if !allowed {
		h.cache.Evict(cacheKey)
		h.forgetVerified(id)
		// Скрытая (draft/hidden) статья не должна порождать поток запросов к
		// Outline на каждый URL — помечаем negative-cache, как в ветке 404 выше.
		h.markPageNotFound(id)
		return Article{}, ErrOutlineNotFound
	}

	article := h.mapToArticle(doc, collectionName, 0)
	h.cache.Set(cacheKey, article)
	h.cache.SetStale(cacheKey, article)
	h.markVerified(id)
	h.clearPageNotFound(id)
	return article, nil
}

func (h *ArticleHandler) clearPageNotFound(id string) {
	h.stateMu.Lock()
	defer h.stateMu.Unlock()
	delete(h.pageNotFoundUntil, id)
}

func (h *ArticleHandler) ForgetArticleState(id string) {
	h.clearPageNotFound(id)
	h.forgetVerified(id)
}

func (h *ArticleHandler) ForgetAllState() {
	h.stateMu.Lock()
	h.pageNotFoundUntil = nil
	h.verifiedAt = nil
	h.feedHosts = nil
	h.stateMu.Unlock()
}

// isArticleServable проверяет, что документ по-прежнему публично отдаётся
// (не скрыт/не черновик и в разрешённой коллекции). Используется при cache-hit,
// чтобы скрытая статья не отдавалась из кэша, пока вебхук её не сбросил.
func (h *ArticleHandler) isArticleServable(ctx context.Context, id string) (bool, error) {
	body := map[string]interface{}{"id": id}
	data, err := h.callOutlineAPI(ctx, "/api/documents.info", body)
	if err != nil {
		return false, err
	}
	var doc OutlineDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return false, err
	}
	if doc.ID == "" {
		return false, nil
	}
	allowed, _, err := h.canServeDocument(doc)
	if err != nil {
		return false, err
	}
	return allowed, nil
}

func (h *ArticleHandler) isServiceDocument(id string) bool {
	if id == "" {
		return false
	}
	return id == os.Getenv("USES_DOCUMENT_ID") || id == os.Getenv("ABOUT_DOCUMENT_ID")
}

func (h *ArticleHandler) canServeDocument(doc OutlineDocument) (bool, string, error) {
	if h.isHidden(doc) {
		return false, "", nil
	}
	if h.isServiceDocument(doc.ID) {
		return true, "", nil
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

// fetchServableDocumentByID загружает документ по ID и проверяет, что он
// публично отдаваем (не скрыт/не черновик и в разрешённой коллекции).
// Если документ существует, но не отдаётся публично, возвращается
// ErrOutlineNotFound — вызывающий трактует это как «не найден» (404).
func (h *ArticleHandler) fetchServableDocumentByID(ctx context.Context, id string) (OutlineDocument, error) {
	body := map[string]interface{}{"id": id}
	data, err := h.callOutlineAPI(ctx, "/api/documents.info", body)
	if err != nil {
		return OutlineDocument{}, fmt.Errorf("fetch document %q: %w", id, err)
	}
	var doc OutlineDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return OutlineDocument{}, fmt.Errorf("parse document %q: %w", id, err)
	}
	allowed, _, err := h.canServeDocument(doc)
	if err != nil {
		return OutlineDocument{}, fmt.Errorf("verify document %q access: %w", id, err)
	}
	if !allowed {
		return OutlineDocument{}, ErrOutlineNotFound
	}
	return doc, nil
}

// findServableDocumentByTitle возвращает самый свежий документ, заголовок
// которого совпадает (без учёта регистра) с одним из titles и который
// публично отдаётся. Если подходящего отдаваемого документа нет —
// ErrOutlineNotFound. Раньше здесь брался первый матч в порядке выдачи и
// контроль доступа не применялся вовсе.
func (h *ArticleHandler) findServableDocumentByTitle(titles []string) (OutlineDocument, error) {
	docs, err := h.fetchAllDocs()
	if err != nil {
		return OutlineDocument{}, fmt.Errorf("fetch documents: %w", err)
	}
	var best OutlineDocument
	found := false
	for _, doc := range docs {
		if !matchesAnyTitle(doc.Title, titles) {
			continue
		}
		allowed, _, err := h.canServeDocument(doc)
		if err != nil {
			return OutlineDocument{}, fmt.Errorf("verify document access: %w", err)
		}
		if !allowed {
			continue
		}
		if !found || documentRecencyKey(doc) > documentRecencyKey(best) {
			best = doc
			found = true
		}
	}
	if !found {
		return OutlineDocument{}, ErrOutlineNotFound
	}
	return best, nil
}

func matchesAnyTitle(title string, titles []string) bool {
	for _, t := range titles {
		if strings.EqualFold(title, t) {
			return true
		}
	}
	return false
}

// documentRecencyKey — ключ для выбора самого свежего документа: updatedAt,
// если он пуст, то createdAt. ISO-8601 в UTC сравнимы лексикографически.
func documentRecencyKey(doc OutlineDocument) string {
	if doc.UpdatedAt != "" {
		return doc.UpdatedAt
	}
	return doc.CreatedAt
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
	return cachedFetch(h.cache, &h.sfGroup, "search_index", func() ([]searchEntry, error) {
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
		return idx, nil
	})
}

const (
	// maxSearchQueryLen bounds the query string to keep substring matching cheap.
	maxSearchQueryLen = 200
	// maxSearchResults caps the response size for broad queries.
	maxSearchResults = 50
)

func (h *ArticleHandler) SearchArticles(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusOK, []Article{})
		return
	}
	if utf8.RuneCountInString(query) > maxSearchQueryLen {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Query is too long"})
		return
	}

	index, err := h.getSearchIndex()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch articles"})
		return
	}

	queryLower := strings.ToLower(query)
	// make(..., 0), а не var results []Article: nil-слайс маршалится в null,
	// а контракт эндпоинта — всегда массив (см. пустой запрос выше).
	results := make([]Article, 0)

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

	if len(results) > maxSearchResults {
		results = results[:maxSearchResults]
	}

	c.JSON(http.StatusOK, results)
}

func (h *ArticleHandler) getPublicArticles() ([]Article, error) {
	return cachedFetch(h.cache, &h.sfGroup, "public_articles_processed", func() ([]Article, error) {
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
		for _, art := range articles {
			h.markVerified(art.ID)
		}

		return articles, nil
	})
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

	// make(..., 0), а не nil-слайс: при нуле совпадений фильтр по коллекции
	// должен отдавать []Article{}, а не null (nil маршалится в null).
	feedArticles := make([]Article, 0)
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

	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		MaxConnsPerHost:     50,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  false,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	httpClient := &http.Client{
		Timeout:   15 * time.Second,
		Transport: transport,
	}
	// attachmentClient — отдельный клиент с щедрым таймаутом: общий
	// httpClient.Timeout=15s обрезает скачивание вложений до 50 МБ на медленном
	// соединении. Transport общий (пул соединений не дублируется).
	attachmentClient := &http.Client{
		Timeout:   120 * time.Second,
		Transport: transport,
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
		attachmentClient:      attachmentClient,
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
func optimizeImage(ctx context.Context, body []byte, contentType string) ([]byte, string) {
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

	// Ограничиваем одновременные декодирования семафором: каждый кадр до 64 МП
	// аллоцирует ~256 МБ RGBA, поэтому параллельные запросы не должны декодировать
	// изображения без ограничения. Если слот не освободился за imageDecodeWaitTimeout,
	// отдаём исходные байты без перекодировки, чтобы не блокировать запрос.
	waitCtx, cancel := context.WithTimeout(ctx, imageDecodeWaitTimeout)
	defer cancel()
	select {
	case imageDecodeSem <- struct{}{}:
		defer func() { <-imageDecodeSem }()
	case <-waitCtx.Done():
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

// isSafeAttachmentContentType возвращает true для типов, которые можно отдавать
// без Content-Security-Policy: sandbox (растровые изображения, PDF, текст).
// Всё остальное (HTML, SVG, octet-stream, …) отдаётся под sandbox + nosniff,
// чтобы предотвратить исполнение скриптов из загруженного контента.
func isSafeAttachmentContentType(contentType string) bool {
	base := strings.ToLower(contentType)
	if i := strings.IndexByte(base, ';'); i >= 0 {
		base = strings.TrimSpace(base[:i])
	}
	switch base {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp",
		"image/tiff", "image/avif", "application/pdf", "text/plain":
		return true
	}
	return false
}

// serveAttachment отдаёт вложение из кэша или только что загруженного,
// проставляя заголовки безопасности (nosniff всегда; sandbox для небезопасных
// типов).
func serveAttachment(c *gin.Context, data *AttachmentCache) {
	for k, v := range data.Headers {
		c.Header(k, v)
	}
	c.Header("X-Content-Type-Options", "nosniff")
	if !isSafeAttachmentContentType(data.ContentType) {
		c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	c.Data(http.StatusOK, data.ContentType, data.Body)
}

// attachmentHTTPClient возвращает клиент для скачивания вложений. Отдельный
// attachmentClient имеет щедрый таймаут; в тестах может быть не задан — тогда
// используется общий httpClient.
func (h *ArticleHandler) attachmentHTTPClient() *http.Client {
	if h.attachmentClient != nil {
		return h.attachmentClient
	}
	return h.httpClient
}

// loadAttachment загружает вложение из Outline и оптимизирует изображение.
// Кэш не заполняет: решение о кэшировании принимает вызывающий (зависит от
// If-None-Match и размера). Вызывается внутри singleflight, поэтому не
// привязан к контексту одного запроса (иначе отмена одного запроса сорвала бы
// общий загрузку для всех ожидающих).
func (h *ArticleHandler) loadAttachment(id string) (*AttachmentCache, error) {
	url := h.outlineURL + "/api/attachments.redirect?id=" + id
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+h.apiKey)

	resp, err := h.attachmentHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &attachmentUpstreamError{status: resp.StatusCode}
	}

	limited := io.LimitReader(resp.Body, maxAttachmentSize+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(body) > maxAttachmentSize {
		return nil, errAttachmentTooLarge
	}
	if len(body) == 0 {
		return nil, errAttachmentEmpty
	}

	contentType := resp.Header.Get("Content-Type")
	body, contentType = optimizeImage(context.Background(), body, contentType)

	sum := sha256.Sum256(body)
	etag := fmt.Sprintf(`"att-%s"`, hex.EncodeToString(sum[:16]))

	headers := map[string]string{
		"Cache-Control": attachmentCacheControl,
		"ETag":          etag,
	}
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		headers["Content-Disposition"] = cd
	}

	return &AttachmentCache{
		Body:        body,
		ContentType: contentType,
		ETag:        etag,
		Headers:     headers,
	}, nil
}

// writeAttachmentError маппит ошибку загрузки вложения в HTTP-код: 401/403
// апстрима означают проблему с серверным API-ключом и отдаются как 502,
// остальные статусы апстрима проксируются как есть, «too large» → 413,
// пустое тело/сбой → 502.
func writeAttachmentError(c *gin.Context, err error) {
	var upErr *attachmentUpstreamError
	switch {
	case errors.As(err, &upErr):
		if upErr.status == http.StatusUnauthorized || upErr.status == http.StatusForbidden {
			c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to fetch attachment"})
			return
		}
		c.Status(upErr.status)
	case errors.Is(err, errAttachmentTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Attachment too large"})
	case errors.Is(err, errAttachmentEmpty):
		c.JSON(http.StatusBadGateway, gin.H{"error": "Empty attachment from upstream"})
	default:
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to fetch attachment"})
	}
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

	// Попадание в кэш: отдаём с заголовками безопасности; ETag + If-None-Match → 304.
	if cached, found := h.cache.Get(cacheKey); found {
		if data, ok := cached.(*AttachmentCache); ok {
			if data.ETag != "" && c.GetHeader("If-None-Match") == data.ETag {
				c.Header("Cache-Control", attachmentCacheControl)
				c.Header("ETag", data.ETag)
				c.Status(http.StatusNotModified)
				return
			}
			serveAttachment(c, data)
			return
		}
		h.cache.Delete(cacheKey)
	}

	// Промах кэша: singleflight сворачивает параллельные запросы одного id в один
	// поход к Outline (thundering herd).
	result, err, _ := h.sfGroup.Do(cacheKey, func() (interface{}, error) {
		return h.loadAttachment(id)
	})
	if err != nil {
		writeAttachmentError(c, err)
		return
	}
	data, ok := result.(*AttachmentCache)
	if !ok {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to fetch attachment"})
		return
	}

	// Свежезагруженное вложение с совпадающим If-None-Match → 304 без кэширования.
	if data.ETag != "" && c.GetHeader("If-None-Match") == data.ETag {
		c.Header("Cache-Control", attachmentCacheControl)
		c.Header("ETag", data.ETag)
		c.Status(http.StatusNotModified)
		return
	}

	// Кэшируем только вложения ≤ maxCacheableAttachmentSize; большие отдаются как есть.
	if len(data.Body) <= maxCacheableAttachmentSize {
		h.cache.Set(cacheKey, data)
	}
	serveAttachment(c, data)
}

// FindPublicArticle ищет статью по ID в публичном списке.
// Возвращает (article, nil) — найдена; (nil, nil) — в списке нет;
// (nil, err) — источник недоступен.
func (h *ArticleHandler) FindPublicArticle(id string) (*Article, error) {
	articles, err := h.getPublicArticles()
	if err != nil {
		return nil, err
	}
	for i := range articles {
		if articles[i].ID == id {
			article := articles[i]
			return &article, nil
		}
	}
	return nil, nil
}

func (h *ArticleHandler) GetPublicArticle(id string) (*Article, bool) {
	article, err := h.FindPublicArticle(id)
	if err != nil {
		return nil, false
	}
	return article, article != nil
}

// ArticlePublicStatus проверяет, отдаётся ли статья публично, в обход
// кэшированного списка. (true, nil) — отдаётся; (false, ErrOutlineNotFound) —
// не существует или скрыта; (false, err) — источник недоступен.
func (h *ArticleHandler) ArticlePublicStatus(ctx context.Context, id string) (bool, error) {
	if _, err := h.fetchServableDocumentByID(ctx, id); err != nil {
		return false, err
	}
	return true, nil
}

// ResolveArticlePage определяет, следует ли отдавать страницу /articles/<id>.
// Быстрый путь — кэшированный публичный список; если статьи в нём нет,
// выполняется свежая проверка в Outline (чтобы недавно опубликованные статьи
// не получали 404 при устаревшем кэше или сбое вебхука). Проверка идёт под
// singleflight, а отрицательный результат кэшируется на 60с, чтобы случайные
// URL не создавали поток запросов в Outline. Если источник недоступен,
// страница отдаётся (graceful degradation), а не 404.
func (h *ArticleHandler) ResolveArticlePage(ctx context.Context, id string) bool {
	if !isValidArticleID(id) {
		return false
	}
	if h.isPageNotFoundCached(id) {
		return false
	}
	if article, err := h.FindPublicArticle(id); err == nil && article != nil {
		if !h.isVerified(id) || !h.needsRevalidation(id) {
			return true
		}
		return h.revalidateCachedArticle(id)
	}
	result, _, _ := h.sfGroup.Do("resolve:"+id, func() (interface{}, error) {
		if h.isPageNotFoundCached(id) {
			return false, nil
		}
		// Контекст detached: результат общий для всех ожидающих singleflight,
		// отмена первого запроса не должна срывать проверку остальным.
		if _, err := h.ArticlePublicStatus(context.Background(), id); err != nil {
			if errors.Is(err, ErrOutlineNotFound) {
				h.markPageNotFound(id)
				return false, nil
			}
			return true, nil
		}
		return true, nil
	})
	ok, _ := result.(bool)
	return ok
}

func (h *ArticleHandler) revalidateCachedArticle(id string) bool {
	result, _, _ := h.sfGroup.Do("verify:article_"+id, func() (interface{}, error) {
		servable, err := h.isArticleServable(context.Background(), id)
		if err != nil && !errors.Is(err, ErrOutlineNotFound) {
			h.markVerified(id)
			return true, nil
		}
		if err != nil || !servable {
			h.cache.Evict("article_" + id)
			h.forgetVerified(id)
			h.markPageNotFound(id)
			return false, nil
		}
		h.markVerified(id)
		h.clearPageNotFound(id)
		return true, nil
	})
	ok, _ := result.(bool)
	return ok
}
