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

const fullUsesMarkdownContent = `# My Setup

## Hardware

Моё железо.

### MacBook Pro 16"

Основная рабочая машина.

https://apple.com

### Монитор LG 27"

Внешний монитор для работы.

## Software

### VS Code

Редактор кода.

### GoLand

IDE для Go.
`

func TestParseUsesMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []UsesCategory
	}{
		{
			name:     "Empty content",
			content:  "",
			expected: []UsesCategory{},
		},
		{
			name:    "Full document parsing",
			content: fullUsesMarkdownContent,
			expected: []UsesCategory{
				{
					ID:          "hardware",
					Title:       "Hardware",
					Description: "Моё железо.",
					Items: []UsesItem{
						{
							Name:        "MacBook Pro 16\"",
							Description: "Основная рабочая машина.",
							URL:         "https://apple.com",
						},
						{
							Name:        "Монитор LG 27\"",
							Description: "Внешний монитор для работы.",
							URL:         "",
						},
					},
				},
				{
					ID:          "software",
					Title:       "Software",
					Description: "",
					Items: []UsesItem{
						{
							Name:        "VS Code",
							Description: "Редактор кода.",
							URL:         "",
						},
						{
							Name:        "GoLand",
							Description: "IDE для Go.",
							URL:         "",
						},
					},
				},
			},
		},
		{
			name: "Category without items",
			content: `# Uses

## Hardware

Just a description without items.
`,
			expected: []UsesCategory{
				{
					ID:          "hardware",
					Title:       "Hardware",
					Description: "Just a description without items.",
					Items:       []UsesItem{},
				},
			},
		},
		{
			name: "Category ID generation",
			content: `# Uses

## Dev Tools

### Terminal
`,
			expected: []UsesCategory{
				{
					ID:          "dev-tools",
					Title:       "Dev Tools",
					Description: "",
					Items: []UsesItem{
						{
							Name:        "Terminal",
							Description: "",
							URL:         "",
						},
					},
				},
			},
		},
	}

	opts := cmpopts.EquateEmpty()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseUsesMarkdown(tt.content)

			if diff := cmp.Diff(tt.expected, got, opts); diff != "" {
				t.Errorf("parseUsesMarkdown() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

const sampleUsesMarkdown = `# My Setup

## Hardware

### Laptop

Мой ноутбук.
`

func infoRouteExpectID(doc OutlineDocument) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["id"] != doc.ID {
			http.Error(w, "unexpected id", http.StatusBadRequest)
			return
		}
		okData(w, doc)
	}
}

func newUsesTestHandler(t *testing.T, mock *outlineMock, mutate ...func(*ArticleHandler)) *UsesHandler {
	t.Helper()
	ah := newHTTPTestHandler(t, mock, mutate...)
	return NewUsesHandler(ah, ah.cache)
}

func TestLoadUses(t *testing.T) {
	t.Run("document id from env", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		pub := "2025-01-01T00:00:00Z"
		doc := OutlineDocument{
			ID: "doc-1", Title: "Whatever", Text: sampleUsesMarkdown,
			PublishedAt: &pub, UpdatedAt: "2025-01-02T00:00:00Z",
		}
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRouteExpectID(doc),
		})
		h := newUsesTestHandler(t, mock)

		resp, err := h.loadUses(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(resp.Categories) != 1 || resp.Categories[0].Title != "Hardware" {
			t.Fatalf("categories = %+v", resp.Categories)
		}
		if len(resp.Categories[0].Items) != 1 ||
			resp.Categories[0].Items[0].Name != "Laptop" ||
			resp.Categories[0].Items[0].Description != "Мой ноутбук." {
			t.Errorf("items = %+v", resp.Categories[0].Items)
		}
		if resp.LastUpdated != "2025-01-02T00:00:00Z" {
			t.Errorf("LastUpdated = %q", resp.LastUpdated)
		}
		if mock.count("/api/documents.info") != 1 || mock.count("/api/documents.list") != 0 {
			t.Errorf("calls info=%d list=%d",
				mock.count("/api/documents.info"), mock.count("/api/documents.list"))
		}
		if _, found := h.cache.Get("uses_page"); !found {
			t.Error("expected uses_page to be cached")
		}
	})

	t.Run("title search finds Setup case insensitive", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "1", Title: "Other", Text: "nope"},
				OutlineDocument{ID: "2", Title: "setup", Text: sampleUsesMarkdown, PublishedAt: &pub, UpdatedAt: "u1"},
			),
		})
		h := newUsesTestHandler(t, mock)

		resp, err := h.loadUses(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(resp.Categories) != 1 || resp.Categories[0].Title != "Hardware" {
			t.Errorf("categories = %+v", resp.Categories)
		}
		if resp.LastUpdated != "u1" {
			t.Errorf("LastUpdated = %q, want u1", resp.LastUpdated)
		}
		if mock.count("/api/documents.list") != 1 {
			t.Errorf("documents.list calls = %d, want 1", mock.count("/api/documents.list"))
		}
	})

	t.Run("title search falls back to content", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "u", Title: "uses", Text: "", Content: sampleUsesMarkdown,
				PublishedAt: &pub, UpdatedAt: "2025-03-04T00:00:00Z",
			}),
		})
		h := newUsesTestHandler(t, mock)

		resp, err := h.loadUses(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(resp.Categories) != 1 {
			t.Errorf("categories = %+v", resp.Categories)
		}
		if resp.LastUpdated != "2025-03-04T00:00:00Z" {
			t.Errorf("LastUpdated = %q", resp.LastUpdated)
		}
	})

	t.Run("not found when no matching document", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(OutlineDocument{ID: "1", Title: "Other", Text: "x"}),
		})
		h := newUsesTestHandler(t, mock)
		if _, err := h.loadUses(context.Background()); !errors.Is(err, errUsesNotFound) {
			t.Fatalf("err = %v, want errUsesNotFound", err)
		}
	})

	t.Run("not found when document content empty", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "empty-doc")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "empty-doc", Title: "Uses", PublishedAt: &pub}),
		})
		h := newUsesTestHandler(t, mock)
		if _, err := h.loadUses(context.Background()); !errors.Is(err, errUsesNotFound) {
			t.Fatalf("err = %v, want errUsesNotFound", err)
		}
	})

	t.Run("draft document is not served", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "doc-1", Title: "Uses", Text: sampleUsesMarkdown}),
		})
		h := newUsesTestHandler(t, mock)
		if _, err := h.loadUses(context.Background()); !errors.Is(err, errUsesNotFound) {
			t.Fatalf("err = %v, want errUsesNotFound for unpublished document", err)
		}
	})

	t.Run("title search picks most recent document", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(
				OutlineDocument{ID: "old", Title: "Uses", Text: "old", PublishedAt: &pub, UpdatedAt: "2024-01-01T00:00:00Z"},
				OutlineDocument{ID: "new", Title: "Uses", Text: sampleUsesMarkdown, PublishedAt: &pub, UpdatedAt: "2025-06-01T00:00:00Z"},
			),
		})
		h := newUsesTestHandler(t, mock)
		resp, err := h.loadUses(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if resp.LastUpdated != "2025-06-01T00:00:00Z" {
			t.Errorf("LastUpdated = %q, want most recent document", resp.LastUpdated)
		}
	})

	t.Run("invalid document json yields error", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": rawRoute(`{"ok":true,"data":"not-json"}`),
		})
		h := newUsesTestHandler(t, mock)
		_, err := h.loadUses(context.Background())
		if err == nil || errors.Is(err, errUsesNotFound) {
			t.Fatalf("err = %v, want a parse error (not not-found)", err)
		}
	})

	t.Run("error fetching document by id", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newUsesTestHandler(t, mock)
		_, err := h.loadUses(context.Background())
		if err == nil || errors.Is(err, errUsesNotFound) {
			t.Fatalf("err = %v, want an upstream error (not not-found)", err)
		}
	})

	t.Run("error fetching documents list", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": errorRoute(http.StatusInternalServerError),
		})
		h := newUsesTestHandler(t, mock)
		_, err := h.loadUses(context.Background())
		if err == nil || errors.Is(err, errUsesNotFound) {
			t.Fatalf("err = %v, want an upstream error (not not-found)", err)
		}
	})

	t.Run("cache hit skips api", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{})
		h := newUsesTestHandler(t, mock)
		seeded := UsesResponse{
			Categories:  []UsesCategory{{ID: "cached", Title: "Cached"}},
			LastUpdated: "x",
		}
		h.cache.Set("uses_page", seeded)

		resp, err := h.loadUses(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if diff := cmp.Diff(seeded, resp); diff != "" {
			t.Errorf("response mismatch (-want +got):\n%s", diff)
		}
		if mock.total() != 0 {
			t.Errorf("upstream calls = %d, want 0", mock.total())
		}
	})

	t.Run("corrupted cache is recomputed", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.list": docsRoute(OutlineDocument{
				ID: "u", Title: "Uses", Text: sampleUsesMarkdown, PublishedAt: &pub,
			}),
		})
		h := newUsesTestHandler(t, mock)
		h.cache.Set("uses_page", 123)

		resp, err := h.loadUses(context.Background())
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if len(resp.Categories) != 1 {
			t.Errorf("categories = %+v", resp.Categories)
		}
		if mock.count("/api/documents.list") != 1 {
			t.Errorf("documents.list calls = %d, want 1", mock.count("/api/documents.list"))
		}
	})
}

func TestGetUsesHiddenWithWarmStale(t *testing.T) {
	t.Setenv("USES_DOCUMENT_ID", "doc-1")
	var unavailable atomic.Bool
	hidden := infoRoute(OutlineDocument{ID: "doc-1", Text: sampleUsesMarkdown})
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/documents.info": func(w http.ResponseWriter, r *http.Request) {
			if unavailable.Load() {
				http.Error(w, "upstream failure", http.StatusInternalServerError)
				return
			}
			hidden(w, r)
		},
	})
	h := newUsesTestHandler(t, mock)
	h.cache.SetStale("uses_page", UsesResponse{LastUpdated: "stale"})

	get := func() *httptest.ResponseRecorder {
		return performRequest(t, func(r *gin.Engine) {
			r.GET("/api/uses", h.GetUses)
		}, http.MethodGet, "/api/uses", nil)
	}

	w := get()
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (stale must not resurrect hidden uses doc), body=%s", w.Code, w.Body.String())
	}
	if _, found := h.cache.GetStale("uses_page"); found {
		t.Error("stale uses cache must be evicted after not-found")
	}

	unavailable.Store(true)
	w = get()
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502 (evicted stale must not resurrect hidden uses doc during outage), body=%s", w.Code, w.Body.String())
	}
}

func TestGetUses(t *testing.T) {
	doGet := func(t *testing.T, h *UsesHandler) *httptest.ResponseRecorder {
		t.Helper()
		return performRequest(t, func(r *gin.Engine) {
			r.GET("/api/uses", h.GetUses)
		}, http.MethodGet, "/api/uses", nil)
	}

	t.Run("success", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "doc-1", Text: sampleUsesMarkdown, PublishedAt: &pub, UpdatedAt: "u",
			}),
		})
		h := newUsesTestHandler(t, mock)
		w := doGet(t, h)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
		}
		var resp UsesResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(resp.Categories) != 1 || resp.LastUpdated != "u" {
			t.Errorf("resp = %+v", resp)
		}
	})

	t.Run("not found returns 404", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "empty-doc")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{ID: "empty-doc", PublishedAt: &pub}),
		})
		h := newUsesTestHandler(t, mock)
		w := doGet(t, h)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
		if !strings.Contains(w.Body.String(), "uses page not found in Outline") {
			t.Errorf("body = %s", w.Body.String())
		}
	})

	t.Run("api error returns 502 with generic message", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		h := newUsesTestHandler(t, mock)
		w := doGet(t, h)
		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Failed to load uses page") {
			t.Errorf("body = %s", w.Body.String())
		}
		if strings.Contains(w.Body.String(), "upstream failure") {
			t.Errorf("internal error leaked to client: %s", w.Body.String())
		}
	})
}

func TestUsesServePage(t *testing.T) {
	doServe := func(t *testing.T, h *UsesHandler) *httptest.ResponseRecorder {
		t.Helper()
		return performRequest(t, func(r *gin.Engine) {
			r.GET("/uses", h.ServePage)
		}, http.MethodGet, "/uses", nil)
	}

	t.Run("success renders static content", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		pub := "2025-01-01T00:00:00Z"
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": infoRoute(OutlineDocument{
				ID: "doc-1", Text: sampleUsesMarkdown, PublishedAt: &pub, UpdatedAt: "2025-01-01T00:00:00Z",
			}),
		})
		ah := newHTTPTestHandler(t, mock)
		ah.indexHTML = []byte(testIndexWithAppMarker)
		h := NewUsesHandler(ah, ah.cache)

		w := doServe(t, h)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		body := w.Body.String()
		for _, substr := range []string{
			`<title>Uses | Nikita Redko</title>`,
			`<main class="uses-static">`,
			`<div id="app"><main class="uses-static">`,
			`Laptop`,
		} {
			if !strings.Contains(body, substr) {
				t.Errorf("body should contain %q\n\nbody=%s", substr, body)
			}
		}
	})

	t.Run("error falls back to frontend", func(t *testing.T) {
		t.Setenv("USES_DOCUMENT_ID", "doc-1")
		mock := newOutlineMock(t, map[string]http.HandlerFunc{
			"/api/documents.info": errorRoute(http.StatusInternalServerError),
		})
		ah := newHTTPTestHandler(t, mock)
		ah.indexHTML = []byte(testIndexWithAppMarker)
		h := NewUsesHandler(ah, ah.cache)

		w := doServe(t, h)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, `<title>Uses | Nikita Redko</title>`) {
			t.Errorf("expected SEO title for /uses, body=%s", body)
		}
		if strings.Contains(body, "uses-static") {
			t.Errorf("fallback should not contain rendered uses content: %s", body)
		}
		if !strings.Contains(body, `<div id="app"></div>`) {
			t.Errorf("fallback should keep empty app mount, body=%s", body)
		}
	})
}

func TestExtractStackItem(t *testing.T) {
	tests := []struct {
		name string
		md   string
		want StackItem
	}{
		{
			name: "bold name with em dash description",
			md:   "- **Go** — язык",
			want: StackItem{Name: "Go", Description: "язык"},
		},
		{
			name: "link name with em dash description",
			md:   "- [Postgres](https://pg.org) — БД",
			want: StackItem{Name: "Postgres", URL: "https://pg.org", Description: "БД"},
		},
		{
			name: "dash separator",
			md:   "- Rust - язык",
			want: StackItem{Name: "Rust", Description: "язык"},
		},
		{
			name: "colon separator",
			md:   "- Go : язык",
			want: StackItem{Name: "Go", Description: "язык"},
		},
		{
			name: "plain text becomes name",
			md:   "- Some text",
			want: StackItem{Name: "Some text", Description: ""},
		},
		{
			name: "bold only",
			md:   "- **Go**",
			want: StackItem{Name: "Go", Description: ""},
		},
		{
			name: "em dash without spaces",
			md:   "- Go—desc",
			want: StackItem{Name: "Go", Description: "desc"},
		},
		{
			name: "plain text with spaced em dash",
			md:   "- Go — язык",
			want: StackItem{Name: "Go", Description: "язык"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, src := parseMarkdownListParagraph(t, tt.md)
			got := extractStackItem(p, src)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("extractStackItem() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
