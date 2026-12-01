package main

import (
	"context"
	"os"
	"os/signal"

	"yingce/cli/internal/command"
)

var version = "dev"

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(command.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, version))
}
