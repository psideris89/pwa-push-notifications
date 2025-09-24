package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/SherClockHolmes/webpush-go"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type PushSubscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type SaveSubscriptionRequest struct {
	Subscription PushSubscription `json:"subscription"`
	Topics       []string         `json:"topics"` // e.g. ["tournament:123", "mat:3", "athlete:42"]
	UserID       string           `json:"userId"` // optional
}

type NotifyRequest struct {
	Topic string                 `json:"topic"` // broadcast to everyone subscribed to this topic
	Title string                 `json:"title"`
	Body  string                 `json:"body"`
	Data  map[string]interface{} `json:"data"` // optional payload (keep it small! ~2–3KB max)
}

type PublicKeyResponse struct {
	PublicKey string `json:"publicKey"`
}
type subRecord struct {
	Sub    PushSubscription
	Topics map[string]struct{}
	UserID string
}

type VapidOptions struct {
	PrivateKey string
	PublicKey  string
	Subject    string
	TTL        int
}

type Handler struct {
	storeMu      sync.RWMutex
	store        map[string]*subRecord
	vapidOptions VapidOptions
}

func NewHandler(options VapidOptions) *Handler {
	return &Handler{
		storeMu:      sync.RWMutex{},
		store:        map[string]*subRecord{},
		vapidOptions: options,
	}
}

// HandlePublicKey Return the VAPID public key so the client can subscribe.
func (h *Handler) HandlePublicKey(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, PublicKeyResponse{PublicKey: h.vapidOptions.PublicKey})
}

// HandleSubscribe Save/merge a subscription + topics.
func (h *Handler) HandleSubscribe(w http.ResponseWriter, r *http.Request) {
	var req SaveSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid body"})
		return
	}
	if req.Subscription.Endpoint == "" || req.Subscription.Keys.Auth == "" || req.Subscription.Keys.P256dh == "" {
		writeJSON(w, 400, map[string]string{"error": "invalid subscription"})
		return
	}
	// Basic guard: forbid empty/huge topics
	if len(req.Topics) > 50 {
		writeJSON(w, 400, map[string]string{"error": "too many topics"})
		return
	}
	cleanTopics := map[string]struct{}{}
	for _, t := range req.Topics {
		t = strings.TrimSpace(t)
		if t != "" {
			cleanTopics[t] = struct{}{}
		}
	}

	h.storeMu.Lock()
	defer h.storeMu.Unlock()

	rec, ok := h.store[req.Subscription.Endpoint]
	if !ok {
		rec = &subRecord{Sub: req.Subscription, Topics: map[string]struct{}{}, UserID: req.UserID}
		h.store[req.Subscription.Endpoint] = rec
	}
	for t := range cleanTopics {
		rec.Topics[t] = struct{}{}
	}
	if req.UserID != "" {
		rec.UserID = req.UserID
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// HandleNotify Send a push to everyone subscribed to a topic.
func (h *Handler) HandleNotify(w http.ResponseWriter, r *http.Request) {
	var req NotifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid body"})
		return
	}
	if req.Topic == "" || req.Title == "" {
		writeJSON(w, 400, map[string]string{"error": "missing topic/title"})
		return
	}

	payload := map[string]interface{}{
		"title": req.Title,
		"body":  req.Body,
		"data":  req.Data,
	}
	buf := &bytes.Buffer{}
	if err := json.NewEncoder(buf).Encode(payload); err != nil {
		writeJSON(w, 500, map[string]string{"error": "encode payload failed"})
		return
	}

	sent, failed := 0, 0
	var failedEndpoints []string

	// Copy matching subs to avoid long holds on the lock while sending.
	var targets []PushSubscription
	h.storeMu.RLock()
	for _, rec := range h.store {
		if _, ok := rec.Topics[req.Topic]; ok {
			targets = append(targets, rec.Sub)
		}
	}
	h.storeMu.RUnlock()

	if len(targets) == 0 {
		writeJSON(w, 200, map[string]any{"sent": 0, "failed": 0})
		return
	}

	// VAPID options
	opts := &webpush.Options{
		Subscriber:      h.vapidOptions.Subject,
		VAPIDPublicKey:  h.vapidOptions.PublicKey,
		VAPIDPrivateKey: h.vapidOptions.PrivateKey,
		TTL:             h.vapidOptions.TTL, // seconds the push service should keep the message
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, sub := range targets {
		resp, err := webpush.SendNotificationWithContext(ctx, buf.Bytes(), &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				P256dh: sub.Keys.P256dh,
				Auth:   sub.Keys.Auth,
			},
		}, opts)

		if err != nil {
			failed++
			failedEndpoints = append(failedEndpoints, sub.Endpoint)
			continue
		}

		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		if resp.StatusCode >= 400 {
			failed++
			u, _ := url.Parse(sub.Endpoint)
			log.Printf("push %s status=%d host=%s body=%s",
				req.Topic, resp.StatusCode, u.Host, strings.TrimSpace(string(body)))

			// If 404/410, subscription is gone; prune it.
			if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
				h.removeSubscription(sub.Endpoint)
			}
			continue
		}
		sent++
	}

	writeJSON(w, 200, map[string]any{
		"sent":            sent,
		"failed":          failed,
		"failedEndpoints": failedEndpoints,
	})
}

// HandleList Health/Debug
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	type out struct {
		Endpoint string   `json:"endpoint"`
		UserID   string   `json:"userId"`
		Topics   []string `json:"topics"`
	}
	var res []out
	h.storeMu.RLock()
	for ep, rec := range h.store {
		var topics []string
		for t := range rec.Topics {
			topics = append(topics, t)
		}
		res = append(res, out{Endpoint: ep, UserID: rec.UserID, Topics: topics})
	}
	h.storeMu.RUnlock()
	writeJSON(w, 200, res)
}

func (h *Handler) removeSubscription(endpoint string) {
	h.storeMu.Lock()
	defer h.storeMu.Unlock()
	delete(h.store, endpoint)
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
