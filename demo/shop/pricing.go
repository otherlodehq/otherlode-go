package shop

import "strconv"

// Total returns the price of qty items, with a bulk discount from ten.
func Total(unit, qty int) int {
	total := unit * qty
	if qty >= 10 {
		return total - Discount(total)
	}
	return total
}

// Discount returns ten percent of total.
func Discount(total int) int {
	return total / 10
}

// Refund returns the amount given back for an order.
func Refund(total int) int {
	return total
}

// Shipping returns the shipping cost in cents for a region.
func Shipping(region string) int {
	switch region {
	case "eu":
		return 900
	case "us":
		return 500
	}
	return 0
}

// Describe names the kind of a line value.
func Describe(v any) string {
	switch v.(type) {
	case int:
		return "quantity"
	case string:
		return "item"
	}
	return "unknown"
}

// Coupons returns total less the value of each coupon.
func Coupons(total int, coupons []int) int {
	for _, c := range coupons {
		total -= c
	}
	return total
}

// Lines returns the number of units in an order.
func Lines(qtys []int) int {
	n := 0
	for _, q := range qtys {
		n += q
	}
	return n
}

// Wait returns the next ready order, or false when the shop is closed.
func Wait(orders <-chan int, closed <-chan struct{}) (int, bool) {
	select {
	case qty := <-orders:
		return qty, true
	case <-closed:
		return 0, false
	}
}

// ParseQty reads a quantity.
func ParseQty(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n, nil
}
