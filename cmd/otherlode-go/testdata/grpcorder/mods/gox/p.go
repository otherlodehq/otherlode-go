package p

import (
	"fmt"
	"google.golang.org/grpc"
)

var _ = grpc.NewServer

func init() { fmt.Println("init go.a/x") }

func F() {}
