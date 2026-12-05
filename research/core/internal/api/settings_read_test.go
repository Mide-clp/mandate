package api

import (
	"os"
	"testing"
)

func TestPolicyFileKeepsOrder(t *testing.T) {
	b, err := os.ReadFile("../../../worker/config/models.yaml")
	if err != nil {
		t.Skip("worker policy file not present")
	}
	tasks, err := parsePolicyYAML(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) < 2 || tasks[0].Task != "agent_research" || tasks[0].Entries[0].Provider != "google" || tasks[0].Entries[0].Model != "gemini-3.8-flash" {
		t.Fatalf("order lost: %+v", tasks)
	}
}

func TestPolicyOverrideKeepsOrder(t *testing.T) {
	tasks, err := parsePolicyJSON([]byte(`{"zeta":[{"provider":"google","model":"g"}],"alpha":[{"provider":"anthropic","model":"a","tier":"deep"},{"provider":"deepseek","model":"d","tier":"cheap"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if tasks[0].Task != "zeta" || tasks[1].Task != "alpha" || tasks[0].Entries[0].Tier != "standard" || tasks[1].Entries[1].Provider != "deepseek" {
		t.Fatalf("got %+v", tasks)
	}
	if _, err := parsePolicyJSON([]byte(`[1]`)); err == nil {
		t.Fatal("an array must be refused")
	}
}
