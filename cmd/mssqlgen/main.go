package main

import (
	"os"

	"github.com/Needabox/GoGenMSSQL/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
