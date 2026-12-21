package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"regia/internal/platform/config"
	"regia/internal/platform/config/env"
)

func TestConfigCommands(t *testing.T) {
	for _, f := range env.Fields(&config.Config{}) {
		for _, k := range []string{f.Name, f.Name + "_FILE"} {
			if _, ok := os.LookupEnv(k); ok {
				t.Setenv(k, "")
				if err := os.Unsetenv(k); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	data := filepath.Join(t.TempDir(), "unopened")
	file := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(file, []byte("synthetic-value"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REGIA_ADMIN_PASSWORD_FILE", file)
	t.Setenv("REGIA_MEMBER_PASSWORD", "synthetic-value")
	t.Setenv("REGIA_LOG_FORMAT", "json")
	t.Setenv("DATABASE_URL", "postgres://user:synthetic-value@127.0.0.1:1/data?sslmode=disable")
	t.Setenv("REGIA_APP_DATABASE_URL", "postgres://app:synthetic-value@127.0.0.1:1/data?sslmode=disable")
	var out bytes.Buffer
	for _, command := range []string{"check", "print"} {
		out.Reset()
		if err := cmdConfig([]string{command, "--data", data}, &out); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(data); !os.IsNotExist(err) {
			t.Fatal("accesso alla cartella dati")
		}
		if strings.Contains(out.String(), "synthetic-value") || strings.Contains(out.String(), file) {
			t.Fatal("segreto o percorso esposto")
		}
	}
	for _, fragment := range []string{`REGIA_ADMIN_PASSWORD="***" (file)`, `REGIA_MEMBER_PASSWORD="***" (variabile)`, `REGIA_HTTP_ADDR=":8080" (predefinito)`, "(flag)"} {
		if !strings.Contains(out.String(), fragment) {
			t.Errorf("manca %s", fragment)
		}
	}
	t.Setenv("REGIA_HTTP_ADDR", "bad")
	out.Reset()
	if err := cmdConfig([]string{"print"}, &out); err == nil || out.Len() != 0 {
		t.Fatal("configurazione non valida stampata")
	}
}
