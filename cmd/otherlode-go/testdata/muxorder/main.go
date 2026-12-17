package main

import (
	"fmt"

	one "a.example/one"
	two "b.example/two"
	pre "github.com/aaa/pre"
	zz "github.com/gorilla/zz"
	post "github.com/zzz/post"
	gox "go.a/x"
	_ "go.otherlode.dev/go/otherlode"
	goz "go.z/x"
)

func init() { fmt.Println("init main") }

func main() {
	one.F()
	two.F()
	pre.F()
	zz.F()
	post.F()
	gox.F()
	goz.F()
	fmt.Println("main")
}
