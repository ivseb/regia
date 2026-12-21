package env

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCISecretFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("synthetic-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{"REGIA_TOKEN_FILE": path, "REGIA_DIGEST": "digest", "DATABASE_URL_FILE": "missing"}
	lookup := func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
	c, err := LoadCI(lookup)
	if err != nil || c.Digest != "digest" || c.Token != "synthetic-value" {
		t.Fatal("configurazione CI inattesa")
	}
	vars["REGIA_TOKEN"] = ""
	if _, err := LoadCI(lookup); err == nil {
		t.Fatal("segreto doppio accettato")
	}
}
