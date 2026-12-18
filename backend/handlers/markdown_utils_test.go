package handlers

import (
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

func parseMarkdownDoc(src string, linkify bool) ast.Node {
	var opts []goldmark.Option
	if linkify {
		opts = append(opts, goldmark.WithExtensions(extension.NewLinkify(
			extension.WithLinkifyAllowedProtocols([]string{"http:", "https:"}),
		)))
	}
	md := goldmark.New(opts...)
	return md.Parser().Parse(text.NewReader([]byte(src)))
}

func parseMarkdownListParagraph(t *testing.T, md string) (ast.Node, []byte) {
	t.Helper()
	src := []byte(md)
	doc := goldmark.New().Parser().Parse(text.NewReader(src))
	list, ok := doc.FirstChild().(*ast.List)
	if !ok {
		t.Fatalf("first child is %T, want *ast.List", doc.FirstChild())
	}
	item, ok := list.FirstChild().(*ast.ListItem)
	if !ok {
		t.Fatalf("first list child is %T, want *ast.ListItem", list.FirstChild())
	}
	p := getFirstParagraph(item)
	if p == nil {
		t.Fatal("list item has no paragraph")
	}
	return p, src
}

func TestRenderNodeText(t *testing.T) {
	t.Run("paragraph", func(t *testing.T) {
		src := "Hello world"
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(getFirstParagraph(doc), []byte(src))
		if got != "Hello world" {
			t.Errorf("got = %q, want %q", got, "Hello world")
		}
	})

	t.Run("heading", func(t *testing.T) {
		src := "# Title"
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(doc.FirstChild(), []byte(src))
		if got != "Title" {
			t.Errorf("got = %q, want Title", got)
		}
	})

	t.Run("bold", func(t *testing.T) {
		src := "**bold** text"
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(getFirstParagraph(doc), []byte(src))
		if got != "bold text" {
			t.Errorf("got = %q, want %q", got, "bold text")
		}
	})

	t.Run("inline link label", func(t *testing.T) {
		src := "[label](https://example.com)"
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(getFirstParagraph(doc), []byte(src))
		if got != "label" {
			t.Errorf("got = %q, want label", got)
		}
	})

	t.Run("soft line break", func(t *testing.T) {
		src := "line1\nline2"
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(getFirstParagraph(doc), []byte(src))
		if got != "line1 line2" {
			t.Errorf("got = %q, want %q", got, "line1 line2")
		}
	})

	t.Run("hard line break", func(t *testing.T) {
		src := "line1  \nline2"
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(getFirstParagraph(doc), []byte(src))
		if got != "line1 line2" {
			t.Errorf("got = %q, want %q", got, "line1 line2")
		}
	})

	t.Run("ast string node", func(t *testing.T) {
		node := ast.NewString([]byte("raw"))
		got := renderNodeText(node, nil)
		if got != "raw" {
			t.Errorf("got = %q, want raw", got)
		}
	})

	t.Run("trims whitespace", func(t *testing.T) {
		src := "  padded  "
		doc := parseMarkdownDoc(src, false)
		got := renderNodeText(getFirstParagraph(doc), []byte(src))
		if got != "padded" {
			t.Errorf("got = %q, want padded", got)
		}
	})
}

func TestRenderNodeTextSkipAutoLinks(t *testing.T) {
	t.Run("auto link text is skipped", func(t *testing.T) {
		src := "Visit https://example.com now"
		doc := parseMarkdownDoc(src, true)
		got := renderNodeTextSkipAutoLinks(getFirstParagraph(doc), []byte(src))
		if got != "Visit now" {
			t.Errorf("got = %q, want %q", got, "Visit now")
		}
	})

	t.Run("regular link label is preserved", func(t *testing.T) {
		src := "[label](https://example.com)"
		doc := parseMarkdownDoc(src, true)
		got := renderNodeTextSkipAutoLinks(getFirstParagraph(doc), []byte(src))
		if got != "label" {
			t.Errorf("got = %q, want label", got)
		}
	})

	t.Run("plain text and bold preserved", func(t *testing.T) {
		src := "**bold** text"
		doc := parseMarkdownDoc(src, true)
		got := renderNodeTextSkipAutoLinks(getFirstParagraph(doc), []byte(src))
		if got != "bold text" {
			t.Errorf("got = %q, want %q", got, "bold text")
		}
	})
}

func TestFindFirstURL(t *testing.T) {
	t.Run("link destination", func(t *testing.T) {
		src := "[text](https://example.com)"
		doc := parseMarkdownDoc(src, false)
		got := findFirstURL(getFirstParagraph(doc), []byte(src))
		if got != "https://example.com" {
			t.Errorf("got = %q, want https://example.com", got)
		}
	})

	t.Run("auto link", func(t *testing.T) {
		src := "see https://example.com now"
		doc := parseMarkdownDoc(src, true)
		got := findFirstURL(getFirstParagraph(doc), []byte(src))
		if got != "https://example.com" {
			t.Errorf("got = %q, want https://example.com", got)
		}
	})

	t.Run("first link wins", func(t *testing.T) {
		src := "[first](https://first.com) and [second](https://second.com)"
		doc := parseMarkdownDoc(src, false)
		got := findFirstURL(getFirstParagraph(doc), []byte(src))
		if got != "https://first.com" {
			t.Errorf("got = %q, want https://first.com", got)
		}
	})

	t.Run("no links", func(t *testing.T) {
		src := "no links here"
		doc := parseMarkdownDoc(src, false)
		got := findFirstURL(getFirstParagraph(doc), []byte(src))
		if got != "" {
			t.Errorf("got = %q, want empty", got)
		}
	})
}

func TestGetFirstParagraph(t *testing.T) {
	t.Run("skips heading and returns paragraph", func(t *testing.T) {
		src := "# Heading\n\ntext"
		doc := parseMarkdownDoc(src, false)
		p := getFirstParagraph(doc)
		if p == nil {
			t.Fatal("expected paragraph")
		}
		if got := renderNodeText(p, []byte(src)); got != "text" {
			t.Errorf("paragraph text = %q, want text", got)
		}
	})

	t.Run("only heading returns nil", func(t *testing.T) {
		doc := parseMarkdownDoc("# Heading", false)
		if p := getFirstParagraph(doc); p != nil {
			t.Errorf("got %T, want nil", p)
		}
	})

	t.Run("list item text block", func(t *testing.T) {
		src := "- item one"
		doc := parseMarkdownDoc(src, false)
		list, ok := doc.FirstChild().(*ast.List)
		if !ok {
			t.Fatalf("first child is %T, want *ast.List", doc.FirstChild())
		}
		p := getFirstParagraph(list.FirstChild())
		if p == nil {
			t.Fatal("expected paragraph for list item")
		}
		if got := renderNodeText(p, []byte(src)); got != "item one" {
			t.Errorf("list item text = %q, want item one", got)
		}
	})

	t.Run("empty document returns nil", func(t *testing.T) {
		doc := parseMarkdownDoc("", false)
		if p := getFirstParagraph(doc); p != nil {
			t.Errorf("got %T, want nil", p)
		}
	})
}
