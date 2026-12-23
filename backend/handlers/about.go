package handlers

import (
	"bytes"
	"context"
	"errors"
	"html"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"golang.org/x/sync/singleflight"

	"nikitaredko-backend/cache"
)

type CareerStage struct {
	Period      string   `json:"period"`
	Role        string   `json:"role"`
	Company     string   `json:"company"`
	Description string   `json:"description"`
	Highlights  []string `json:"highlights"`
	Current     bool     `json:"current"`
	Type        string   `json:"type"`
}

type StackItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url,omitempty"`
}

type StackGroup struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Items       []StackItem `json:"items"`
}

type AboutFact struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type AboutResponse struct {
	Intro       string        `json:"intro"`
	Facts       []AboutFact   `json:"facts"`
	Career      []CareerStage `json:"career"`
	Stack       []StackGroup  `json:"stack"`
	LastUpdated string        `json:"lastUpdated"`
}

type AboutHandler struct {
	articleHandler *ArticleHandler
	cache          *cache.Cache
	sfGroup        singleflight.Group
}

func NewAboutHandler(articleHandler *ArticleHandler, cacheManager *cache.Cache) *AboutHandler {
	return &AboutHandler{
		articleHandler: articleHandler,
		cache:          cacheManager,
	}
}

var errAboutNotFound = errors.New("about page not found in Outline")

func (h *AboutHandler) loadAbout(_ context.Context) (AboutResponse, error) {
	return cachedFetch(h.cache, &h.sfGroup, "about_page", func() (AboutResponse, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		var doc OutlineDocument
		var err error

		if aboutDocID := os.Getenv("ABOUT_DOCUMENT_ID"); aboutDocID != "" {
			doc, err = h.articleHandler.fetchServableDocumentByID(ctx, aboutDocID)
		} else {
			doc, err = h.articleHandler.findServableDocumentByTitle([]string{"About", "Обо мне"})
		}
		if err != nil {
			if errors.Is(err, ErrOutlineNotFound) {
				return AboutResponse{}, errAboutNotFound
			}
			return AboutResponse{}, err
		}

		content := doc.Text
		if content == "" {
			content = doc.Content
		}
		if content == "" {
			return AboutResponse{}, errAboutNotFound
		}

		response := parseAboutMarkdown(content)
		response.LastUpdated = doc.UpdatedAt
		return response, nil
	})
}

func (h *AboutHandler) GetAbout(c *gin.Context) {
	response, err := h.loadAbout(c.Request.Context())
	if err != nil {
		if errors.Is(err, errAboutNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		log.Printf("[About] load failed: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to load about page"})
		return
	}
	c.JSON(http.StatusOK, response)
}

// ServePage отдаёт HTML страницы с готовым содержимым для краулеров и AI-агентов.
func (h *AboutHandler) ServePage(c *gin.Context) {
	response, err := h.loadAbout(c.Request.Context())
	if err != nil {
		h.articleHandler.ServeFrontend(c)
		return
	}
	h.articleHandler.serveStaticPage(c, renderAboutStaticHTML(response))
}

func renderAboutStaticHTML(resp AboutResponse) string {
	esc := html.EscapeString
	var b strings.Builder

	b.WriteString(`<main class="about-static">`)
	b.WriteString(`<h1>Привет, я Никита</h1>`)

	if resp.Intro != "" {
		for _, p := range strings.Split(resp.Intro, "\n") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				b.WriteString(`<p>`)
				b.WriteString(esc(trimmed))
				b.WriteString(`</p>`)
			}
		}
	}
	if resp.LastUpdated != "" {
		b.WriteString(`<p class="page-updated"><time datetime="`)
		b.WriteString(esc(resp.LastUpdated))
		b.WriteString(`">`)
		b.WriteString(esc(resp.LastUpdated))
		b.WriteString(`</time></p>`)
	}

	if len(resp.Facts) > 0 {
		b.WriteString(`<section><h2>Факты</h2><ul>`)
		for _, fact := range resp.Facts {
			b.WriteString(`<li><strong>`)
			b.WriteString(esc(fact.Value))
			b.WriteString(`</strong> — `)
			b.WriteString(esc(fact.Label))
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul></section>`)
	}

	if len(resp.Career) > 0 {
		b.WriteString(`<section><h2>Карьера и опыт</h2>`)
		for _, stage := range resp.Career {
			b.WriteString(`<article>`)
			b.WriteString(`<h3>`)
			b.WriteString(esc(stage.Role))
			b.WriteString(`</h3>`)
			if stage.Company != "" {
				b.WriteString(`<p>`)
				b.WriteString(esc(stage.Company))
				b.WriteString(`</p>`)
			}
			if stage.Period != "" {
				b.WriteString(`<p><time>`)
				b.WriteString(esc(stage.Period))
				b.WriteString(`</time></p>`)
			}
			if stage.Description != "" {
				b.WriteString(`<p>`)
				b.WriteString(esc(stage.Description))
				b.WriteString(`</p>`)
			}
			if len(stage.Highlights) > 0 {
				b.WriteString(`<ul>`)
				for _, hl := range stage.Highlights {
					b.WriteString(`<li>`)
					b.WriteString(esc(hl))
					b.WriteString(`</li>`)
				}
				b.WriteString(`</ul>`)
			}
			b.WriteString(`</article>`)
		}
		b.WriteString(`</section>`)
	}

	if len(resp.Stack) > 0 {
		b.WriteString(`<section><h2>Технологический стек</h2>`)
		for _, group := range resp.Stack {
			b.WriteString(`<section><h3>`)
			b.WriteString(esc(group.Title))
			b.WriteString(`</h3>`)
			if group.Description != "" {
				b.WriteString(`<p>`)
				b.WriteString(esc(group.Description))
				b.WriteString(`</p>`)
			}
			if len(group.Items) > 0 {
				b.WriteString(`<ul>`)
				for _, item := range group.Items {
					b.WriteString(`<li>`)
					if isHTTPURL(item.URL) {
						b.WriteString(`<a href="`)
						b.WriteString(esc(item.URL))
						b.WriteString(`" rel="noopener noreferrer">`)
						b.WriteString(esc(item.Name))
						b.WriteString(`</a>`)
					} else {
						b.WriteString(esc(item.Name))
					}
					if item.Description != "" {
						b.WriteString(` — `)
						b.WriteString(esc(item.Description))
					}
					b.WriteString(`</li>`)
				}
				b.WriteString(`</ul>`)
			}
			b.WriteString(`</section>`)
		}
		b.WriteString(`</section>`)
	}

	b.WriteString(`</main>`)
	return b.String()
}

// typeRules maps a stage type to its matching patterns. It is an ordered
// slice (not a map) so pattern matching is deterministic: when a string
// matches patterns of several types, the first rule in this order wins.
// Explicit markers are checked first; the generic "проект" marker is a
// fallback so "Работа над проектом" stays work while "Личный проект" is pet.
// guessStageType still falls back to "work" when nothing matches.
var typeRules = []struct {
	Type     string
	Patterns []string
}{
	{"freelance", []string{"freelance", "фриланс"}},
	{"education", []string{"study", "education", "уч", "стаж", "колледж", "универ"}},
	{"opensource", []string{"opensource", "open source", "github", "контрибуц"}},
	{"community", []string{"community", "сообщество", "митап", "доклад"}},
	{"pet", []string{"pet", "пет", "personal", "инди", "свои"}},
	{"work", []string{"work", "job", "работ", "служба"}},
	{"pet", []string{"проект"}},
}

func parseAboutMarkdown(content string) AboutResponse {
	var resp AboutResponse
	resp.Facts = []AboutFact{}
	resp.Career = []CareerStage{}
	resp.Stack = []StackGroup{}

	md := goldmark.New()
	reader := text.NewReader([]byte(content))
	doc := md.Parser().Parse(reader)
	source := []byte(content)
	section := ""
	var introBuf bytes.Buffer
	var currentStage *CareerStage
	var currentGroup *StackGroup

	flushStage := func() {
		if currentStage != nil {
			resp.Career = append(resp.Career, *currentStage)
			currentStage = nil
		}
	}
	flushGroup := func() {
		if currentGroup != nil {
			resp.Stack = append(resp.Stack, *currentGroup)
			currentGroup = nil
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
				flushStage()
				flushGroup()
				title := strings.ToLower(renderNodeText(v, source))
				switch {
				case strings.Contains(title, "карьер") || strings.Contains(title, "career") || strings.Contains(title, "опыт"):
					section = "career"
				case strings.Contains(title, "стек") || strings.Contains(title, "stack") || strings.Contains(title, "технолог") || strings.Contains(title, "навык") || strings.Contains(title, "skill"):
					section = "stack"
				case strings.Contains(title, "факт") || strings.Contains(title, "fact") || strings.Contains(title, "цифр"):
					section = "facts"
				default:
					section = "other"
				}
				return ast.WalkSkipChildren, nil

			case 3:
				txt := renderNodeText(v, source)
				switch section {
				case "career":
					flushStage()
					currentStage = parseCareerHeader(txt)
				case "stack":
					flushGroup()
					currentGroup = &StackGroup{
						ID:    strings.ToLower(strings.ReplaceAll(txt, " ", "-")),
						Title: txt,
						Items: []StackItem{},
					}
				}
				return ast.WalkSkipChildren, nil
			}

		case *ast.ListItem:
			switch section {
			case "career":
				if currentStage != nil {
					currentStage.Highlights = append(currentStage.Highlights, renderNodeText(v, source))
				}
			case "stack":
				if currentGroup != nil {
					if p := getFirstParagraph(v); p != nil {
						currentGroup.Items = append(currentGroup.Items, extractStackItem(p, source))
					}
				}
			case "facts":
				if p := getFirstParagraph(v); p != nil {
					resp.Facts = append(resp.Facts, extractFact(p, source))
				}
			}
			return ast.WalkSkipChildren, nil

		case *ast.Paragraph, *ast.TextBlock:
			if _, isListItem := n.Parent().(*ast.ListItem); isListItem {
				return ast.WalkSkipChildren, nil
			}

			switch section {
			case "":
				introBuf.WriteString(renderNodeText(v, source))
				introBuf.WriteString("\n")
			case "career":
				if currentStage != nil {
					if currentStage.Description != "" {
						currentStage.Description += " "
					}
					currentStage.Description += renderNodeText(v, source)
				}
			case "stack":
				if currentGroup != nil && currentGroup.Description == "" {
					currentGroup.Description = renderNodeText(v, source)
				}
			}

			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})
	flushStage()
	flushGroup()

	resp.Intro = strings.TrimSpace(introBuf.String())
	return resp
}

func extractStackItem(n ast.Node, source []byte) StackItem {
	item := StackItem{}
	var descBuilder strings.Builder
	foundName := false

	separators := []string{" — ", " - ", " : ", "—"}

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if !foundName {
			if link, ok := c.(*ast.Link); ok {
				item.Name = renderNodeText(link, source)
				item.URL = string(link.Destination)
				foundName = true
				continue
			}
			if emp, ok := c.(*ast.Emphasis); ok && emp.Level == 2 {
				item.Name = renderNodeText(emp, source)
				foundName = true
				continue
			}

			txt := renderNodeTextRaw(c, source)
			sepFound := false
			for _, sep := range separators {
				if idx := strings.Index(txt, sep); idx > 0 {
					item.Name = strings.TrimSpace(txt[:idx])
					descBuilder.WriteString(txt[idx+len(sep):])
					foundName = true
					sepFound = true
					break
				}
			}

			if !sepFound {
				descBuilder.WriteString(txt)
			}
			continue
		}
		descBuilder.WriteString(renderNodeTextRaw(c, source))
	}

	if !foundName {
		item.Name = strings.TrimSpace(descBuilder.String())
		descBuilder.Reset()
	}

	desc := descBuilder.String()
	desc = strings.TrimLeft(desc, " —-:")
	item.Description = strings.TrimSpace(desc)

	return item
}

func extractFact(n ast.Node, source []byte) AboutFact {
	fact := AboutFact{}
	var descBuilder strings.Builder
	foundValue := false

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if !foundValue {
			if emp, ok := c.(*ast.Emphasis); ok && emp.Level == 2 {
				fact.Value = renderNodeText(emp, source)
				foundValue = true
				continue
			}
		}
		descBuilder.WriteString(renderNodeTextRaw(c, source))
	}

	desc := descBuilder.String()
	desc = strings.TrimLeft(desc, " —-:")
	fact.Label = strings.TrimSpace(desc)

	return fact
}

func parseCareerHeader(header string) *CareerStage {
	parts := strings.Split(header, "|")
	stage := &CareerStage{Highlights: []string{}}

	// strings.Split always returns at least one element, so parts[0] is safe.
	stage.Period = strings.TrimSpace(parts[0])
	if len(parts) >= 2 {
		stage.Role = strings.TrimSpace(parts[1])
	}
	if len(parts) >= 3 {
		stage.Company = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		raw := strings.TrimSpace(parts[3])
		if idx := strings.Index(strings.ToLower(raw), "type:"); idx != -1 {
			raw = strings.TrimSpace(raw[idx+5:])
		}
		stage.Type = normalizeStageType(raw)
	}

	if stage.Type == "" {
		stage.Type = guessStageType(stage)
	}

	lower := strings.ToLower(stage.Period)
	stage.Current = strings.Contains(lower, "н.в") ||
		strings.Contains(lower, "now") ||
		strings.Contains(lower, "present") ||
		strings.Contains(lower, "по наст")

	return stage
}

func normalizeStageType(s string) string {
	clean := strings.ToLower(s)
	for _, rule := range typeRules {
		for _, pattern := range rule.Patterns {
			if strings.Contains(clean, pattern) {
				return rule.Type
			}
		}
	}
	if clean == "" {
		return ""
	}
	return "other"
}

func guessStageType(stage *CareerStage) string {
	text := strings.ToLower(stage.Role + " " + stage.Company)
	for _, rule := range typeRules {
		for _, pattern := range rule.Patterns {
			if strings.Contains(text, pattern) {
				return rule.Type
			}
		}
	}
	return "work"
}
