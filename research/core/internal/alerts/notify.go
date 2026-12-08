// Package alerts evaluates the operator's alert rules (by scope: one
// subject, a watchlist, a portfolio, or everything) against price_history,
// the thesis timeline, the position log, reports and source checks. Rules
// are edge triggered: a fire needs a state transition recorded in
// alert_state plus the rule's cooldown. Delivery: Telegram first, Pushover
// as the fallback, 10 second
// timeouts, plain text so tickers with underscores survive.
package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Secret reads NAME (.env) and falls back to NAME_FILE.
func Secret(name string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	if path := os.Getenv(name + "_FILE"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// Delivery is what alerts.delivery records for one send.
type Delivery struct {
	Channel string   `json:"channel"` // telegram, pushover, none
	OK      bool     `json:"ok"`
	Status  int      `json:"status,omitempty"`
	Tried   []string `json:"tried"`
	Errors  []string `json:"errors,omitempty"`
}

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, text string) Delivery
}

// Notifier is send_alert: Telegram when a bot token and chat id are set,
// Pushover when Telegram is absent or failed.
type Notifier struct {
	HTTP          *http.Client
	TelegramBase  string
	TelegramToken string
	TelegramChat  string
	PushoverURL   string
	PushoverUser  string
	PushoverToken string
}

// NewNotifier reads the keys from secret files; any may be missing.
func NewNotifier() *Notifier {
	return &Notifier{
		HTTP:          &http.Client{Timeout: 10 * time.Second},
		TelegramBase:  "https://api.telegram.org",
		TelegramToken: Secret("TELEGRAM_BOT_TOKEN"),
		TelegramChat:  Secret("TELEGRAM_CHAT_ID"),
		PushoverURL:   "https://api.pushover.net/1/messages.json",
		PushoverUser:  Secret("PUSHOVER_USER_KEY"),
		PushoverToken: Secret("PUSHOVER_API_TOKEN"),
	}
}

func (n *Notifier) client() *http.Client {
	if n.HTTP != nil {
		return n.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// Send tries Telegram then Pushover and reports which one took it.
func (n *Notifier) Send(ctx context.Context, text string) Delivery {
	d := Delivery{Channel: "none"}
	if n.TelegramToken != "" && n.TelegramChat != "" {
		d.Tried = append(d.Tried, "telegram")
		body, _ := json.Marshal(map[string]any{"chat_id": n.TelegramChat, "text": text, "disable_web_page_preview": true})
		status, err := n.post(ctx, n.TelegramBase+"/bot"+n.TelegramToken+"/sendMessage", "application/json", body)
		if err == nil && status < 400 {
			d.Channel, d.OK, d.Status = "telegram", true, status
			return d
		}
		d.Errors = append(d.Errors, describe("telegram", status, err, n.TelegramToken))
	}
	if n.PushoverUser != "" && n.PushoverToken != "" {
		d.Tried = append(d.Tried, "pushover")
		form := url.Values{"user": {n.PushoverUser}, "token": {n.PushoverToken}, "message": {text}}
		status, err := n.post(ctx, n.PushoverURL, "application/x-www-form-urlencoded", []byte(form.Encode()))
		if err == nil && status < 400 {
			d.Channel, d.OK, d.Status = "pushover", true, status
			return d
		}
		d.Errors = append(d.Errors, describe("pushover", status, err, n.PushoverToken))
	}
	if len(d.Tried) == 0 {
		d.Errors = append(d.Errors, "no notification service configured")
	}
	return d
}

func describe(name string, status int, err error, secret string) string {
	msg := fmt.Sprintf("%s: http %d", name, status)
	if err != nil {
		msg = name + ": " + err.Error()
	}
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "***")
	}
	return msg
}

func (n *Notifier) post(ctx context.Context, u, contentType string, body []byte) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := n.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode, nil
}
