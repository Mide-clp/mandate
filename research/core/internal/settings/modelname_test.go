package settings

import (
	"strings"
	"testing"
)

// The retry confirm and the queue name a model the way the console does
// (money/words.ts modelName), never "DeepSeek deepseek-v4-pro".
func TestModelName(t *testing.T) {
	cases := []struct{ provider, model, display, want string }{
		{"deepseek", "deepseek-v4-pro", "", "DeepSeek V4 Pro"},
		{"deepseek", "deepseek-v4-pro", "deepseek-v4-pro", "DeepSeek V4 Pro"},
		{"deepseek", "deepseek-v4-pro", "DeepSeek-V4-Pro", "DeepSeek V4 Pro"},
		{"deepseek", "deepseek-flash", "DeepSeek-V4.1-Flash", "DeepSeek V4.1 Flash"},
		{"deepseek", "deepseek-v4-pro", "DeepSeek V4 Pro", "DeepSeek V4 Pro"},
		{"anthropic", "claude-haiku-5-5", "claude-haiku-5-5", "Claude Haiku 5.5"},
		{"anthropic", "claude-sonnet-5-5", "", "Claude Sonnet 5.5"},
		{"google", "gemini-3.8-flash", "gemini-3.8-flash", "Gemini 3.8 Flash"},
		{"google", "models/gemini-3.8-flash", "", "Gemini 3.8 Flash"},
		{"deepseek", "", "", "DeepSeek"},
	}
	for _, c := range cases {
		got := ModelName(c.provider, c.model, c.display)
		if got != c.want {
			t.Errorf("ModelName(%q, %q, %q) = %q, want %q", c.provider, c.model, c.display, got, c.want)
		}
		if c.model != "" && strings.Contains(got, c.model) {
			t.Errorf("%q still shows the raw id", got)
		}
	}
}
