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
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Regola predefinita della pubblicazione: oltre alle fasi iniziali passano alla versione nuova le fasi
// di cui la bozza cambia i passaggi in uscita (ChangedExits).
func testRuleExitsChanged(t *testing.T) {
	t.Helper()
	prev := &engine.Workflow{
		Phases: []engine.Phase{
			{Name: "Bozza", Category: "todo"}, {Name: "Valutazione", Category: "in_progress"},
			{Name: "Chiusa", Category: "done"}, {Name: "Ritirata", Category: "cancelled", OffPath: true},
			{Name: "Sospesa", Category: "in_progress", OffPath: true},
		},
		Initial: "Bozza",
		Transitions: []engine.Transition{
			{From: []string{"Bozza"}, To: "Valutazione", Label: "Invia", Roles: []string{"requester", "sponsor"}},
			{From: []string{"Valutazione"}, To: "Chiusa", Label: "Chiudi", Gates: []string{"g1"}},
			{From: []string{"Valutazione"}, To: "Sospesa", Label: "Sospendi"},
			{From: []string{"Bozza", "Valutazione"}, To: "Ritirata", Label: "Ritira"},
		},
		Gates: []engine.Gate{{Key: "g1", Name: "Stima", Condition: "stima presente"}},
	}
	clone := func(fn func(w *engine.Workflow)) *engine.Workflow {
		w := *prev
		w.Phases = slices.Clone(prev.Phases)
		w.Gates = slices.Clone(prev.Gates)
		w.Transitions = nil
		for _, tr := range prev.Transitions {
			tr.From, tr.Roles, tr.Gates = slices.Clone(tr.From), slices.Clone(tr.Roles), slices.Clone(tr.Gates)
			w.Transitions = append(w.Transitions, tr)
		}
		fn(&w)
		return &w
	}
	mode := func(next *engine.Workflow, phase string) string {
		return engine.DefaultTransitionRule(prev, next).ModeOf(phase)
	}

	// Uscita aggiunta da Ritirata (anche scritta con altre maiuscole): Ritirata passa alla nuova.
	resume := clone(func(w *engine.Workflow) {
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{"ritirata"}, To: "Bozza", Label: "Riprendi"})
	})
	if mode(resume, "Ritirata") != engine.ModeAuto || mode(resume, "Valutazione") != engine.ModeStay || mode(resume, "Bozza") != engine.ModeAuto {
		t.Fatalf("uscita aggiunta: %v", engine.DefaultTransitionRule(prev, resume))
	}
	if got := engine.ChangedExits(prev, resume); !slices.Equal(got, []string{"Ritirata"}) {
		t.Fatalf("fasi con le uscite cambiate: %v", got)
	}

	// Uscite invariate: ordine dei passaggi e dei ruoli diverso, etichetta e nome del controllo cambiati.
	same := clone(func(w *engine.Workflow) {
		slices.Reverse(w.Transitions)
		w.Transitions[len(w.Transitions)-1].Roles = []string{"sponsor", "requester"}
		w.Transitions[0].Label = "Ritira la richiesta"
		w.Gates[0].Name = "Stima fatta"
	})
	if got := engine.ChangedExits(prev, same); len(got) != 0 {
		t.Fatalf("uscite invariate segnate come cambiate: %v", got)
	}
	if mode(same, "Valutazione") != engine.ModeStay || mode(same, "Ritirata") != engine.ModeStay || mode(same, "Bozza") != engine.ModeAuto {
		t.Fatalf("uscite invariate: %v", engine.DefaultTransitionRule(prev, same))
	}

	// Cambia ciò che decide il percorso: ruoli, destinazione, condizione del controllo, passaggio da «*».
	for name, c := range map[string]struct {
		fn    func(w *engine.Workflow)
		phase string
	}{
		"ruoli":        {func(w *engine.Workflow) { w.Transitions[0].Roles = []string{"requester"} }, "Bozza"},
		"destinazione": {func(w *engine.Workflow) { w.Transitions[2].To = "Chiusa" }, "Valutazione"},
		"controllo":    {func(w *engine.Workflow) { w.Gates[0].Condition = "stima > 0" }, "Valutazione"},
		"condizione":   {func(w *engine.Workflow) { w.Transitions[1].When = "importo < 1000" }, "Valutazione"},
		"da qualunque": {func(w *engine.Workflow) {
			w.Transitions = append(w.Transitions, engine.Transition{From: []string{"*"}, To: "Sospesa"})
		}, "Valutazione"},
	} {
		next := clone(c.fn)
		if !slices.Contains(engine.ChangedExits(prev, next), c.phase) || mode(next, c.phase) != engine.ModeAuto {
			t.Fatalf("%s: %s dovrebbe passare alla nuova (%v)", name, c.phase, engine.ChangedExits(prev, next))
		}
	}
	// Il passaggio da «*» non esce dalle fasi terminali.
	if slices.Contains(engine.ChangedExits(prev, clone(func(w *engine.Workflow) {
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{"*"}, To: "Sospesa"})
	})), "Ritirata") {
		t.Fatal("«*» non vale per una fase terminale")
	}

	// Fase sparita nella bozza: non passa per le uscite (resta), anche se le altre cambiano.
	gone := clone(func(w *engine.Workflow) {
		w.Phases = slices.DeleteFunc(w.Phases, func(p engine.Phase) bool { return p.Name == "Sospesa" })
		w.Transitions = slices.DeleteFunc(w.Transitions, func(tr engine.Transition) bool { return tr.To == "Sospesa" })
	})
	if slices.Contains(engine.ChangedExits(prev, gone), "Sospesa") || mode(gone, "Sospesa") != engine.ModeStay {
		t.Fatalf("fase sparita: %v", engine.DefaultTransitionRule(prev, gone))
	}
	if mode(gone, "Valutazione") != engine.ModeAuto {
		t.Fatal("Valutazione perde l'uscita verso Sospesa: dovrebbe passare alla nuova")
	}
	// Fase iniziale sparita: resta «auto» come prima (l'anteprima la segna «manuale»).
	noInit := clone(func(w *engine.Workflow) { w.Phases[0].Name = "Richiesta" })
	if mode(noInit, "Bozza") != engine.ModeAuto {
		t.Fatal("fase iniziale: resta auto")
	}
}

// Pubblicazione dall'editor: le richieste ferme in «Ritirata», anche su versioni vecchie, passano alla
// versione nuova se la bozza aggiunge un'uscita da lì. L'editor lo dice prima (check → moving),
// l'anteprima lo propone (auto) e la pubblicazione con la regola dell'anteprima le sposta.
func TestPublicationChangedOutputs(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("usc-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Uscite", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}}); err != nil {
		t.Fatal(err)
	}
	in := tenant.MemberInput{TenantSlug: slug, Email: "req@" + slug + ".test", Name: "req", Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}
	if _, err := tenant.AddMember(ctx, d, in); err != nil {
		t.Fatal(err)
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
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const proc = "/api/v1/processes/demand_standard"
	fromWithdrawn := func(tr any) bool { return slices.Contains(list(obj(tr)["from"]), any("Ritirata")) }
	// Definizione in vigore, con o senza l'uscita da «Ritirata».
	definition := func(withResume bool) map[string]any {
		def := obj(admin.do("GET", proc, nil, http.StatusOK)["current"])
		var trs []any
		for _, tr := range list(def["transitions"]) {
			if !fromWithdrawn(tr) {
				trs = append(trs, tr)
			}
		}
		if withResume {
			trs = append(trs, map[string]any{"from": []string{"Ritirata"}, "to": "Bozza", "label": "Riprendi", "roles": []string{"requester", "sponsor"}})
		}
		def["transitions"] = trs
		return def
	}
	publishPlain := func(def map[string]any) {
		admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "prova"}, http.StatusOK)
		admin.do("POST", proc+"/publish", map[string]any{"notes": "prova"}, http.StatusOK)
	}
	newRequest := func(title, to string) string {
		id := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)["id"].(string)
		req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
		return id
	}
	procVersion := func(id string) int {
		return int(admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["process"].(map[string]any)["version"].(float64))
	}

	// Due versioni senza uscita da «Ritirata»: una richiesta ritirata su ciascuna, una in triage sull'ultima.
	publishPlain(definition(false))
	a := newRequest("Ritirata su una versione vecchia", "Ritirata")
	publishPlain(definition(false))
	b := newRequest("Ritirata sulla versione in vigore", "Ritirata")
	c := newRequest("In triage", "Inviata")
	admin.do("POST", "/api/v1/elements/"+c+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	va, vb := procVersion(a), procVersion(b)
	if va == vb {
		t.Fatalf("le due ritirate dovrebbero stare su versioni diverse: %d %d", va, vb)
	}

	// L'editor: con la definizione in vigore non si sposta nulla; con «Riprendi» le due ritirate.
	if m := list(admin.do("POST", proc+"/check", map[string]any{"definition": definition(false)}, http.StatusOK)["moving"]); len(m) != 0 {
		t.Fatalf("senza modifiche nessuno spostamento: %v", m)
	}
	m := list(admin.do("POST", proc+"/check", map[string]any{"definition": definition(true)}, http.StatusOK)["moving"])
	if len(m) != 1 || obj(m[0])["phase"] != "Ritirata" || obj(m[0])["count"].(float64) != 2 {
		t.Fatalf("avviso dell'editor: %v", m)
	}
	req.do("POST", proc+"/check", map[string]any{"definition": definition(true)}, http.StatusForbidden)

	// Anteprima: Ritirata passa alla nuova (su entrambe le versioni), Triage resta; la fase è segnalata.
	admin.do("PUT", proc+"/draft", map[string]any{"definition": definition(true), "notes": "Riprendi"}, http.StatusOK)
	pv := admin.do("POST", proc+"/publish/preview", map[string]any{}, http.StatusOK)
	if ch := list(pv["exits_changed"]); len(ch) != 1 || ch[0] != "Ritirata" {
		t.Fatalf("fasi con le uscite cambiate: %v", pv["exits_changed"])
	}
	plan := obj(pv["plan"])
	withdrawnF, triage := 0, false
	for _, g := range list(plan["groups"]) {
		g := obj(g)
		switch g["phase"] {
		case "Ritirata":
			if g["mode"] != engine.ModeAuto || g["target_phase"] != "Ritirata" {
				t.Fatalf("Ritirata v%v: %v", g["from_version"], g)
			}
			withdrawnF += int(g["count"].(float64))
		case "Triage":
			triage = true
			if g["mode"] != engine.ModeStay {
				t.Fatalf("Triage ha le stesse uscite, deve restare: %v", g)
			}
		}
	}
	if withdrawnF != 2 || !triage {
		t.Fatalf("ritirate nell'anteprima: %d (%v)", withdrawnF, plan["groups"])
	}

	// Pubblicazione con la regola dell'anteprima (come fa l'interfaccia): le ritirate passano e si riprendono.
	admin.do("POST", proc+"/publish", map[string]any{"notes": "Riprendi", "transition": plan["rule"]}, http.StatusOK)
	nv := int(pv["version"].(float64))
	if procVersion(a) != nv || procVersion(b) != nv || procVersion(c) == nv {
		t.Fatalf("dopo la pubblicazione: a=v%d b=v%d c=v%d (nuova v%d)", procVersion(a), procVersion(b), procVersion(c), nv)
	}
	req.do("POST", "/api/v1/elements/"+a+"/transitions", map[string]any{"to": "Bozza"}, http.StatusOK)
	if s := state(t, req, a); s != "Bozza" {
		t.Fatalf("ripresa: la richiesta è in %q", s)
	}
}
