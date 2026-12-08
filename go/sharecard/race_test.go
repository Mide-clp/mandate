package sharecard_test

import (
	"sync"
	"testing"

	"github.com/mide-clp/longtail-platform/go/sharecard"
	"github.com/mide-clp/longtail-platform/go/sharecard/themes/tare"
)

// Many requests at the same time draw safely and give the same result.
func TestConcurrent(t *testing.T) {
	r := renderer(t, tare.Theme(), sharecard.Options{Dir: t.TempDir(), Entries: 2})
	var wg sync.WaitGroup
	out := make([][]byte, 8)
	for i := range out {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := tareCard(t)
			c.Figure = []string{"6.79", "1.20"}[i%2]
			b, err := r.PNG(c, []sharecard.Size{sharecard.Wide, sharecard.Square}[i/2%2])
			if err != nil {
				t.Error(err)
			}
			out[i] = b
		}(i)
	}
	wg.Wait()
	for i := 4; i < 8; i++ {
		if string(out[i]) != string(out[i-4]) {
			t.Errorf("card %d drew differently from card %d", i, i-4)
		}
	}
}
