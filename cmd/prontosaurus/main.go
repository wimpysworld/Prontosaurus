// Command prontosaurus edits Philips Pronto remote control configurations.
package main

import (
	"flag"
	"fmt"
)

// version is set at release time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("prontosaurus", version)
	}
}
