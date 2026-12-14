//go:build !amd64

package util

func addAsm(a, b int) int { return a + b }
