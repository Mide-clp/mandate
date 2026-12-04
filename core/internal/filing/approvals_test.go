package filing

import "testing"

func TestApprovals(t *testing.T) {
	for _, c := range []struct {
		a, s, th int
		done     bool
		want     string
	}{
		{3, 5, 3, true, "3 of your 5 signers approved. 3 were needed."},
		{1, 5, 3, false, "1 of your 5 signers has approved so far. 3 are needed."},
		{2, 5, 3, false, "2 of your 5 signers have approved so far. 3 are needed."},
		{1, 0, 1, true, "1 signer approved. 1 was needed."},
	} {
		if got := Approvals(c.a, c.s, c.th, c.done); got != c.want {
			t.Errorf("Approvals(%d, %d, %d, %v) = %q, want %q", c.a, c.s, c.th, c.done, got, c.want)
		}
	}
}
