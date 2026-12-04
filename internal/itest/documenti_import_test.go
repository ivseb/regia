package itest

import (
	"archive/zip"
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/knowledge"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Simulazione Voltaria (F82): importando uno zip le cartelle con un numero si ordinano come numeri (PRJ-4 prima di
// PRJ-10), il file che porta il nome della cartella (o index/README) ne è la pagina e il titolo di una cartella senza
// pagina conserva i trattini del nome.
func TestImportZipOrdineNaturaleECartelle(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("kbi-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Import", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{knowledge.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(), MaxUploadBytes: 1 << 20,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "PRJ", "name": "Progetti 2026"}, http.StatusCreated)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	add("PRJ-10/scheda.md", "# Scheda dieci\n\nTesto.\n")
	add("PRJ-4/scheda.md", "# Scheda quattro\n\nTesto.\n")
	add("PRJ-22-casse/PRJ-22-casse.md", "Le casse self-service.\n")
	add("PRJ-22-casse/avvio.md", "# Avvio\n\nTesto.\n")
	add("PRJ-30-vuota/dettaglio.md", "# Dettaglio\n\nTesto.\n")
	_ = zw.Close()
	rep := admin.importZip("/api/v1/kb/spaces/PRJ/import", buf.Bytes(), true, "", http.StatusOK)
	var seq []string
	for _, it := range rep["items"].([]any) {
		m := it.(map[string]any)
		if m["level"].(float64) == 0 {
			seq = append(seq, m["title"].(string))
		}
	}
	want := "PRJ-4|PRJ-10|PRJ-22-casse|PRJ-30-vuota"
	if got := strings.Join(seq, "|"); got != want {
		t.Fatalf("cartelle in ordine naturale e con i trattini: %q, attese %q", got, want)
	}
	for _, it := range rep["items"].([]any) {
		m := it.(map[string]any)
		if m["title"] == "PRJ-22-casse" && (m["synthetic"] == true || m["chars"].(float64) == 0) {
			t.Fatalf("la pagina della cartella deve avere il testo del file omonimo: %v", m)
		}
		if m["title"] == "PRJ-30-vuota" && m["synthetic"] != true {
			t.Fatalf("la cartella senza file omonimo resta vuota: %v", m)
		}
	}
}
