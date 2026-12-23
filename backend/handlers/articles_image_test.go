package handlers

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"
	"time"
)

// makeTestImage строит тестовое изображение заданного размера и кодирует его
// в jpeg (q90) или png. Возвращает байты кодированного изображения.
func makeTestImage(t *testing.T, width, height int, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			off := img.PixOffset(x, y)
			img.Pix[off+0] = uint8(x * 7)
			img.Pix[off+1] = uint8(y * 11)
			img.Pix[off+2] = uint8(x + y)
			img.Pix[off+3] = 255
		}
	}
	var buf bytes.Buffer
	switch format {
	case "jpeg":
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
			t.Fatalf("encode jpeg: %v", err)
		}
	case "png":
		if err := png.Encode(&buf, img); err != nil {
			t.Fatalf("encode png: %v", err)
		}
	default:
		t.Fatalf("unknown format %q", format)
	}
	return buf.Bytes()
}

func TestOptimizeImage(t *testing.T) {
	t.Setenv("IMAGE_MAX_WIDTH", "100")

	t.Run("downscales wide jpeg", func(t *testing.T) {
		original := makeTestImage(t, 200, 100, "jpeg")
		out, ct := optimizeImage(context.Background(), original, "image/jpeg")
		if ct != "image/jpeg" {
			t.Errorf("contentType = %q, want image/jpeg", ct)
		}
		if len(out) >= len(original) {
			t.Errorf("optimized size %d >= original %d", len(out), len(original))
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("decode config: %v", err)
		}
		if cfg.Width != 100 {
			t.Errorf("width = %d, want 100", cfg.Width)
		}
		if cfg.Height != 50 {
			t.Errorf("height = %d, want 50", cfg.Height)
		}
	})

	t.Run("downscales wide png", func(t *testing.T) {
		original := makeTestImage(t, 200, 100, "png")
		out, ct := optimizeImage(context.Background(), original, "image/png")
		if ct != "image/png" {
			t.Errorf("contentType = %q, want image/png", ct)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
		if err != nil {
			t.Fatalf("decode config: %v", err)
		}
		if cfg.Width != 100 {
			t.Errorf("width = %d, want 100", cfg.Width)
		}
	})

	t.Run("leaves small image untouched", func(t *testing.T) {
		original := makeTestImage(t, 50, 50, "jpeg")
		out, ct := optimizeImage(context.Background(), original, "image/jpeg")
		if !bytes.Equal(out, original) {
			t.Errorf("small image should be untouched")
		}
		if ct != "image/jpeg" {
			t.Errorf("contentType = %q, want image/jpeg", ct)
		}
	})

	t.Run("passes through gif", func(t *testing.T) {
		original := []byte("GIF89a unsupported format passthrough")
		out, ct := optimizeImage(context.Background(), original, "image/gif")
		if !bytes.Equal(out, original) {
			t.Errorf("gif should pass through")
		}
		if ct != "image/gif" {
			t.Errorf("contentType = %q, want image/gif", ct)
		}
	})

	t.Run("passes through undecodable jpeg garbage", func(t *testing.T) {
		original := []byte("this is not a jpeg")
		out, ct := optimizeImage(context.Background(), original, "image/jpeg")
		if !bytes.Equal(out, original) {
			t.Errorf("undecodable jpeg should pass through")
		}
		if ct != "image/jpeg" {
			t.Errorf("contentType = %q, want image/jpeg", ct)
		}
	})

	t.Run("returns original when decode slot wait is canceled", func(t *testing.T) {
		original := makeTestImage(t, 200, 100, "jpeg")
		for i := 0; i < maxConcurrentImageDecodes; i++ {
			imageDecodeSem <- struct{}{}
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		type result struct {
			body []byte
			ct   string
		}
		done := make(chan result, 1)
		go func() {
			body, ct := optimizeImage(ctx, original, "image/jpeg")
			done <- result{body: body, ct: ct}
		}()

		var got result
		select {
		case got = <-done:
		case <-time.After(2 * time.Second):
			for i := 0; i < maxConcurrentImageDecodes; i++ {
				<-imageDecodeSem
			}
			t.Fatal("optimizeImage blocked on semaphore despite canceled context")
		}
		for i := 0; i < maxConcurrentImageDecodes; i++ {
			<-imageDecodeSem
		}
		if !bytes.Equal(got.body, original) {
			t.Error("expected original body when decode wait is canceled")
		}
		if got.ct != "image/jpeg" {
			t.Errorf("contentType = %q, want image/jpeg", got.ct)
		}
	})
}

func TestProxyOutlineAttachment_ResizesWideImage(t *testing.T) {
	t.Setenv("IMAGE_MAX_WIDTH", "100")

	original := makeTestImage(t, 200, 100, "jpeg")
	mock := newOutlineMock(t, map[string]http.HandlerFunc{
		"/api/attachments.redirect": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(original)
		},
	})
	h := newHTTPTestHandler(t, mock)

	w := doAttachmentRequest(t, h, "/api/attachments.redirect?id=wide1", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Errorf("Content-Type = %q, want image/jpeg", ct)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if cfg.Width != 100 {
		t.Errorf("width = %d, want 100", cfg.Width)
	}
	if len(w.Body.Bytes()) >= len(original) {
		t.Errorf("proxied size %d >= original %d", len(w.Body.Bytes()), len(original))
	}
}
