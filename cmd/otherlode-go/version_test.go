package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestVersionOfASourceBuildIsADevelopmentBuild(t *testing.T) {
	cmd := exec.Command(toolBin, "version")
	cmd.Env = goEnv()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if got, want := strings.TrimSpace(string(out)), "otherlode-go a development build"; got != want {
		t.Errorf("version printed %q, want %q", got, want)
	}
}
