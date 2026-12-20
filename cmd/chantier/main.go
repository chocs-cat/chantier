// Command chantier manages the chantier directory. For now it prints where
// that directory is.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/chocs-cat/chantier/internal/home"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command's body, returning its exit status.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chantier", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "use this chantier directory instead of $"+home.EnvVar+" or ~/"+home.DirName)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	path, err := home.Dir(*dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "chantier:", err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, path); err != nil {
		_, _ = fmt.Fprintln(stderr, "chantier:", err)
		return 1
	}
	return 0
}
