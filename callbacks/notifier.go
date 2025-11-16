package callbacks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"
)

type EventType string

const (
	EventUserJoined EventType = "user-joined"
	EventUserLeft   EventType = "user-left"
	EventRoomEmpty  EventType = "room-empty"
)

type Event struct {
	Event     EventType `json:"event"`
	RoomID    string    `json:"roomId"`
	UserID    string    `json:"userId,omitempty"`
	Username  string    `json:"username,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type Notifier struct {
	client        *http.Client
	retryAttempts int
	retryDelay    time.Duration
	enabled       bool
}

func NewNotifier(enabled bool, retryAttempts int, retryDelayMs int) *Notifier {
	return &Notifier{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		enabled:       enabled,
		retryAttempts: retryAttempts,
		retryDelay:    time.Duration(retryDelayMs) * time.Millisecond,
	}
}

func (n *Notifier) SendEvent(callbackURL string, event Event) error {
	if !n.enabled {
		return nil // Callbacks disabled, skip silently
	}

	event.Timestamp = time.Now()

	jsonData, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt <= n.retryAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(n.retryDelay)
		}

		req, err := http.NewRequest("POST", callbackURL, bytes.NewBuffer(jsonData))
		if err != nil {
			lastErr = fmt.Errorf("failed to create request: %w", err)
			continue
		}

		req.Header.Set("Content-Type", "application/json")

		resp, err := n.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("failed to send request: %w", err)
			log.Printf("Failed to send callback (attempt %d/%d): %v", attempt+1, n.retryAttempts+1, err)
			continue
		}

		resp.Body.Close()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}

		lastErr = fmt.Errorf("received non-2xx status code: %d", resp.StatusCode)
		log.Printf("Callback returned error status (attempt %d/%d): %d", attempt+1, n.retryAttempts+1, resp.StatusCode)
	}

	return fmt.Errorf("failed after %d attempts: %w", n.retryAttempts+1, lastErr)
}

func (n *Notifier) NotifyUserJoined(callbackURL, roomID, userID, username string) {
	go func() {
		event := Event{
			Event:    EventUserJoined,
			RoomID:   roomID,
			UserID:   userID,
			Username: username,
		}
		if err := n.SendEvent(callbackURL, event); err != nil {
			log.Printf("Failed to notify user joined: %v", err)
		}
	}()
}

func (n *Notifier) NotifyUserLeft(callbackURL, roomID, userID, reason string) {
	go func() {
		event := Event{
			Event:  EventUserLeft,
			RoomID: roomID,
			UserID: userID,
			Reason: reason,
		}
		if err := n.SendEvent(callbackURL, event); err != nil {
			log.Printf("Failed to notify user left: %v", err)
		}
	}()
}

func (n *Notifier) NotifyRoomEmpty(callbackURL, roomID string) {
	go func() {
		event := Event{
			Event:  EventRoomEmpty,
			RoomID: roomID,
		}
		if err := n.SendEvent(callbackURL, event); err != nil {
			log.Printf("Failed to notify room empty: %v", err)
		}
	}()
}
