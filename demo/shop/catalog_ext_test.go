package shop_test

import (
	"testing"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/demo/shop"
)

func TestCatalogRemove(t *testing.T) {
	c := shop.NewCatalog()
	c.Add("widget", 250)
	c.Remove("widget")
	if c.Len() != 0 {
		t.Errorf("Len() = %d after Remove, want 0", c.Len())
	}
}

func TestCatalogNames(t *testing.T) {
	c := shop.NewCatalog()
	c.Add("gadget", 1200)
	c.Add("widget", 250)
	if names := c.Names(); len(names) != 2 || names[0] != "gadget" {
		t.Errorf("Names() = %v", names)
	}
}

func TestCatalogPick(t *testing.T) {
	pick := func() string {
		return shop.NewCatalog().Pick(nil)
	}
	if got := pick(); got != "" {
		t.Errorf("Pick() = %q on an empty catalog", got)
	}
}
