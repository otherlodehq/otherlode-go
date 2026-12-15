package shop

import "testing"

func BenchmarkCalled(b *testing.B) {
	for i := 0; i < b.N; i++ {
		CalledByBenchmark()
	}
}
