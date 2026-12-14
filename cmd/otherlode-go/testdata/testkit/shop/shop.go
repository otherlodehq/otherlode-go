package shop

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	ErrQty     = errors.New("quantity must be positive")
	ErrUnknown = errors.New("unknown item")
)

type Service struct{ stock map[string]int }

func New() *Service { return &Service{stock: map[string]int{"apple": 5}} }

func (s *Service) Place(item string, n int) (int, error) {
	if n <= 0 {
		return 0, ErrQty
	}
	left, err := s.lookup(item)
	if err != nil {
		return 0, err
	}
	s.stock[item] = left - n
	return left - n, nil
}

func (s *Service) lookup(item string) (int, error) {
	n, ok := s.stock[item]
	if !ok {
		return 0, ErrUnknown
	}
	return n, nil
}

func Early(n int) int {
	if n > 0 {
		return n
	}
	return 0
}

func (s *Service) Unused() string { return "never called" }

func Size(n int) string {
	switch {
	case n < 10:
		return "small"
	case n < 100:
		return "medium"
	default:
		return "large"
	}
}

func Sum(xs []int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}

func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", s.getOrder)
	mux.HandleFunc("POST /orders", s.postOrder)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	return mux
}

func (s *Service) getOrder(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, r.PathValue("id"))
}

func (s *Service) postOrder(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
}

func native(a, b int) int
