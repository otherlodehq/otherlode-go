package weave

import (
	"slices"
	"testing"
)

func TestSiteKeysMatchAKnownVector(t *testing.T) {
	for name, c := range map[string]struct {
		src  string
		want []string
	}{
		"if": {`package p

func F(x int) int {
	if x > 0 {
		return 1
	}
	return 2
}
`, []string{"0d596711b0ce33fc1f330b2db76ecfbf", "12a84fe9c424de386d8d972dd42926a0", "71c3857d28bfa7f247c45f041be5bd62"}},
		"switch": {`package p

func F(x int) int {
	switch x {
	case 1:
		return 1
	}
	return 2
}
`, []string{"43bfd1ceb1a03ae7fbc30bd431b6ef72", "a69e667494deb0b62722f55144be7c21", "cf0e70196fc75e31cd6b2acdd4d3b350"}},
		"select": {`package p

func F(c chan int) int {
	select {
	case v := <-c:
		return v
	default:
		return 2
	}
}
`, []string{"162da4f30652451b36187b5899badab7", "d3604e0545dc4925de400319d66d66dd", "07393f7320391d994ef6a540f650e4fd"}},
		"loop": {`package p

func F(x int) int {
	for i := 0; i < x; i++ {
		x--
	}
	return x
}
`, []string{"4d284e6adc865956221a1593494aea66", "4ec53abf035428c46091e516b480b531"}},
		"init statement": {`package p

func F(x int) int {
	if y := x + 1; y > 0 {
		return 1
	}
	return 2
}
`, []string{"11d989fcf31baec7508518ce399beb9f", "13df835f14b028fe7ed9f96840aab541", "325cd8ba4e74ea1fd5605ccd50d19669"}},
	} {
		m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "a.go", Src: []byte(c.src)}).Manifest
		var got []string
		for _, s := range probe(t, m, "example.com/p/a.go", "F").Sites {
			got = append(got, s.Key)
			for _, o := range s.Outcomes {
				got = append(got, o.Key)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: keys %q", name, got)
		}
	}
}
