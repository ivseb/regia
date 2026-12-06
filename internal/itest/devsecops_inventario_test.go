package itest

import (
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
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// L'inventario dichiarato tiene allineati i servizi di una fonte: quelli nuovi compaiono, quelli non più
// dichiarati si archiviano da soli, quelli che tornano si ripristinano. Non tocca i servizi di altre fonti
// né quelli archiviati a mano, e un elenco vuoto si rifiuta.
func TestDevsecopsInventarioDichiarato(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "inv-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := slug + "@" + slug + ".test"
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Inventario", AdminEmail: email, AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, email, testPassword)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)

	stato := func() map[string]bool { // nome -> archiviato
		out := map[string]bool{}
		l, _ := admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["services"].([]any)
		for _, it := range l {
			m := it.(map[string]any)
			out[m["name"].(string)] = m["archived_at"] != nil
		}
		return out
	}
	invia := func(want int, nomi ...string) map[string]any {
		t.Helper()
		servizi := []any{}
		for _, n := range nomi {
			servizi = append(servizi, map[string]any{"name": n, "repository": "casa/infra"})
		}
		return bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/service-inventories",
			map[string]any{"format": "regia.devsecops/v1", "source": "casa-infra", "services": servizi}, want)
	}
	nomi := func(v any) string {
		l, _ := v.([]any)
		s := []string{}
		for _, x := range l {
			s = append(s, x.(string))
		}
		return strings.Join(s, ",")
	}

	// Un servizio di un'altra provenienza: l'inventario non lo deve toccare.
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/services", map[string]any{"format": "regia.devsecops/v1", "name": "mio-codice", "repository": "io/mio-codice"}, http.StatusAccepted)

	r := invia(http.StatusOK, "casa-gitea", "casa-monitoring", "casa-traefik")
	if nomi(r["created"]) != "casa-gitea,casa-monitoring,casa-traefik" || nomi(r["archived"]) != "" {
		t.Fatalf("primo invio: %v", r)
	}

	// Tolto il monitoraggio, aggiunta un'app nuova.
	r = invia(http.StatusOK, "casa-gitea", "casa-traefik", "casa-jellyfin")
	if nomi(r["created"]) != "casa-jellyfin" || nomi(r["archived"]) != "casa-monitoring" {
		t.Fatalf("secondo invio: %v", r)
	}
	if s := stato(); !s["casa-monitoring"] || s["casa-gitea"] || s["casa-jellyfin"] || s["mio-codice"] {
		t.Fatalf("stato dopo il secondo invio: %v", s)
	}

	// Il monitoraggio torna: l'inventario ripristina ciò che aveva archiviato lui.
	r = invia(http.StatusOK, "casa-gitea", "casa-traefik", "casa-jellyfin", "casa-monitoring")
	if nomi(r["restored"]) != "casa-monitoring" || stato()["casa-monitoring"] {
		t.Fatalf("ritorno: %v %v", r, stato())
	}

	// Un servizio archiviato a mano resta archiviato anche se è ancora dichiarato.
	var id string
	l, _ := admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["services"].([]any)
	for _, it := range l {
		if m := it.(map[string]any); m["name"] == "casa-traefik" {
			id = m["id"].(string)
		}
	}
	admin.do("PATCH", "/api/v1/devsecops/services/"+id, map[string]any{"archived": true, "note": "non mi interessa"}, http.StatusOK)
	r = invia(http.StatusOK, "casa-gitea", "casa-traefik", "casa-jellyfin", "casa-monitoring")
	if nomi(r["restored"]) != "" || !stato()["casa-traefik"] {
		t.Fatalf("archiviato a mano: %v %v", r, stato())
	}

	// Un elenco vuoto non archivia tutto: si rifiuta.
	invia(http.StatusUnprocessableEntity)
	if s := stato(); s["casa-gitea"] || s["casa-jellyfin"] || s["casa-monitoring"] {
		t.Fatalf("l'elenco vuoto ha archiviato qualcosa: %v", s)
	}
}
