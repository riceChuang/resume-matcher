package gmail

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	gm "google.golang.org/api/gmail/v1"
)

// Watcher manages Gmail push notification watches and auto-renewal.
type Watcher struct {
	client       *Client
	projectID    string
	topicName    string
	historyFile  string
	mu           sync.Mutex
	lastHistoryID uint64
}

// NewWatcher creates a new Watcher that maintains the Gmail watch subscription.
func NewWatcher(client *Client, projectID, topicName, historyFile string) *Watcher {
	return &Watcher{
		client:      client,
		projectID:   projectID,
		topicName:   topicName,
		historyFile: historyFile,
	}
}

// Start registers the initial watch and loads persisted history ID.
func (w *Watcher) Start(ctx context.Context) error {
	w.loadHistoryID()

	if err := w.registerWatch(ctx); err != nil {
		return fmt.Errorf("initial watch registration: %w", err)
	}

	return nil
}

// StartRenewer launches a goroutine that renews the watch daily.
func (w *Watcher) StartRenewer(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.registerWatch(ctx); err != nil {
					log.Printf("ERROR: watch renewal failed: %v", err)
				} else {
					log.Println("Gmail watch renewed successfully")
				}
			}
		}
	}()
}

// GetLastHistoryID returns the current history ID in a thread-safe manner.
func (w *Watcher) GetLastHistoryID() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastHistoryID
}

// SetLastHistoryID updates the history ID and persists it.
func (w *Watcher) SetLastHistoryID(id uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if id > w.lastHistoryID {
		w.lastHistoryID = id
		w.persistHistoryID()
	}
}

func (w *Watcher) registerWatch(ctx context.Context) error {
	req := &gm.WatchRequest{
		TopicName: fmt.Sprintf("projects/%s/topics/%s", w.projectID, w.topicName),
		LabelIds:  []string{"INBOX"},
	}

	resp, err := w.client.Service.Users.Watch(w.client.UserID, req).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("calling watch API: %w", err)
	}

	w.SetLastHistoryID(resp.HistoryId)
	log.Printf("Gmail watch registered, historyId=%d, expiration=%d", resp.HistoryId, resp.Expiration)
	return nil
}

func (w *Watcher) loadHistoryID() {
	data, err := os.ReadFile(w.historyFile)
	if err != nil {
		log.Printf("No persisted history ID found, will use watch response")
		return
	}
	id, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		log.Printf("Invalid persisted history ID: %v", err)
		return
	}
	w.lastHistoryID = id
	log.Printf("Loaded persisted historyId=%d", id)
}

func (w *Watcher) persistHistoryID() {
	data := []byte(strconv.FormatUint(w.lastHistoryID, 10))
	if err := os.WriteFile(w.historyFile, data, 0644); err != nil {
		log.Printf("ERROR: failed to persist history ID: %v", err)
	}
}
