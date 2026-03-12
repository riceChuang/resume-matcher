package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
)

// PubSubPushMessage represents the push notification from Google Cloud Pub/Sub.
type PubSubPushMessage struct {
	Message struct {
		Data        string `json:"data"`
		MessageID   string `json:"messageId"`
		PublishTime string `json:"publishTime"`
	} `json:"message"`
	Subscription string `json:"subscription"`
}

// GmailNotification represents the decoded data from a Gmail push notification.
type GmailNotification struct {
	EmailAddress string `json:"emailAddress"`
	HistoryID    uint64 `json:"historyId"`
}

// EmailHandler is a callback for processing each new email message.
type EmailHandler func(ctx context.Context, msg *ParsedEmail)

// WebhookHandler handles incoming Pub/Sub push notifications for Gmail.
type WebhookHandler struct {
	client  *Client
	watcher *Watcher
	handler EmailHandler
}

// NewWebhookHandler creates a handler for Gmail Pub/Sub push notifications.
func NewWebhookHandler(client *Client, watcher *Watcher, handler EmailHandler) *WebhookHandler {
	return &WebhookHandler{
		client:  client,
		watcher: watcher,
		handler: handler,
	}
}

// ServeHTTP implements http.Handler for the webhook endpoint.
func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var pushMsg PubSubPushMessage
	if err := json.NewDecoder(r.Body).Decode(&pushMsg); err != nil {
		log.Printf("ERROR: decoding push message: %v", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Always respond 200 to acknowledge receipt
	w.WriteHeader(http.StatusOK)

	notification, err := decodeNotification(pushMsg.Message.Data)
	if err != nil {
		log.Printf("ERROR: decoding notification data: %v", err)
		return
	}

	log.Printf("Received Gmail notification for %s, historyId=%d", notification.EmailAddress, notification.HistoryID)

	// Use a detached context — the request context is canceled after ServeHTTP returns,
	// but processNotification runs asynchronously in a background goroutine.
	go h.processNotification(context.Background(), notification)
}

func (h *WebhookHandler) processNotification(ctx context.Context, notification *GmailNotification) {
	startHistoryID := h.watcher.GetLastHistoryID()
	if startHistoryID == 0 {
		log.Println("WARN: no start history ID, skipping")
		return
	}

	histories, err := h.client.ListHistory(ctx, startHistoryID)
	if err != nil {
		log.Printf("ERROR: listing history: %v", err)
		return
	}

	h.watcher.SetLastHistoryID(notification.HistoryID)

	// Deduplicate message IDs
	seen := make(map[string]bool)
	for _, history := range histories {
		for _, added := range history.MessagesAdded {
			msgID := added.Message.Id
			if seen[msgID] {
				continue
			}
			seen[msgID] = true

			msg, err := h.client.GetMessage(ctx, msgID)
			if err != nil {
				log.Printf("ERROR: getting message %s: %v", msgID, err)
				continue
			}

			parsed, err := ParseMessage(ctx, h.client, msg)
			if err != nil {
				log.Printf("ERROR: parsing message %s: %v", msgID, err)
				continue
			}

			h.handler(ctx, parsed)
		}
	}
}

func decodeNotification(data string) (*GmailNotification, error) {
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}

	var notification GmailNotification
	if err := json.Unmarshal(decoded, &notification); err != nil {
		return nil, fmt.Errorf("json unmarshal: %w", err)
	}
	return &notification, nil
}
