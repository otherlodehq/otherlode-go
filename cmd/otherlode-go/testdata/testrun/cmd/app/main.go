package main

import (
	"fmt"
	"os"
	"time"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/testrun"
)

func main() {
	fmt.Println(testrun.Add(1, 2))
	if len(os.Args) > 1 && os.Args[1] == "wait" {
		time.Sleep(time.Hour)
	}
	if len(os.Args) > 1 && os.Args[1] == "exit" {
		os.Exit(0)
	}
}
