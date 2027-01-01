package cache

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// максимальный возраст подписи для защиты от replay-атак
const maxSignatureAge = 5 * time.Minute

type OutlineWebhookEvent struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Model     string          `json:"model"`  // "document", "collection" и т.д.
	Action    string          `json:"action"` // "create", "update", "delete", "publish", "unpublish"
	Data      json.RawMessage `json:"data"`
	Timestamp string          `json:"timestamp"`
}
type DocumentData struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	CollectionID string `json:"collectionId"`
}

func (c *Cache) WebhookHandler(ctx *gin.Context) {
	expectedSecret := os.Getenv("OUTLINE_WEBHOOK_SECRET")

	// Fail-closed: без настроенного секрета вебхук не принимается,
	// иначе endpoint открыт для всех и позволяет гонять трафик на Outline API.
	if expectedSecret == "" {
		log.Printf("[Webhook] Rejected: OUTLINE_WEBHOOK_SECRET is not configured")
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "Webhook authentication is not configured"})
		return
	}

	const maxWebhookBodySize = 1 << 20 // 1 MB
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxWebhookBodySize)
	rawBody, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Payload too large"})
		return
	}

	if !validWebhookRequest(ctx, rawBody, expectedSecret) {
		ctx.JSON(http.StatusForbidden, gin.H{"error": "Invalid signature"})
		return
	}

	var event OutlineWebhookEvent
	if err := json.Unmarshal(rawBody, &event); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid webhook payload"})
		return
	}

	log.Printf("[Webhook] Received: %s %s (model: %s, action: %s)",
		event.ID, event.Name, event.Model, event.Action)

	// Дедупликация по event.ID: подпись ограничивает окно реплея 5 минутами,
	// но повторная доставка одного и того же события внутри этого окна
	// приводила к повторному FlushContent/InvalidateDocument (thrashing кэша).
	if c.isDuplicateEvent(event.ID) {
		log.Printf("[Webhook] Duplicate event ignored: %s", event.ID)
		ctx.JSON(http.StatusOK, gin.H{"status": "duplicate", "event": event.ID})
		return
	}

	c.handleEvent(event)
	ctx.JSON(http.StatusOK, gin.H{"status": "ok", "event": event.ID})
}

// isDuplicateEvent возвращает true, если событие с данным ID уже обрабатывалось
// в пределах окна реплея (maxSignatureAge). Записи старше окна удаляются,
// чтобы карта не росла бесконечно. Пустой ID считается не-дубликатом.
func (c *Cache) isDuplicateEvent(id string) bool {
	if id == "" {
		return false
	}

	c.eventMu.Lock()
	defer c.eventMu.Unlock()

	if c.seenEvents == nil {
		c.seenEvents = make(map[string]time.Time)
	}

	now := time.Now()
	cutoff := now.Add(-maxSignatureAge)
	for seenID, seenAt := range c.seenEvents {
		if seenAt.Before(cutoff) {
			delete(c.seenEvents, seenID)
		}
	}

	if seenAt, ok := c.seenEvents[id]; ok && seenAt.After(cutoff) {
		return true
	}
	c.seenEvents[id] = now
	return false
}

// Проверка подлинности запроса по штатной подписи Outline:
//   - Outline-Signature: HMAC-SHA256(secret, "<t>.<body>") в формате "t=<millis>,s=<hex>".
//
// Поддержка ?secret=... в query удалена: секрет попадал в access-логи
// (gin.Logger логирует URL) и обходил replay-защиту по timestamp.
func validWebhookRequest(ctx *gin.Context, rawBody []byte, expectedSecret string) bool {
	sigHeader := ctx.GetHeader("Outline-Signature")
	if sigHeader == "" {
		log.Printf("[Webhook] Rejected: missing Outline-Signature header")
		return false
	}
	if !verifyOutlineSignature(sigHeader, rawBody, expectedSecret) {
		log.Printf("[Webhook] Rejected: invalid Outline-Signature")
		return false
	}
	return true
}

func verifyOutlineSignature(header string, rawBody []byte, secret string) bool {
	var ts, sig string
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "t="):
			ts = strings.TrimPrefix(part, "t=")
		case strings.HasPrefix(part, "s="):
			sig = strings.TrimPrefix(part, "s=")
		}
	}
	if ts == "" || sig == "" {
		return false
	}

	tsMillis, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	if age := time.Since(time.UnixMilli(tsMillis)); age < -maxSignatureAge || age > maxSignatureAge {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))

	return subtle.ConstantTimeCompare([]byte(expected), []byte(sig)) == 1
}

func (c *Cache) handleEvent(event OutlineWebhookEvent) {
	switch event.Model {
	case "document", "collection":
		switch event.Action {
		case "create", "update", "delete", "publish", "unpublish", "archive", "unarchive":
			if event.Model == "document" {
				var doc DocumentData
				if err := json.Unmarshal(event.Data, &doc); err == nil && strings.TrimSpace(doc.ID) != "" {
					log.Printf("[Webhook] Invalidating document cache for %s %s (id: %s)",
						event.Model, event.Action, doc.ID)
					c.InvalidateDocument(strings.TrimSpace(doc.ID))
					return
				}
			}
			log.Printf("[Webhook] Invalidating content cache for %s %s", event.Model, event.Action)
			c.FlushContent()
			return
		}
	}
	log.Printf("[Webhook] Invalidating content cache (default)")
	c.FlushContent()
}
func (c *Cache) HealthCheck(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, gin.H{
		"enabled": c.IsEnabled(),
		"ttl":     c.ttl.String(),
		"keys":    len(c.Keys()),
	})
}
