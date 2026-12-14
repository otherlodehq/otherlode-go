package lib

import (
	"fmt"
	"io"
	_ "unsafe"
)

type Q struct{}

func (Q) Name() string { return "q" }
func (Q) hidden()      {}

type T struct{}

func (*T) Write(p []byte) (int, error) { return len(p), nil }
func (*T) Extra()                      {}

type Quiet struct{}

func (Quiet) String() string { return "quiet" }

type Dual struct{}

func (Dual) Read(p []byte) (int, error) { return 0, io.EOF }
func (Dual) Close() error               { return nil }

type Plain struct{}

func (Plain) Describe() string { return "plain" }

func Take(fmt.Stringer, io.Closer, io.Reader, io.ReadCloser) {}

func Blank()      {}
func Handle()     {}
func shared()     {}
func shared2()    {}
func handler()    {}
func Unlabelled() {}
func target() int { return 2 }

func wrap(f func(), x any) any { return nil }

var A = wrap(shared, B)
var B = wrap(shared, nil)
var h = handler
var cl = func() { shared2() }

//go:linkname pushed example.com/outside/consumer.Pushed
func pushed() int { return 1 }

func Run() int { return target() }
