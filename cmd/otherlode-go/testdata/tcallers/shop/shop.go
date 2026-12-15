package shop

import "net/http"

type Service struct{ n int }

func New() *Service { return &Service{} }

func (s *Service) CalledByInternal() int {
	if s.n > 0 {
		return s.n
	}
	return 1
}

func (s *Service) CalledByExternal() int                            { return 2 }
func (s *Service) CalledBySubtest() int                             { return 3 }
func (s *Service) CalledByExportMethod() int                        { return 4 }
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func CalledByExport() int    { return 5 }
func CalledByMain() int      { return 6 }
func CalledByBenchmark() int { return 7 }
func CalledByExample() int   { return 8 }
func CalledByFuzz(x int) int { return x + 9 }
func ThroughAlias() int      { return 10 }
