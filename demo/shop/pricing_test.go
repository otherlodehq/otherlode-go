package shop

import (
	"fmt"
	"os"
	"testing"

	_ "go.otherlode.dev/go/otherlode"
)

func TestMain(m *testing.M) {
	var a Audit
	a.Record("start")
	os.Exit(m.Run())
}

type ledgerCase struct {
	total int
}

func (c ledgerCase) Refunded() int {
	return Refund(c.total)
}

func TestDiscount(t *testing.T) {
	if got := Discount(1000); got != 100 {
		t.Errorf("Discount(1000) = %d, want 100", got)
	}
	t.Run("refund", func(t *testing.T) {
		if got := Refund(300); got != 300 {
			t.Errorf("Refund(300) = %d, want 300", got)
		}
	})
}

func TestLedgerCase(t *testing.T) {
	if got := (ledgerCase{total: 40}).Refunded(); got != 40 {
		t.Errorf("Refunded() = %d, want 40", got)
	}
}

func TestBulkTotal(t *testing.T) {
	if got := Total(100, 10); got != 900 {
		t.Errorf("Total(100, 10) = %d, want 900", got)
	}
}

func ExampleDiscount() {
	fmt.Println(Discount(500))
	// Output: 50
}

func ExampleAudit_Record() {
	var a Audit
	a.Record("one line")
	fmt.Println(len(a.Entries()))
	// Output: 1
}

func BenchmarkDiscount(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Discount(i)
	}
}

func FuzzDiscount(f *testing.F) {
	f.Add(100)
	f.Fuzz(func(t *testing.T, total int) {
		if total >= 0 && Discount(total) > total {
			t.Errorf("Discount(%d) is larger than the total", total)
		}
	})
}
