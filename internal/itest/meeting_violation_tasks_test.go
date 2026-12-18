//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/grc"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Compiti delle persone, lato server.
//
// Seduta: chi la inizia risulta presente; un punto senza passo attivo dell'organo porta
// l'approvazione in corso e chi la decide (la decisione della seduta non sposta la richiesta).
func TestOndata2ASeduta(t *testing.T) {
	c := newComitatiEnv(t, "o2a")
	_, key := c.toApproval("Portale fornitori", 300)
	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": time.Now().Add(72 * time.Hour).Format(time.RFC3339)}, http.StatusCreated)
	mid := mt["id"].(string)
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items", map[string]any{"element": key}, http.StatusOK)
	m := c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "held"}, http.StatusOK)
	var segPresent, memPresent bool
	for _, a := range c.list(m["attendance"]) {
		switch c.obj(a)["member_id"] {
		case c.seg.member:
			segPresent = c.obj(a)["present"] == true
		case c.mem.member:
			memPresent = c.obj(a)["present"] == true
		}
	}
	if !segPresent || memPresent {
		t.Fatalf("presente chi inizia la seduta, gli altri no: segretario %v, membro %v (%s)", segPresent, memPresent, jsonString(m["attendance"]))
	}
	item := c.obj(c.list(m["items"])[0])
	open := c.obj(item["open_approval"])
	if item["step_active"] != false || open == nil || open["stage"] == "" || !slices.Contains(c.list(open["approvers"]), any("sponsor")) {
		t.Fatalf("punto senza passo dell'organo: l'approvazione in corso e chi la decide: %s", jsonString(item))
	}
	// Sponsor e PMO approvano: ora il passo è dell'organo, nessuna approvazione «altrove».
	c.toCommittee(key)
	item = c.obj(c.list(c.seg.do("GET", "/api/v1/governance/meetings/"+mid, nil, http.StatusOK)["items"])[0])
	if item["step_active"] != true || item["open_approval"] != nil {
		t.Fatalf("passo dell'organo attivo, senza approvazione altrove: %s", jsonString(item))
	}
}

// Vista DPO: «Segnala una violazione» apre l'incidente già segnato come violazione (una transazione);
// chi non può aprire incidenti non lascia nulla a metà e legge chi li apre.
// Rischio: i controlli del ciclo del rischio portano al modulo «Valuta e tratta», non a un campo.
func TestOndata2AViolazioneERischio(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("o2a-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ondata 2 A", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, role := range map[string]string{"dpo": "dpo", "im": "incident_manager"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: "Persona " + name, Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rk := risk.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	dpo := login(t, srv.URL, "dpo@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	incidents := func() int { return len(list(admin.do("GET", "/api/v1/incidents", nil, http.StatusOK)["items"])) }

	// Il DPO non apre incidenti: niente incidente a metà, e l'elenco dice chi li apre.
	dpo.do("POST", "/api/v1/privacy/breaches", map[string]any{"title": "Email ai clienti sbagliati", "note": "indirizzi email"}, http.StatusForbidden)
	if n := incidents(); n != 0 {
		t.Fatalf("nessun incidente aperto dal DPO senza permesso: %d", n)
	}
	br := dpo.do("GET", "/api/v1/privacy/breaches", nil, http.StatusOK)
	if got := jsonString(br["incident_managers"]); got != `["Persona im"]` {
		t.Fatalf("chi apre gli incidenti: %s", got)
	}
	// Chi può fare entrambe le cose registra la violazione in un passo.
	b := admin.do("POST", "/api/v1/privacy/breaches", map[string]any{"title": "Email ai clienti sbagliati", "note": "indirizzi email di 200 clienti"}, http.StatusCreated)
	if b["personal"] != true || b["source"] != "manual" || b["status"] != "open" || !strings.HasPrefix(b["key"].(string), "INC-") {
		t.Fatalf("violazione registrata sull'incidente: %s", jsonString(b))
	}
	found := false
	for _, it := range list(dpo.do("GET", "/api/v1/privacy/breaches", nil, http.StatusOK)["items"]) {
		found = found || obj(it)["key"] == b["key"]
	}
	if !found || incidents() != 1 {
		t.Fatalf("la violazione è nella Vista DPO: %v, incidenti %d", found, incidents())
	}

	// Rischio senza valutazione: «Valuta» è bloccato e il rimedio apre «Valuta e tratta».
	// L'amministratore ne è il titolare: i passaggi del ciclo sono del titolare e del comitato rischi.
	me := obj(admin.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["member_id"]
	r := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Ransomware sulle postazioni", "owner_id": me}, http.StatusCreated)
	el := admin.do("GET", "/api/v1/elements/"+r["key"].(string), nil, http.StatusOK)
	var remedy map[string]any
	for _, tr := range list(el["transitions"]) {
		if obj(tr)["to"] != "Valutato" {
			continue
		}
		for _, g := range list(obj(tr)["gates"]) {
			if obj(g)["key"] == "valutazione_inerente" && obj(g)["passed"] == false {
				remedy = obj(obj(g)["remedy"])
			}
		}
	}
	if remedy == nil || remedy["kind"] != "risk_assessment" {
		t.Fatalf("il controllo della valutazione inerente porta al modulo: %s", jsonString(el["transitions"]))
	}
	admin.do("POST", "/api/v1/elements/"+obj(el["element"])["id"].(string)+"/transitions", map[string]any{"to": "Valutato"}, http.StatusUnprocessableEntity)
}
