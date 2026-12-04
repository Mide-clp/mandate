package memo

import "testing"

func TestCheckListsEveryNumber(t *testing.T) {
	v := 40.0
	facts := map[int64]Fact{7: {Value: &v, Unit: "%"}}
	c := CheckNumbers([]Paragraph{{N: 1, Text: "It was 40% then {fact:7}, and 55% later.", FactIDs: []int64{7}}}, facts, nil)
	if c.OK || len(c.Numbers) != c.Checked {
		t.Fatalf("every checked number is listed: %+v", c)
	}
	var hit, miss bool
	for _, n := range c.Numbers {
		if n.Text == "40%" && n.Matches && n.FactID == 7 {
			hit = true
		}
		if n.Text == "55%" && !n.Matches {
			miss = true
		}
	}
	if !hit || !miss {
		t.Fatalf("%+v", c.Numbers)
	}
}
