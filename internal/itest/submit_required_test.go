//go:build devtools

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
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Descrizione e unità richiedente obbligatorie all'invio per le organizzazioni nuove (quelle create con le
// configurazioni di partenza di Provisioners: «regia tenant create» e interfaccia). Le organizzazioni già
// esistenti, qui quella con il solo demand.Provision, restano com'erano: il portale chiede conferma e la scheda
// lascia passare. L'obbligo sta nel processo («Invia» ha due controlli), vale per la scheda, per «+ Crea» e per
// «Nuova richiesta» (che creano una bozza) e per il portale, che lo dice prima di inviare.
func TestInvioObbligatorioOrganizzazioniNuove(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	mk := func(slug string, prov []tenant.Provisioner) *user {
		if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: slug, AdminEmail: "admin@" + slug + ".test",
			AdminPassword: testPassword, Provision: prov}); err != nil {
			t.Fatal(err)
		}
		return nil
	}
	nuova, vecchia := "inv-n-"+stamp, "inv-v-"+stamp
	mk(nuova, api.Provisioners())
	mk(vecchia, []tenant.Provisioner{demand.Provision})
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	invia := func(who *user, ref string, status int) map[string]any {
		t.Helper()
		el := obj(who.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)["element"])
		return who.do("POST", "/api/v1/elements/"+el["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, status)
	}

	// --- Organizzazione nuova -----------------------------------------------------------------------------
	adm := login(t, srv.URL, "admin@"+nuova+".test", testPassword)
	// «+ Crea» e «Nuova richiesta» creano una bozza anche senza descrizione e unità: l'obbligo è all'invio.
	bozza := adm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Senza dati"}, http.StatusCreated)
	key := bozza["key"].(string)
	got := invia(adm, key, http.StatusUnprocessableEntity)
	if s := jsonString(got); !strings.Contains(s, "descrizione") && !strings.Contains(s, "unità richiedente") {
		t.Fatalf("l'invio senza descrizione e unità deve dire cosa manca: %v", got)
	}
	unit := adm.do("POST", "/api/v1/org/units", map[string]any{"name": "Area Clienti"}, http.StatusCreated)["id"].(string)
	full := adm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Completa", "description": "Serve un nuovo servizio", "requesting_unit_id": unit}, http.StatusCreated)
	invia(adm, full["key"].(string), http.StatusOK)

	// Il portale: la voce dice che la descrizione è obbligatoria e l'unità è un campo obbligatorio.
	var entry map[string]any
	for _, e := range list(adm.do("GET", "/api/v1/portal", nil, http.StatusOK)["entries"]) {
		if obj(e)["type"] == "business_request" {
			entry = obj(e)
		}
	}
	if entry == nil || entry["desc_required"] != true {
		t.Fatalf("nel portale di un'organizzazione nuova la descrizione è obbligatoria: %v", entry)
	}
	unitReq := false
	for _, st := range list(entry["steps"]) {
		for _, f := range list(obj(st)["fields"]) {
			if obj(f)["key"] == "requesting_unit_id" && obj(f)["required"] == true {
				unitReq = true
			}
		}
	}
	if !unitReq {
		t.Fatalf("nel portale di un'organizzazione nuova l'unità richiedente è obbligatoria: %v", entry["steps"])
	}
	// La bozza del portale si salva senza; l'invio no. Con tutto, parte.
	dr := adm.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": entry["key"], "title": "Dal portale", "data": map[string]any{}}, http.StatusCreated)
	adm.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusUnprocessableEntity)
	adm.do("PUT", "/api/v1/portal/drafts/"+dr["id"].(string), map[string]any{"entry": entry["key"], "title": "Dal portale",
		"data": map[string]any{"description": "Un bisogno", "requesting_unit_id": unit}}, http.StatusOK)
	adm.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)

	// --- Organizzazione esistente: com'era --------------------------------------------------------------
	old := login(t, srv.URL, "admin@"+vecchia+".test", testPassword)
	b := old.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Senza dati"}, http.StatusCreated)
	invia(old, b["key"].(string), http.StatusOK)
	for _, e := range list(old.do("GET", "/api/v1/portal", nil, http.StatusOK)["entries"]) {
		if obj(e)["type"] == "business_request" && obj(e)["desc_required"] == true {
			t.Fatalf("un'organizzazione esistente non deve avere obblighi nuovi in silenzio: %v", e)
		}
	}
}
