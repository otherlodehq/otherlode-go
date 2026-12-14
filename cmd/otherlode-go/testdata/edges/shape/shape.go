package shape

import (
	"fmt"
	"sync"
)

type Shape interface{ Area() float64 }

type Named interface {
	Shape
	fmt.Stringer
}

type Square struct{ side float64 }

func NewSquare(side float64) *Square { return &Square{side: side} }

func (s *Square) Area() float64 { return s.side * s.side }

func (s *Square) String() string { return fmt.Sprintf("square %v", s.side) }

type Compound struct {
	*Square
	Name string
}

func (c Compound) Describe() string { return c.Name + ": " + c.String() }

func Describe(s Shape) string {
	if n, ok := s.(Named); ok {
		return n.String()
	}
	return fmt.Sprint(s.Area())
}

func Apply(f func() float64) float64 { return f() }

func Fanout(n int) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tally(i)
		}()
	}
}

func tally(i int) { _ = i }

func unused() { tally(0) }
