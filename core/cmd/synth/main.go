// Command synth writes the synthetic fixture set to fixtures/synthetic.
package main

import (
	"fmt"
	"os"

	"github.com/mide-clp/mandate/internal/synth"
)

func main() {
	dir := "../fixtures/synthetic"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := synth.Default().WriteFixtures(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote", dir)
}
