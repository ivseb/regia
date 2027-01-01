//go:build devtools

package demo

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"regia/internal/platform/config"
	"regia/internal/platform/secretbox"
)

func TestInitializeOnceAfterFailedRestore(t *testing.T) {
	dir := t.TempDir()
	failed := errors.New("ripristino interrotto")
	err := initialize(dir, func(stage string) error {
		if err := os.Mkdir(filepath.Join(stage, "pg"), 0700); err != nil {
			t.Fatal(err)
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatal(err)
	}
	if err := initialize(dir, func(stage string) error {
		for _, sub := range []string{"pg", "keys"} {
			if err := os.Mkdir(filepath.Join(stage, sub), 0700); err != nil {
				return err
			}
		}
		return os.WriteFile(filepath.Join(stage, "pg", "PG_VERSION"), []byte("18"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if err := initialize(dir, func(string) error { return failed }); err != nil {
		t.Fatal(err)
	}
}

func TestRefuseExistingDataAndExternalDatabase(t *testing.T) {
	for _, name := range []string{"pg", "keys", "files", ready} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := initialize(dir, func(string) error {
			t.Fatalf("unexpected restore with %s", name)
			return nil
		}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if err := Install(t.Context(), config.Config{DatabaseURL: "postgres://example.invalid"}, "", nil); err == nil {
		t.Fatal("external database accepted")
	}
}

func TestFreshKeysPerVolume(t *testing.T) {
	template := make([]byte, secretbox.KeySize)
	var previous []byte
	for range 2 {
		dir := t.TempDir()
		keys := filepath.Join(dir, "keys")
		if err := os.Mkdir(keys, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(keys, "secrets.key")
		if err := os.WriteFile(path, template, 0600); err != nil {
			t.Fatal(err)
		}
		old, fresh, err := newKeys(dir)
		if err != nil {
			t.Fatal(err)
		}
		current, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(current, template) || bytes.Equal(current, previous) {
			t.Fatal("reused key")
		}
		previous = current
		sealed, err := fresh.Seal([]byte("demo"), "integration:test")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := old.Open(sealed, "integration:test"); err == nil {
			t.Fatal("public key still works")
		}
	}
}
