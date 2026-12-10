package shop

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
