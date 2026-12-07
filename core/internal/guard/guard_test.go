package guard

import "testing"

func TestFormat(t *testing.T) {
	cases := map[string]string{
		FormatAmount(41_000_000_000_000, 9): "41,000",
		FormatAmount(1_234_567, 6):          "1.234567",
		FormatAmount(5, 9):                  "0.000000005",
		FormatAmount(0, 0):                  "0",
		FormatAmount(1_000_000, 0):          "1,000,000",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}
