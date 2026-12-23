package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// TODO: перенести текст в test_about.md
const fullMarkdownContent = `# About Me

Я разработчик из Бурмалды. Люблю Go и Vue.

## Факты

- **5+ лет** — опыт в разработке
- **12** — проектов в продакшене
- **3** — конференции с докладами

## Карьера

### 2023 — н.в. | Senior Backend Developer | TechCorp | type: work

Описание текущей роли.

- Мигрировал монолит на микросервисы
- Настроил CI/CD пайплайн

### 2020 — 2023 | Junior Developer | StartupInc | type: work

Первый опыт работы.

## Стек

### Backend

Основной стек для серверной части.

- **Go** — основной язык
- [PostgreSQL](https://postgresql.org) — реляционная БД

### Frontend

- **Vue 3** — SPA-фреймворк
`

func TestParseAboutMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected AboutResponse
	}{
		{
			name:    "Empty Content",
			content: "",
			expected: AboutResponse{
				Intro:  "",
				Facts:  []AboutFact{},
				Career: []CareerStage{},
				Stack:  []StackGroup{},
			},
		},
		{
			name:    "Full Document Parsing",
			content: fullMarkdownContent,
			expected: AboutResponse{
				Intro: "Я разработчик из Бурмалды. Люблю Go и Vue.",
				Facts: []AboutFact{
					{Value: "5+ лет", Label: "опыт в разработке"},
					{Value: "12", Label: "проектов в продакшене"},
					{Value: "3", Label: "конференции с докладами"},
				},
				Career: []CareerStage{
					{
						Period:      "2023 — н.в.",
						Role:        "Senior Backend Developer",
						Company:     "TechCorp",
						Type:        "work",
						Current:     true,
						Highlights:  []string{"Мигрировал монолит на микросервисы", "Настроил CI/CD пайплайн"},
						Description: "Описание текущей роли.",
					},
					{
						Period:      "2020 — 2023",
						Role:        "Junior Developer",
						Company:     "StartupInc",
						Type:        "work",
						Current:     false,
						Highlights:  []string{},
						Description: "Первый опыт работы.",
					},
				},
				Stack: []StackGroup{
					{
						ID:          "backend",
						Title:       "Backend",
						Description: "Основной стек для серверной части.",
						Items: []StackItem{
							{Name: "Go", Description: "основной язык"},
							{Name: "PostgreSQL", URL: "https://postgresql.org", Description: "реляционная БД"},
						},
					},
					{
						ID:          "frontend",
						Title:       "Frontend",
						Description: "",
						Items: []StackItem{
							{Name: "Vue 3", Description: "SPA-фреймворк"},
						},
					},
				},
			},
		},
		{
			name:    "Stack Item Separator Dash",
			content: "## Стек\n### Backend\n- **Go** — основной язык разработки",
			expected: AboutResponse{
				Facts:  []AboutFact{},
				Career: []CareerStage{},
				Stack: []StackGroup{
					{
						ID:          "backend",
						Title:       "Backend",
						Description: "",
						Items: []StackItem{
							{Name: "Go", Description: "основной язык разработки"},
						},
					},
				},
			},
		},
	}

	opts := cmpopts.EquateEmpty()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseAboutMarkdown(tt.content)

			if diff := cmp.Diff(tt.expected, got, opts); diff != "" {
				t.Errorf("parseAboutMarkdown() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseCareerHeader(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  *CareerStage
	}{
		{
			name:  "Full header",
			input: "2020 — 2023 | Middle Developer | CompanyX | type: freelance",
			want: &CareerStage{
				Period: "2020 — 2023", Role: "Middle Developer",
				Company: "CompanyX", Type: "freelance", Current: false,
				Highlights: []string{},
			},
		},
		{
			name:  "Minimal header (guesses type)",
			input: "2020 | Developer",
			want: &CareerStage{
				Period: "2020", Role: "Developer",
				Company: "", Type: "work", Current: false,
				Highlights: []string{},
			},
		},
		{
			name:  "Current period (russian 'н.в.')",
			input: "2023 — н.в. | Dev | Co",
			want: &CareerStage{
				Period: "2023 — н.в.", Role: "Dev",
				Company: "Co", Type: "work", Current: true,
				Highlights: []string{},
			},
		},
		{
			name:  "Current period (english 'now')",
			input: "2023 — now | Dev | Co",
			want: &CareerStage{
				Period: "2023 — now", Role: "Dev",
				Company: "Co", Type: "work", Current: true,
				Highlights: []string{},
			},
		},
		{
			name:  "Current period (english 'present')",
			input: "2023 — present | Dev | Co",
			want: &CareerStage{
				Period: "2023 — present", Role: "Dev",
				Company: "Co", Type: "work", Current: true,
				Highlights: []string{},
			},
		},
		{
			name:  "Not current period",
			input: "2020 — 2023 | Dev | Co",
			want: &CareerStage{
				Period: "2020 — 2023", Role: "Dev",
				Company: "Co", Type: "work", Current: false,
				Highlights: []string{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseCareerHeader(tt.input)

			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("parseCareerHeader() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNormalizeStageType(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"work", "work"},
		{"работа в компании", "work"},
		{"pet project", "pet"},
		{"пет-проект", "pet"},
		{"freelance", "freelance"},
		{"фриланс", "freelance"},
		{"education", "education"},
		{"колледж", "education"},
		{"opensource", "opensource"},
		{"github контрибуции", "opensource"},
		{"community", "community"},
		{"", ""},
		{"unknown_type", "other"},
		// Intersection: matches both "фриланс" (freelance) and "работ" (work).
		// Specific markers win over the generic "work" fallback.
		{"фриланс-работа", "freelance"},
		// Generic "проект" marker must not override explicit markers.
		{"Работа над проектом", "work"},
		{"учебный проект", "education"},
		{"open source проект", "opensource"},
		{"фриланс-проект", "freelance"},
		{"личный проект", "pet"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := normalizeStageType(tt.input); got != tt.want {
				t.Errorf("normalizeStageType(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGuessStageType(t *testing.T) {
	tests := []struct {
		name    string
		role    string
		company string
		want    string
	}{
		{"Corporate work", "Backend Developer", "TechCorp", "work"},
		{"Pet project", "Author", "My Pet Project", "pet"},
		{"Education", "Student", "Университет", "education"},
		{"Open Source", "Contributor", "GitHub OSS", "opensource"},
		// Intersection: role matches "работ" (work), company matches "фриланс"
		// (freelance). Specific markers win over the generic "work" fallback.
		{"Freelance beats work", "Разработчик", "фриланс", "freelance"},
		{"Work beats generic project marker", "Работа над проектом", "", "work"},
		{"Project marker alone means pet", "Проект X", "", "pet"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stage := &CareerStage{Role: tt.role, Company: tt.company}
			if got := guessStageType(stage); got != tt.want {
				t.Errorf("guessStageType(%q, %q) = %q, want %q", tt.role, tt.company, got, tt.want)
			}
		})
	}
}

func newAboutTestHandler(t *testing.T, mock *outlineMock, mutate ...func(*ArticleHandler)) *AboutHandler {
	t.Helper()
	ah := newHTTPTestHandler(t, mock, mutate...)
	return NewAboutHandler(ah, ah.cache)
}

func TestLoadAbout(t *testing.T) {
	t.Run("document id from env", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		pub := "2025-01-01T00:00:00Z"
		doc := OutlineDocument{
			ID: "about-1", Title: "Whatever", Text: fullMarkdownContent,
			PublishedAt: &pub, UpdatedAt: "2025-01-02T00:00:00Z",
		}
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRouteExpectID(doc),
		})
		h := newAboutTestHandler(t, mock)

		resp, err := h.loadAbout(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if resp.Intro != "Я разработчик из Бурмалды. Люблю Go и Vue." {
			t.Errorf("Intro = %q", resp.Intro)
		}
		if len(resp.Facts) != 3 {
			t.Errorf("Facts len = %d, want 3", len(resp.Facts))
		}
		if resp.LastUpdated != "2025-01-02T00:00:00Z" {
			t.Errorf("LastUpdated = %q", resp.LastUpdated)
		}
		if mock.count("/api/documents.info") != 1 || mock.count("/api/documents.list") != 0 {
			t.Errorf("calls info=%d list=%d",
				mock.count("/api/documents.info"), mock.count("/api/documents.list"))
		}
		if _, found := h.cache.Get("about_page"); !found {
			t.Error("expected about_page to be cached")
		}
	})

	t.Run("title search finds About case insensitive", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "1", Title: "Other", Text: "nope"},
				OutlineDocument{ID: "2", Title: "about", Text: fullMarkdownContent, PublishedAt: &pub, UpdatedAt: "u1"},
			),
		})
		h := newAboutTestHandler(t, mock)

		resp, err := h.loadAbout(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !strings.Contains(resp.Intro, "Я разработчик") {
			t.Errorf("Intro = %q", resp.Intro)
		}
		if resp.LastUpdated != "u1" {
			t.Errorf("LastUpdated = %q, want u1", resp.LastUpdated)
		}
		if mock.count("/api/documents.list") != 1 {
			t.Errorf("documents.list calls = %d, want 1", mock.count("/api/documents.list"))
		}
	})

	t.Run("title search finds russian title and content fallback", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "a", Title: "обо мне", Text: "", Content: fullMarkdownContent,
				PublishedAt: &pub, UpdatedAt: "2025-03-04T00:00:00Z",
			}),
		})
		h := newAboutTestHandler(t, mock)

		resp, err := h.loadAbout(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !strings.Contains(resp.Intro, "Я разработчик") {
			t.Errorf("Intro = %q", resp.Intro)
		}
		if resp.LastUpdated != "2025-03-04T00:00:00Z" {
			t.Errorf("LastUpdated = %q", resp.LastUpdated)
		}
	})

	t.Run("not found when no matching document", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(OutlineDocument{ID: "1", Title: "Other", Text: "x"}),
		})
		h := newAboutTestHandler(t, mock)
		if _, err := h.loadAbout(context.Background()); !errors.Is(err, errAboutNotFound) {
			t.Fatalf("err = %v, want errAboutNotFound", err)
		}
	})

	t.Run("not found when document content empty", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "empty-doc")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "empty-doc", Title: "About", PublishedAt: &pub}),
		})
		h := newAboutTestHandler(t, mock)
		if _, err := h.loadAbout(context.Background()); !errors.Is(err, errAboutNotFound) {
			t.Fatalf("err = %v, want errAboutNotFound", err)
		}
	})

	t.Run("draft document is not served", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "about-1", Title: "About", Text: fullMarkdownContent}),
		})
		h := newAboutTestHandler(t, mock)
		if _, err := h.loadAbout(context.Background()); !errors.Is(err, errAboutNotFound) {
			t.Fatalf("err = %v, want errAboutNotFound for unpublished document", err)
		}
	})

	t.Run("title search picks most recent document", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "old", Title: "About", Text: "old content", PublishedAt: &pub, UpdatedAt: "2024-01-01T00:00:00Z"},
				OutlineDocument{ID: "new", Title: "About", Text: "new content", PublishedAt: &pub, UpdatedAt: "2025-06-01T00:00:00Z"},
			),
		})
		h := newAboutTestHandler(t, mock)
		resp, err := h.loadAbout(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if resp.LastUpdated != "2025-06-01T00:00:00Z" {
			t.Errorf("LastUpdated = %q, want most recent document", resp.LastUpdated)
		}
	})

	t.Run("invalid document json yields error", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": rawRoute(`{"ok":true,"data":"not-json"}`),
		})
		h := newAboutTestHandler(t, mock)
		_, err := h.loadAbout(context.Background())
		if err == nil || errors.Is(err, errAboutNotFound) {
			t.Fatalf("err = %v, want a parse error (not not-found)", err)
		}
	})

	t.Run("error fetching document by id", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newAboutTestHandler(t, mock)
		_, err := h.loadAbout(context.Background())
		if err == nil || errors.Is(err, errAboutNotFound) {
			t.Fatalf("err = %v, want an upstream error (not not-found)", err)
		}
	})

	t.Run("error fetching documents list", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": errorRoute(http.StatusInternalServerError),
		})
		h := newAboutTestHandler(t, mock)
		_, err := h.loadAbout(context.Background())
		if err == nil || errors.Is(err, errAboutNotFound) {
			t.Fatalf("err = %v, want an upstream error (not not-found)", err)
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newAboutTestHandler(t, mock)
		seeded := AboutResponse{
			Intro:       "cached",
			Facts:       []AboutFact{},
			Career:      []CareerStage{},
			Stack:       []StackGroup{},
			LastUpdated: "x",
		}
		h.cache.Set("about_page", seeded)

		resp, err := h.loadAbout(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if diff := cmp.Diff(seeded, resp, cmpopts.EquateEmpty()); diff != "" {
			t.Errorf("response mismatch (-want +got):\n%s", diff)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("corrupted cache is recomputed", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "a", Title: "About", Text: fullMarkdownContent, PublishedAt: &pub,
			}),
		})
		h := newAboutTestHandler(t, mock)
		h.cache.Set("about_page", 123)

		resp, err := h.loadAbout(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if !strings.Contains(resp.Intro, "Я разработчик") {
			t.Errorf("Intro = %q", resp.Intro)
		}
		if mock.count("/api/documents.list") != 1 {
			t.Errorf("documents.list calls = %d, want 1", mock.count("/api/documents.list"))
		}
	})
}

func TestGetAbout(t *testing.T) {
	doGet := func(t *testing.T, h *AboutHandler) *httptest.ResponseRecorder {
		t.Helper()
		return performRequest(t, func(r *gin.Engine) {
			r.GET("/api/about", h.GetAbout)
		}, http.MethodGet, "/api/about", nil)
	}

	t.Run("success", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "about-1", Text: fullMarkdownContent, PublishedAt: &pub, UpdatedAt: "u",
			}),
		})
		h := newAboutTestHandler(t, mock)
		w := doGet(t, h)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		var resp AboutResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !strings.Contains(resp.Intro, "Я разработчик") || resp.LastUpdated != "u" {
			t.Errorf("resp = %+v", resp)
		}
	})

	t.Run("not found returns 404", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "empty-doc")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "empty-doc", PublishedAt: &pub}),
		})
		h := newAboutTestHandler(t, mock)
		w := doGet(t, h)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if !strings.Contains(w.Body.String(), "about page not found in Outline") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("api error returns 502 with generic message", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newAboutTestHandler(t, mock)
		w := doGet(t, h)
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to load about page") {
			t.Errorf("body = %s", w.Body.String())
		}
		if strings.Contains(w.Body.String(), "upstream failure") {
			t.Errorf("internal error leaked to client: %s", w.Body.String())
		}
	})
}

func TestAboutServePage(t *testing.T) {
	doServe := func(t *testing.T, h *AboutHandler) *httptest.ResponseRecorder {
		t.Helper()
		return performRequest(t, func(r *gin.Engine) {
			r.GET("/about", h.ServePage)
		}, http.MethodGet, "/about", nil)
	}

	t.Run("success renders static content", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "about-1", Text: fullMarkdownContent, PublishedAt: &pub, UpdatedAt: "2025-01-01T00:00:00Z",
			}),
		})
		ah := newHTTPTestHandler(t, mock)
		ah.indexHTML = []byte(testIndexWithAppMarker)
		h := NewAboutHandler(ah, ah.cache)

		w := doServe(t, h)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		body := w.Body.String()
		for _, substr := range []string{
			`<title>Обо мне | Nikita Redko</title>`,
			`<main class="about-static">`,
			`<div id="app"><main class="about-static">`,
			`Привет, я Никита`,
		} {
			if !strings.Contains(body, substr) {
				t.Errorf("body should contain %q\n\nbody=%s", substr, body)
			}
		}
	})

	t.Run("error falls back to frontend", func(t *testing.T) {
		t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		ah := newHTTPTestHandler(t, mock)
		ah.indexHTML = []byte(testIndexWithAppMarker)
		h := NewAboutHandler(ah, ah.cache)

		w := doServe(t, h)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, `<title>Обо мне | Nikita Redko</title>`) {
			t.Errorf("expected SEO title for /about, body=%s", body)
		}
		if strings.Contains(body, "about-static") {
			t.Errorf("fallback should not contain rendered about content: %s", body)
		}
		if !strings.Contains(body, `<div id="app"></div>`) {
			t.Errorf("fallback should keep empty app mount, body=%s", body)
		}
	})
}

func TestExtractFact(t *testing.T) {
	tests := []struct {
		name string
		md   string
		want AboutFact
	}{
		{
			name: "bold value with em dash label",
			md:   "- **5+ лет** — опыт",
			want: AboutFact{Value: "5+ лет", Label: "опыт"},
		},
		{
			name: "plain text becomes label",
			md:   "- просто текст",
			want: AboutFact{Value: "", Label: "просто текст"},
		},
		{
			name: "numeric value",
			md:   "- **12** — проектов",
			want: AboutFact{Value: "12", Label: "проектов"},
		},
		{
			name: "value without label",
			md:   "- **something**",
			want: AboutFact{Value: "something", Label: ""},
		},
		{
			name: "second emphasis goes to label",
			md:   "- **A** and **B**",
			want: AboutFact{Value: "A", Label: "and B"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, src := parseMarkdownListParagraph(t, tt.md)
			got := extractFact(p, src)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("extractFact() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGetAboutHiddenWithWarmStale(t *testing.T) {
	t.Setenv("ABOUT_DOCUMENT_ID", "about-1")
	var unavailable atomic.Bool
	hidden := infoRoute(OutlineDocument{ID: "about-1", Text: fullMarkdownContent})
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			if unavailable.Load() {
				http.Error(w, "upstream failure", http.StatusInternalServerError)
				return
			}
			hidden(w, r)
		},
	})
	h := newAboutTestHandler(t, mock)
	h.cache.SetStale("about_page", AboutResponse{Intro: "stale"})

	w := performRequest(t, func(r *gin.Engine) {
		r.GET("/api/about", h.GetAbout)
	}, http.MethodGet, "/api/about", nil)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (stale must not resurrect hidden doc), body=%s", w.Code, w.Body.String())
	}
	if _, found := h.cache.GetStale("about_page"); found {
		t.Error("stale about cache must be evicted after not-found")
	}

	unavailable.Store(true)
	w = performRequest(t, func(r *gin.Engine) {
		r.GET("/api/about", h.GetAbout)
	}, http.MethodGet, "/api/about", nil)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502 (evicted stale must not resurrect hidden doc during outage), body=%s", w.Code, w.Body.String())
	}
}
