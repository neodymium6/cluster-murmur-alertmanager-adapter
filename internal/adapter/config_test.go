package adapter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigValidate(t *testing.T) {
	if err := testConfig().Validate(); err != nil {
		t.Fatalf("expected valid configuration: %v", err)
	}

	invalid := testConfig()
	invalid.Alerts["ExampleUnavailable"] = AlertMapping{
		Subject:    "example-component",
		Group:      "operations",
		Summary:    "summary",
		Severities: []string{"warning", "warning"},
	}
	if err := invalid.Validate(); err == nil {
		t.Fatal("expected duplicate severity to be rejected")
	}
}

func TestLoadConfigRejectsUnknownAndDuplicateFields(t *testing.T) {
	directory := t.TempDir()
	for name, contents := range map[string]string{
		"unknown":   `{"version":1,"source":"alertmanager","unknown":true,"alerts":{}}`,
		"duplicate": `{"version":1,"version":1,"source":"alertmanager","alerts":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(directory, name+".json")
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConfig(path); err == nil {
				t.Fatal("expected invalid configuration")
			}
		})
	}
}

func TestReadTokenRejectsWhitespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("0123456789abcdef0123456789abcdef\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadToken(path); err == nil {
		t.Fatal("expected token with newline to be rejected")
	}
}
