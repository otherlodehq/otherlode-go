package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/testrun/closing"
)

func main() {
	closing.Work()
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "exit":
		fmt.Println("exiting")
		os.Exit(3)
	case "handled":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
		defer stop()
		fmt.Println("ready")
		<-ctx.Done()
		closing.Cleanup()
		fmt.Println("cleaned")
	case "unhandled":
		fmt.Println("ready")
		time.Sleep(time.Hour)
	default:
		fmt.Println("done")
	}
}
