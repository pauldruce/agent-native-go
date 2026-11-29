package main

import (
	"fmt"
	"os"
)

var Version = "dev"

func main() {
	application := InitializeApp(Version)

	if err := application.Run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

