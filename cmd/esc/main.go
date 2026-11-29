package main

import (
	"os"

	"github.com/tensorgroup/openescapement/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
