// Package feedback sends the feedback of the page's feedback form to the
// maintenance Discord channel. It is a copy of keyforge-chains'
// internal/feedback, without the puzzle: the page URL names the deck.
//
// DISCORD_WEBHOOK in the mounted secrets (internal/config) is the webhook of
// the channel. Without it, the form is off: the page hides the button and the
// POST route answers 503.
package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The limits of one message.
const (
	// MaxMessage is the longest message in characters. Discord takes 2000
	// characters, and the post adds a heading and the page.
	MaxMessage = 1500
	// maxBody bounds the request body.
	maxBody = 8 << 10
	// maxPage is the longest page URL that the post keeps.
	maxPage = 300
)

// The rate limit: each client IP can send perWindow messages in window.
const (
	perWindow = 5
	window    = 10 * time.Minute
)

// Handler is the POST route of the feedback form.
type Handler struct {
	webhook string
	client  *http.Client
	log     *slog.Logger
	now     func() time.Time

	mu   sync.Mutex
	sent map[string][]time.Time
}

// New returns the handler that posts to the webhook. An empty webhook turns
// the form off.
func New(webhook string, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}

	return &Handler{
		webhook: strings.TrimSpace(webhook),
		client:  &http.Client{Timeout: 10 * time.Second},
		log:     log,
		now:     time.Now,
		sent:    map[string][]time.Time{},
	}
}

// Enabled reports whether the form can send feedback.
func (h *Handler) Enabled() bool { return h != nil && h.webhook != "" }

// request is the body that the form sends.
type request struct {
	Message string `json:"message"`
	Page    string `json:"page"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "feedback is off")
		return
	}

	var req request
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "bad request")
		return
	}

	msg := strings.TrimSpace(req.Message)
	if msg == "" || utf8.RuneCountInString(msg) > MaxMessage {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("write 1 to %d characters", MaxMessage))
		return
	}

	if !h.allow(clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "too much feedback: try again later")
		return
	}

	if err := h.post(r.Context(), msg, page(req.Page)); err != nil {
		h.log.Error("send feedback", "error", err)
		writeError(w, http.StatusBadGateway, "the feedback did not send")

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// allow records a message from the IP and reports whether the IP is under
// the rate limit.
func (h *Handler) allow(ip string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := h.now()

	var recent []time.Time

	for _, t := range h.sent[ip] {
		if now.Sub(t) < window {
			recent = append(recent, t)
		}
	}

	if len(recent) >= perWindow {
		h.sent[ip] = recent
		return false
	}

	h.sent[ip] = append(recent, now)

	return true
}

// post sends the message to Discord. The message is in a quote, and Discord
// parses no mentions, so the text cannot ping anyone.
func (h *Handler) post(ctx context.Context, msg, pageURL string) error {
	content := "**decks.keyforge.cards feedback**\n> " +
		strings.ReplaceAll(msg, "\n", "\n> ")
	if pageURL != "" {
		content += "\nPage: <" + pageURL + ">"
	}

	body, err := json.Marshal(map[string]any{
		"content":          content,
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.webhook, bytes.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("discord: %s", resp.Status)
	}

	return nil
}

// page keeps a page URL of the site, or "".
func page(u string) string {
	u = strings.TrimSpace(u)
	if !strings.HasPrefix(u, "https://decks.keyforge.cards/") &&
		!strings.HasPrefix(u, "http://localhost") {
		return ""
	}

	if len(u) > maxPage {
		u = u[:maxPage]
	}

	return u
}

// clientIP returns the client IP: the first address of X-Forwarded-For,
// which Cloud Run sets, or the remote address.
func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		ip, _, _ := strings.Cut(f, ",")
		return strings.TrimSpace(ip)
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return ip
}

// writeError writes a JSON error. The page shows the message.
func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
