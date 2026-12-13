// Package ledger records refunds for the demo's refund route.
package ledger

import "example.com/units"

// Credit returns the amount a refund of total cents gives back.
func Credit(total int) units.Cents {
	return units.Cents(total)
}
