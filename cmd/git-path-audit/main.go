package main

import (
	"os"

	"github.com/bunta-expert/git-path-audit/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
