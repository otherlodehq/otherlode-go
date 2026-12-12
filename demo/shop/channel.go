package shop

// Channel is where an order came from.
type Channel int

//go:generate go run golang.org/x/tools/cmd/stringer@v0.54.0 -type=Channel

// The order channels.
const (
	Web Channel = iota
	Phone
	Store
)
