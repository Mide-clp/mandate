package controls

import "testing"

func TestPauses(t *testing.T) {
	cases := []struct {
		name    string
		m       Map
		stage   string
		stopped bool
		reason  string
	}{
		{"nothing set", Map{}, Watch, false, ""},
		{"own pause", Map{"pause_propose": true}, Propose, true, "Proposing fixes is paused, which stops new fixes being proposed; a finished note waits."},
		{"other pause does not stop", Map{"pause_propose": true}, Investigate, false, ""},
		{"kill switch stops all", Map{KillSwitch: true}, Watch, true, "Stop everything is on, so nothing new starts."},
	}
	for _, c := range cases {
		if Stopped(c.m, c.stage) != c.stopped || Reason(c.m, c.stage) != c.reason {
			t.Errorf("%s: stopped %v reason %q", c.name, Stopped(c.m, c.stage), Reason(c.m, c.stage))
		}
	}
	if Setting(Watch) != "pause_watch" || len(Stages) != 3 {
		t.Errorf("setting %s stages %d", Setting(Watch), len(Stages))
	}
	if _, ok := Find("research"); ok {
		t.Error("research is not a stage")
	}
}
