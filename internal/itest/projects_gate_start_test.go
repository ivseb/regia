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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Avvio di un work package dietro un cancello chiuso: «Avvia» compare già
// bloccato, con il motivo e il rimedio che porta al piano («Chiedi l'approvazione del cancello»,
// poi «Apri il piano» mentre è in approvazione); il passaggio forzato è rifiutato; approvato il
// cancello, si avvia. Le voci della fase con il cancello non sono ferme. La pagina del progetto dice a chi coordina
// quante parti aspettano il cancello e di quale fase (GET /projects/{ref}/held-parts).
func TestSetupGateBlocked(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("canc-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Cancello", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "sponsor@" + slug + ".test", Name: "Sara Sponsor",
		Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sponsor := login(t, srv.URL, "sponsor@"+slug+".test", testPassword)

	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Cancello all'avvio", "template": "mixed"}, http.StatusCreated)
	key := prj["key"].(string)
	phases := admin.do("GET", "/api/v1/projects/"+key+"/plan", nil, http.StatusOK)["phases"].([]any)
	if len(phases) < 2 {
		t.Fatalf("servono almeno due fasi: %v", phases)
	}
	first, second := phases[0].(map[string]any), phases[1].(map[string]any)
	fid := first["id"].(string)
	admin.do("PATCH", "/api/v1/plan-phases/"+fid, map[string]any{"gate_enabled": true}, http.StatusOK)
	item := func(title, phase string) map[string]any {
		t.Helper()
		return admin.do("POST", "/api/v1/projects/"+key+"/items", map[string]any{"kind": "work_package", "title": title,
			"delivery_mode": "waterfall", "phase_id": phase}, http.StatusCreated)
	}
	before := item("Analisi", fid)
	after := item("Realizzazione", second["id"].(string))
	plan := "/projects/" + key + "/plan"

	// Il passaggio «Avvia» (verso In corso) e il suo controllo del cancello.
	startOf := func(ref string) (map[string]any, map[string]any) {
		t.Helper()
		for _, tr := range admin.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)["transitions"].([]any) {
			m := tr.(map[string]any)
			if m["to"] != "In corso" {
				continue
			}
			for _, g := range m["gates"].([]any) {
				if gm := g.(map[string]any); gm["key"] == "phase_gate" {
					return m, gm
				}
			}
			return m, nil
		}
		t.Fatalf("%s: nessun passaggio verso «In corso»", ref)
		return nil, nil
	}
	blocked := func(tr map[string]any) string {
		var out []string
		for _, b := range tr["blocked"].([]any) {
			out = append(out, b.(string))
		}
		return strings.Join(out, "; ")
	}

	// Le parti ferme al cancello, come le legge la pagina del progetto.
	held := func(u *user) map[string]any {
		t.Helper()
		return u.do("GET", "/api/v1/projects/"+key+"/held-parts", nil, http.StatusOK)
	}

	// --- Cancello da chiedere: bloccato prima del clic, con il rimedio -------------------------
	tr, g := startOf(after["key"].(string))
	if g == nil || g["passed"] != false || g["warning"] == true {
		t.Fatalf("il cancello deve bloccare «Avvia»: %v", tr)
	}
	if b := blocked(tr); !strings.Contains(b, "«"+first["name"].(string)+"»") || !strings.Contains(b, "non è ancora stata chiesta") {
		t.Fatalf("motivo del blocco: %q", b)
	}
	rm, _ := g["remedy"].(map[string]any)
	if rm["kind"] != "link" || rm["target"] != plan || rm["label"] != "Chiedi l'approvazione del cancello" {
		t.Fatalf("rimedio del cancello da chiedere: %v", g)
	}
	// Forzato via API: rifiutato con lo stesso motivo.
	res := admin.do("POST", "/api/v1/elements/"+after["id"].(string)+"/transitions", map[string]any{"to": "In corso"}, http.StatusUnprocessableEntity)
	if detail, _ := res["detail"].(string); !strings.Contains(detail, "cancello da approvare") {
		t.Fatalf("passaggio forzato: %v", res)
	}
	// Il progetto lo dice a chi coordina: una parte ferma, per quale fase, e chi pianifica può chiedere il cancello.
	// Finché il progetto è in pianificazione non è in esecuzione: a fermare le parti è ancora il suo avvio.
	if h := held(admin); h["held"] != 1.0 || h["accepted"] != 0.0 || h["phase"] != first["name"] || h["status"] != "open" || h["can_ask"] != true || h["running"] != false {
		t.Fatalf("parti ferme col cancello da chiedere: %v", h)
	}
	// Accettare la parte non è avviare il lavoro: l'area la prende in carico anche col cancello da chiedere,
	// e «Avvia» resta fermo.
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Area collaudo"}, http.StatusCreated)
	part := admin.do("POST", "/api/v1/projects/"+key+"/items", map[string]any{"kind": "work_package", "title": "Collaudo",
		"delivery_mode": "waterfall", "phase_id": second["id"], "team_id": team["id"]}, http.StatusCreated)
	for _, to := range []string{"Proposto", "Accettato"} {
		admin.do("POST", "/api/v1/elements/"+part["id"].(string)+"/transitions", map[string]any{"to": to, "comment": "La parte si accetta prima del cancello."}, http.StatusOK)
	}
	if tr, g := startOf(part["key"].(string)); g == nil || g["passed"] != false {
		t.Fatalf("dopo l'accettazione «Avvia» deve restare fermo al cancello: %v", tr)
	}
	waiting := func() bool {
		n := admin.do("GET", "/api/v1/projects/"+key+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)
		for _, reason := range n["reasons"].([]any) {
			if reason == "waiting_gate" {
				if n["signal"] == "green" {
					t.Fatal("il semaforo non segnala parti accettate ma ferme")
				}
				return true
			}
		}
		return false
	}
	if waiting() {
		t.Fatal("nessun allarme per le normali fasi di pianificazione")
	}
	// Due parti ferme, una già accettata dalla sua area; a progetto in esecuzione lo si dice.
	admin.do("POST", "/api/v1/elements/"+prj["id"].(string)+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	if !waiting() {
		t.Fatal("manca il motivo per le parti in attesa")
	}
	checkProjectListFilters(t, admin, key)
	if h := held(admin); h["held"] != 2.0 || h["accepted"] != 1.0 || h["phase"] != first["name"] || h["status"] != "open" || h["running"] != true {
		t.Fatalf("parti ferme dopo l'accettazione: %v", h)
	}
	// La voce della fase con il cancello non è ferma.
	if tr, g := startOf(before["key"].(string)); g != nil || len(tr["blocked"].([]any)) != 0 {
		t.Fatalf("la voce della fase del cancello non deve essere bloccata: %v", tr)
	}

	// --- In approvazione: ancora bloccato, il rimedio apre il piano -----------------------------
	if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return engine.SetStakeholder(ctx, tx, engine.Actor{MemberID: ten.AdminMemberID, Permissions: []string{"*"}}, prj["id"].(string), "sponsor", sponsor.member, "", false)
	}); err != nil {
		t.Fatal(err)
	}
	admin.do("POST", "/api/v1/plan-phases/"+fid+"/gate", nil, http.StatusOK)
	tr, g = startOf(after["key"].(string))
	if g == nil || g["passed"] != false || !strings.Contains(blocked(tr), "in corso") {
		t.Fatalf("in approvazione resta bloccato: %v", tr)
	}
	if rm, _ := g["remedy"].(map[string]any); rm["target"] != plan || rm["label"] != "Apri il piano" {
		t.Fatalf("rimedio in approvazione: %v", g)
	}
	if h := held(admin); h["held"] != 2.0 || h["status"] != "pending" {
		t.Fatalf("parti ferme col cancello in approvazione: %v", h)
	}
	// Chi vede il progetto senza pianificarlo legge lo stesso conto.
	if h := held(sponsor); h["held"] != 2.0 || h["phase"] != first["name"] {
		t.Fatalf("parti ferme viste dallo sponsor: %v", h)
	}

	// --- Approvato: si avvia ----------------------------------------------------------------
	for _, it := range sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["element_key"] == key {
			sponsor.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		}
	}
	if tr, g := startOf(after["key"].(string)); g != nil || len(tr["blocked"].([]any)) != 0 {
		t.Fatalf("approvato il cancello, «Avvia» è libero: %v", tr)
	}
	if waiting() {
		t.Fatal("il segnale deve rientrare dopo l’approvazione")
	}
	if h := held(admin); h["held"] != 0.0 || h["phase"] != "" || h["status"] != "" {
		t.Fatalf("approvato il cancello non resta ferma nessuna parte: %v", h)
	}
	admin.do("POST", "/api/v1/elements/"+after["id"].(string)+"/transitions", map[string]any{"to": "In corso"}, http.StatusOK)
}
