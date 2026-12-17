package p

import (
	"fmt"
	"github.com/gorilla/mux"
)

var _ = mux.NewRouter

func init() { fmt.Println("init github.com/zzz/post") }

func F() {}
