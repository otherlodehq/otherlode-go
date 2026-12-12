package shop

// Tier is a customer's pricing tier.
type Tier int

//go:generate go run golang.org/x/tools/cmd/stringer@v0.54.0 -type=Tier

// The pricing tiers.
const (
	Standard Tier = iota
	Plus
	Premium
)
