// Command prontosaurus edits Philips Pronto remote control configurations.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/wimpysworld/Prontosaurus/internal/desktop"
)

// version is set at release time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("prontosaurus", version)
		return
	}
	if err := desktop.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "prontosaurus:", err)
		os.Exit(1)
	}
}
