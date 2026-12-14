//go:build !linux

package hard

func Platform() string { return "other" }
