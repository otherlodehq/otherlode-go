package shop

import (
	"math/rand/v2"
	"sort"
)

// Catalog maps item names to prices in cents.
type Catalog struct {
	items map[string]int
}

// NewCatalog returns an empty catalog.
func NewCatalog() *Catalog {
	return &Catalog{items: map[string]int{}}
}

// Add sets an item's price.
func (c *Catalog) Add(name string, cents int) {
	c.items[name] = cents
}

// Remove deletes an item.
func (c *Catalog) Remove(name string) {
	delete(c.items, name)
}

// Len returns the number of items.
func (c Catalog) Len() int {
	return len(c.items)
}

// Names returns the item names in order.
func (c Catalog) Names() []string {
	names := make([]string, 0, len(c.items))
	for n := range c.items {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Pick returns a random item name, or "" for an empty catalog.
func (c Catalog) Pick(r *rand.Rand) string {
	names := c.Names()
	if len(names) == 0 {
		return ""
	}
	return names[r.IntN(len(names))]
}

// Price returns an item's price and whether the item exists.
func (c *Catalog) Price(name string) (int, bool) {
	if cents, ok := c.items[name]; ok {
		return cents, true
	}
	missing := func() (int, bool) { return 0, false }
	return missing()
}
