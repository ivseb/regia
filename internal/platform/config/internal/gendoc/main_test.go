package main

import (
	"os"
	"testing"
)

func TestConfigurationManual(t *testing.T) {
	b, err := os.ReadFile("../../../../../docs/configuration.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != manual() {
		t.Fatal("rigenera docs/configuration.md con go generate ./internal/platform/config")
	}
}
