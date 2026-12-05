package api

import (
	"net/http"
	"testing"
)

// The themes stage: beside the flow on the rail, in
// Controls with its own budget, off until switched on (the knob
// themes_enabled), and off is not a pause in Controls' head.
func TestThemesStage(t *testing.T) {
	c, exec := controlsServer(t)
	exec(`delete from settings where key = 'themes_enabled'`)
	exec(`insert into settings (key, value) values ('budget_themes', '{"usd": 0.05, "by": "mandate"}') on conflict (key) do update set value = excluded.value`)
	t.Cleanup(func() { exec(`delete from settings where key = 'themes_enabled'`) })

	find := func(list []any, key string) map[string]any {
		for _, s := range list {
			if m := s.(map[string]any); m["key"] == key {
				return m
			}
		}
		t.Fatalf("no %s stage in %v", key, list)
		return nil
	}
	_, ctl := c.do("GET", "/api/controls", nil, false)
	st := find(ctl["stages"].([]any), "themes")
	if st["paused"] != true || st["off"] != true || st["ai"] != true || st["budget_usd"] != 0.05 || st["state"] != "Off: switch it on to look for themes" {
		t.Fatalf("themes in controls %v", st)
	}
	if ctl["sentence"] != "Nothing is paused." {
		t.Fatalf("off is not a pause: %v", ctl["sentence"])
	}
	_, rail := c.do("GET", "/api/stages", nil, false)
	r := find(rail["stages"].([]any), "themes")
	if r["side"] != true || r["off"] != true || r["label"] != "Themes" || r["words"].(map[string]any)["waiting"] != "proposals to adopt" {
		t.Fatalf("themes on the rail %v", r)
	}
	if code, _ := c.do("POST", "/api/controls/themes/resume", nil, false); code != http.StatusUnauthorized {
		t.Fatalf("switching on without the token: %d", code)
	}
	if code, body := c.do("POST", "/api/controls/themes/resume", nil, true); code != http.StatusOK {
		t.Fatalf("switch on %d %v", code, body)
	}
	_, rail = c.do("GET", "/api/stages", nil, false)
	if r := find(rail["stages"].([]any), "themes"); r["paused"] != false || r["off"] != nil || r["state"] != "Running" {
		t.Fatalf("themes after switching on %v", r)
	}
	if code, _ := c.do("POST", "/api/controls/themes/pause", nil, true); code != http.StatusOK {
		t.Fatal("switch off")
	}
	_, ctl = c.do("GET", "/api/controls", nil, false)
	if st := find(ctl["stages"].([]any), "themes"); st["paused"] != true || st["off"] != nil || ctl["sentence"] != "Themes is paused." {
		t.Fatalf("switched off by you is a pause: %v %v", st, ctl["sentence"])
	}
	if code, page := c.do("GET", "/api/stages/themes", nil, false); code != http.StatusOK || len(page["groups"].([]any)) != 4 {
		t.Fatalf("themes stage page %d %v", code, page)
	}
}
