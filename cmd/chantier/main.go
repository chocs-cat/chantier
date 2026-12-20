// Command chantier manages the chantier directory. For now it prints where
// that directory is.
package main

import (
	"fmt"
	"os"

	"github.com/chocs-cat/chantier/internal/home"
)

func main() {
	dir, err := home.Dir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "chantier:", err)
		os.Exit(1)
	}
	fmt.Println(dir)
}
