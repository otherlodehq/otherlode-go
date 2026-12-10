package main

import (
	"os"
	"testing"
	"time"

	"example.com/basic/shop"
)

func TestWaitForFlush(t *testing.T) {
	if os.Getenv("BASIC_WAIT") == "" {
		t.Skip("set BASIC_WAIT to wait for a flush")
	}
	shop.Total(1)
	time.Sleep(3 * time.Second)
}
