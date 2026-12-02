//go:build !studio

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "guide-studio: run it with go run -tags studio ./cmd/guide-studio")
	os.Exit(2)
}
