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

// «Correggi la fase»: chi amministra i processi (o il demand manager) riporta una richiesta finita per
// errore in una fase finale (qui «Ritirata») in una fase già attraversata, con motivazione. Solo all'indietro, il processo
// non cambia (nessuna versione nuova), restano storia e audit dedicato, e il richiedente riceve l'avviso.
func TestCorreggiFase(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("cor-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Correggi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req": {MemberType: "requester", Roles: []string{"requester"}},
		"dm":  {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"pa":  {Roles: []string{"process_admin"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin, req := login(t, srv.URL, "admin@"+slug+".test", testPassword), login(t, srv.URL, "req@"+slug+".test", testPassword)
	man, pa := login(t, srv.URL, "dm@"+slug+".test", testPassword), login(t, srv.URL, "pa@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const proc = "/api/v1/processes/demand_standard"
	versions := func() int { return len(list(admin.do("GET", proc, nil, http.StatusOK)["versions"])) }
	correction := func(u *user, key string) map[string]any {
		return obj(u.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["phase_correction"])
	}

	// Una richiesta inviata e poi ritirata: ha attraversato Bozza e Inviata.
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Ritirata per errore"}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Ritirata"}, http.StatusOK)

	// Il richiedente non vede la correzione e non la può fare; il demand manager, responsabile della
	// richiesta, sì (non solo chi amministra i processi).
	if c := correction(req, key); c != nil {
		t.Fatalf("il richiedente non deve vedere la correzione: %v", c)
	}
	body := map[string]any{"to": "Inviata", "reason": "ritirata per errore dal richiedente"}
	req.do("POST", "/api/v1/elements/"+key+"/correct-phase", body, http.StatusForbidden)
	if c := correction(man, key); c == nil || c["closed"] != true {
		t.Fatalf("il demand manager deve vedere la correzione: %v", c)
	}

	// Chi amministra i processi vede le fasi già attraversate, nell'ordine del processo.
	c := correction(pa, key)
	if c == nil || c["phase"] != "Ritirata" || c["requester"] != "req" {
		t.Fatalf("correzione proposta: %v", c)
	}
	if tg := list(c["targets"]); len(tg) != 2 || tg[0] != "Bozza" || tg[1] != "Inviata" {
		t.Fatalf("fasi a cui tornare: %v (attese Bozza e Inviata)", tg)
	}

	// Motivazione obbligatoria; mai in avanti né in una fase mai attraversata.
	pa.do("POST", "/api/v1/elements/"+key+"/correct-phase", map[string]any{"to": "Inviata", "reason": "  "}, http.StatusUnprocessableEntity)
	for _, to := range []string{"Triage", "Approvata", "Ritirata", "Inesistente"} {
		if e := pa.do("POST", "/api/v1/elements/"+key+"/correct-phase", map[string]any{"to": to, "reason": "prova"}, http.StatusUnprocessableEntity); e["code"] != "validation.element.correct_phase_target" {
			t.Fatalf("verso %s: %v", to, e)
		}
	}

	// La correzione: torna in Inviata, nessuna versione nuova, storia, audit e avviso al richiedente.
	n := versions()
	pa.do("POST", "/api/v1/elements/"+key+"/correct-phase", body, http.StatusOK)
	if s := state(t, req, key); s != "Inviata" {
		t.Fatalf("dopo la correzione la richiesta è in %q", s)
	}
	if versions() != n {
		t.Fatalf("la correzione non deve creare versioni del processo (%d → %d)", n, versions())
	}
	// Da Inviata, una fase in corso, si torna solo indietro: in Bozza, non di nuovo in Inviata.
	if c := correction(pa, key); c == nil || c["closed"] != false || len(list(c["targets"])) != 1 || list(c["targets"])[0] != "Bozza" {
		t.Fatalf("da Inviata si torna solo in Bozza: %v", c)
	}
	pa.do("POST", "/api/v1/elements/"+key+"/correct-phase", body, http.StatusUnprocessableEntity)
	var corrected bool
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from activities where element_id = $1 and kind = 'state'
		and (added->>'corrected')::boolean and added->>'comment' = $2 and removed->>'name' = 'Ritirata')`, id, body["reason"]).Scan(&corrected); err != nil || !corrected {
		t.Fatalf("la storia non registra la correzione (%v)", err)
	}
	var audited, notified bool
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from audit_log where action = 'element.correct_phase' and entity_id = $1
		and payload->>'reason' = $2 and payload->>'from' = 'Ritirata' and payload->>'to' = 'Inviata')`, id, body["reason"]).Scan(&audited); err != nil || !audited {
		t.Fatalf("manca l'audit element.correct_phase (%v)", err)
	}
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from notifications n join members m on m.id = n.member_id
		where n.element_id = $1 and n.kind = 'phase' and m.display_name = 'req')`, id).Scan(&notified); err != nil || !notified {
		t.Fatalf("il richiedente non ha ricevuto l'avviso (%v)", err)
	}

	// Dopo la correzione la richiesta prosegue con i passaggi normali.
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
}
