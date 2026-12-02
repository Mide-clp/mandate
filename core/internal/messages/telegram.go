package messages

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Footer is the last line of every message.
const Footer = "Data by CoinGecko API"

// Secret reads NAME_FILE and falls back to NAME.
func Secret(name string) string {
	if path := os.Getenv(name + "_FILE"); path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return strings.TrimSpace(os.Getenv(name))
}

// Delivery is what one send records (the delivery table). Errors never
// contain the bot token.
type Delivery struct {
	Channel  string   `json:"channel"` // telegram, none
	OK       bool     `json:"ok"`
	Status   int      `json:"status,omitempty"`
	Attempts int      `json:"attempts"`
	Errors   []string `json:"errors,omitempty"`
}

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, text string) Delivery
}

// Telegram sends through the Bot API. Base and HTTP are fields so tests can
// point it at an httptest server.
type Telegram struct {
	HTTP  *http.Client
	Base  string
	Token string
	Chat  string
	// RetryDelay is the pause before the one retry.
	RetryDelay time.Duration
}

// NewTelegram reads TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID (or their _FILE
// forms); either may be missing, and then On is false.
func NewTelegram() *Telegram {
	return &Telegram{
		HTTP:       &http.Client{Timeout: 10 * time.Second},
		Base:       "https://api.telegram.org",
		Token:      Secret("TELEGRAM_BOT_TOKEN"),
		Chat:       Secret("TELEGRAM_CHAT_ID"),
		RetryDelay: 2 * time.Second,
	}
}

// On reports whether messages can be sent.
func (t *Telegram) On() bool { return t != nil && t.Token != "" && t.Chat != "" }

// Status is the Ops sentence.
func (t *Telegram) Status() string {
	if t.On() {
		return "Telegram messages are on."
	}
	return "Telegram messages are off: no bot token or chat id is set."
}

func (t *Telegram) client() *http.Client {
	if t.HTTP != nil {
		return t.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// Send posts the text, and retries once if the first try fails.
func (t *Telegram) Send(ctx context.Context, text string) Delivery {
	d := Delivery{Channel: "none"}
	if !t.On() {
		d.Errors = []string{"telegram: messages are off"}
		return d
	}
	d.Channel = "telegram"
	body, _ := json.Marshal(map[string]any{"chat_id": t.Chat, "text": text, "disable_web_page_preview": true})
	for attempt := 1; attempt <= 2; attempt++ {
		if attempt == 2 && t.RetryDelay > 0 {
			select {
			case <-time.After(t.RetryDelay):
			case <-ctx.Done():
				d.Errors = append(d.Errors, describe(0, ctx.Err(), t.Token))
				return d
			}
		}
		d.Attempts = attempt
		status, err := t.post(ctx, t.Base+"/bot"+t.Token+"/sendMessage", body)
		d.Status = status
		if err == nil && status < 400 {
			d.OK = true
			return d
		}
		d.Errors = append(d.Errors, describe(status, err, t.Token))
	}
	return d
}

// describe keeps the token out of the error text: a transport error quotes
// the URL, which carries it.
func describe(status int, err error, secret string) string {
	msg := fmt.Sprintf("telegram: http %d", status)
	if err != nil {
		msg = "telegram: " + err.Error()
	}
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "***")
	}
	return msg
}

func (t *Telegram) post(ctx context.Context, u string, body []byte) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode, nil
}

// Compose is the message text: the sentence, the page link, the Squads link
// for a proposal, and the CoinGecko line last. Empty links are left out.
func Compose(sentence, pageURL, squadsURL string) string {
	lines := []string{strings.TrimSpace(sentence)}
	if pageURL != "" {
		lines = append(lines, pageURL)
	}
	if squadsURL != "" {
		lines = append(lines, "Squads: "+squadsURL)
	}
	lines = append(lines, Footer)
	return strings.Join(lines, "\n")
}
