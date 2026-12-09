package main

import (
	"slices"
	"testing"
)

func TestListFlags(t *testing.T) {
	got := listFlags([]string{"-o", "app", "-tags", "a,b", "--mod=vendor", "-modfile=x.mod", "-race", ".", "-args", "-tags=no"})
	if want := []string{"-tags=a,b", "-mod=vendor", "-modfile=x.mod"}; !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
