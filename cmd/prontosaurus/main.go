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
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: prontosaurus [--version] [file.ccf | file.pcf | file.ncf | file.icf | file.xcf | file.mcf | file.bin]")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("prontosaurus", version)
		return
	}
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := desktop.Run(version, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "prontosaurus:", err)
		os.Exit(1)
	}
}
