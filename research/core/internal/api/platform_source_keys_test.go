package api

import "testing"

// TestSourceSwitchKeys: the operator may write any source's switch and its
// exemption from the retro's switch off, and nothing else by pattern.
func TestSourceSwitchKeys(t *testing.T) {
	for key, want := range map[string]bool{
		"meme.sources.feed:pumpportal.enabled":         true,
		"meme.sources.tg:c07.enabled":                  true,
		"meme.sources.wallet:w0142.auto_off_exempt":    true,
		"meme.sources.tg:c07.auto_off_exempt":          true,
		"meme.sources.tg:c07.label":                    false,
		"meme.halt":                                    false,
		"meme.sources.tg:c07.enabled.auto_off_exempt2": false,
	} {
		if got := sourceSwitch.MatchString(key); got != want {
			t.Errorf("%s: %v, want %v", key, got, want)
		}
	}
}
