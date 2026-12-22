//go:build devtools

// Aiuti per le prove dei fornitori.

package itest

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// La prova del perimetro e quella dell’amministratore leggono le rotte dai
// sorgenti, così esercitano anche i gestori spostati in un sottopacchetto.
func apiRoutes(t *testing.T) []route {
	t.Helper()
	routes, err := readAPIRoutes(os.DirFS(filepath.Join("..", "api")))
	if err != nil {
		t.Fatal(err)
	}
	return routes
}

// rawCall chiama l'API senza fermare il test e restituisce stato e codice del problema.
func rawCall(t *testing.T, u *user, method, path string) (int, string) {
	t.Helper()
	var body io.Reader
	if method != http.MethodGet && method != http.MethodDelete {
		body = bytes.NewReader([]byte("{}"))
	}
	req, err := http.NewRequest(method, u.base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := u.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var pr struct {
		Code string `json:"code"`
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &pr)
	return resp.StatusCode, pr.Code
}

type route struct{ method, path string }

func readAPIRoutes(src fs.FS) ([]route, error) {
	re := regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) (/api/v1/[^"\s]*)"`)
	seen := map[route]bool{}
	var out []route
	err := fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !d.Type().IsRegular() {
			return &fs.PathError{Op: "read", Path: path, Err: fs.ErrInvalid}
		}
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return err
		}
		for _, m := range re.FindAllSubmatch(data, -1) {
			rt := route{string(m[1]), string(m[2])}
			if !seen[rt] {
				seen[rt] = true
				out = append(out, rt)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
