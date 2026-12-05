package lead

import "testing"

func TestEligibilityGate(t *testing.T) {
	th := Threshold{MinDays: 28, MinProposals: 20, MinAcceptPct: 85}
	research, _ := Find("research")
	rate := func(f float64) *float64 { return &f }
	ok, why := Eligibility(research, Record{FirstDays: 30, Decided: 22, Accepted: 20, AcceptRate: rate(20.0 / 22)}, th)
	if !ok {
		t.Fatalf("not eligible: %v", why)
	}
	for _, r := range []Record{
		{FirstDays: 27, Decided: 22, AcceptRate: rate(0.95)},
		{FirstDays: 30, Decided: 19, AcceptRate: rate(0.95)},
		{FirstDays: 30, Decided: 22, AcceptRate: rate(0.84)},
		{FirstDays: 30, Decided: 22},
	} {
		if ok, _ := Eligibility(research, r, th); ok {
			t.Fatalf("eligible with %+v", r)
		}
	}
	// never auto types and tier 2 never qualify, whatever the record
	for _, name := range []string{"paper_close_prompt", "paper_open_prompt", "thesis_accept", "theme_adopt", "signoff_approve"} {
		a, _ := Find(name)
		if ok, _ := Eligibility(a, Record{FirstDays: 400, Decided: 400, Accepted: 400, AcceptRate: rate(1)}, th); ok || AutoEligible(name) {
			t.Fatalf("%s could be trusted", name)
		}
	}
	for _, name := range []string{"paper_close_prompt", "thesis_accept", "theme_adopt"} {
		a, _ := Find(name)
		if !a.NeverAuto {
			t.Fatalf("%s is not never_auto", name)
		}
	}
}
