//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// «Torna a questa versione» (docs/development/restore-version.md): un processo si riporta in bozza da
// una versione precedente e si pubblica come sempre; una politica «Chi approva» torna a una
// versione precedente con una versione nuova (lo storico resta intero); le impostazioni senza
// versioni si ripristinano dal registro con i valori di prima.

func seqOf(it any) int64 { return int64(asObj(it)["seq"].(float64)) }

// eventi: gli eventi di un'area per un'azione, dal più recente (config-audit dell'amministratore).
func eventi(t *testing.T, u *user, area, action string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, it := range asList(u.do("GET", "/api/v1/config-audit?area="+area+"&limit=50", nil, http.StatusOK)["items"]) {
		if asObj(it)["action"] == action {
			out = append(out, asObj(it))
		}
	}
	return out
}

func TestProcessVersionRollback(t *testing.T) {
	e := newRespEnv(t, viewers("uno", "nessuno"))
	adm, uno, nessuno := e.adm, e.as("uno"), e.as("nessuno")
	e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["uno"]})
	const p = "/api/v1/processes/demand_standard"

	// La versione in vigore all'inizio (a la «v1» del test: i moduli ne possono aver già pubblicate altre);
	// poi la b, con una fase descritta in modo diverso, e la c, uguale alla a.
	proc := adm.do("GET", p, nil, http.StatusOK)
	a := 0
	for _, v := range asList(proc["versions"]) {
		if asObj(v)["status"] == "published" {
			a = int(asObj(v)["number"].(float64))
		}
	}
	b, c := a+1, a+2
	va, vb, vc := fmt.Sprintf("/versions/%d", a), fmt.Sprintf("/versions/%d", b), fmt.Sprintf("/versions/%d", c)
	v1 := jsonString(adm.do("GET", p+va, nil, http.StatusOK))
	def := asObj(proc["current"])
	asObj(asList(def["phases"])[0])["description"] = "Descrizione della v2"
	adm.do("PUT", p+"/draft", map[string]any{"definition": def, "notes": "seconda"}, http.StatusOK)
	adm.do("POST", p+"/publish", map[string]any{"notes": "seconda"}, http.StatusOK)
	v2 := jsonString(adm.do("GET", p+vb, nil, http.StatusOK))
	if v1 == v2 {
		t.Fatal("la v2 deve essere diversa dalla v1")
	}

	// Chi non gestisce il processo non può: 403.
	ra, rb, rc := p+va+"/restore", p+vb+"/restore", p+vc+"/restore"
	nessuno.do("POST", ra, map[string]any{"replace": false}, http.StatusForbidden)
	// Una versione che non c'è: 404.
	adm.do("POST", p+"/versions/99/restore", map[string]any{"replace": false}, http.StatusNotFound)

	// Il responsabile del processo riporta la v1 in bozza: la bozza è uguale alla v1.
	d := uno.do("POST", ra, map[string]any{"replace": false}, http.StatusOK)
	if asObj(d["draft"]) == nil {
		t.Fatalf("manca la bozza: %v", d)
	}
	if got := jsonString(adm.do("GET", p+vc, nil, http.StatusOK)); got != v1 {
		t.Fatalf("la bozza non è uguale alla versione di origine:\n%s\n%s", got, v1)
	}
	var note string
	for _, v := range asList(d["versions"]) {
		if asObj(v)["status"] == "draft" {
			note, _ = asObj(v)["notes"].(string)
		}
	}
	if note != fmt.Sprintf("Riportata la versione %d", a) {
		t.Fatalf("nota della bozza: %q", note)
	}

	// Con una bozza aperta serve la conferma: senza, 422; la v3 stessa non si può riportare.
	adm.do("POST", rb, map[string]any{"replace": false}, http.StatusUnprocessableEntity)
	adm.do("POST", rc, map[string]any{"replace": true}, http.StatusUnprocessableEntity)
	// Con replace la sostituisce (ora la bozza è la b), poi si torna alla a.
	adm.do("POST", rb, map[string]any{"replace": true}, http.StatusOK)
	if got := jsonString(adm.do("GET", p+vc, nil, http.StatusOK)); got != v2 {
		t.Fatal("la bozza dovrebbe essere la versione b")
	}
	adm.do("POST", ra, map[string]any{"replace": true}, http.StatusOK)

	// Si pubblica la c, uguale alla a.
	adm.do("POST", p+"/publish", map[string]any{"notes": "come prima"}, http.StatusOK)
	if got := jsonString(adm.do("GET", p+vc, nil, http.StatusOK)); got != v1 {
		t.Fatalf("la versione pubblicata non è uguale a quella di origine")
	}
	cur := adm.do("GET", p, nil, http.StatusOK)
	if jsonString(cur["current"]) != v1 {
		t.Fatal("la versione in vigore dovrebbe essere uguale alla v1")
	}

	// Audit: la versione di origine.
	ev := eventi(t, adm, "processes", "process.version_restore")
	if len(ev) != 3 || asObj(ev[0]["payload"])["from_version"] != float64(a) {
		t.Fatalf("audit del ripristino: %v", ev)
	}
	saved := eventi(t, adm, "processes", "process.draft.save")
	if len(saved) == 0 || asObj(saved[0]["payload"])["restored_from_version"] != float64(a) {
		t.Fatalf("il salvataggio della bozza porta la versione di origine: %v", saved)
	}
}

func TestPolicyVersionRollback(t *testing.T) {
	e := newRespEnv(t, viewers("nessuno"))
	adm := e.adm
	const base = "/api/v1/approval-policies"
	var id string
	for _, it := range asList(adm.do("GET", base, nil, http.StatusOK)["items"]) {
		if asObj(it)["area"] == "budget" {
			id = asObj(it)["id"].(string)
		}
	}
	rules := func(limit int) map[string]any {
		return map[string]any{"outcomes": map[string]any{}, "rules": []any{
			map[string]any{"when": map[string]any{"amount_lte": limit}, "steps": []any{}},
			map[string]any{"when": map[string]any{}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"role": "sponsor"}}}}}}}
	}
	adm.do("GET", base+"/"+id, nil, http.StatusOK)
	adm.do("PUT", base+"/"+id, map[string]any{"version": 1, "rules": rules(1_000_000)}, http.StatusOK)
	adm.do("PUT", base+"/"+id, map[string]any{"version": 2, "rules": rules(2_000_000)}, http.StatusOK)

	// «Torna alla v1»: le regole si prendono dallo storico e si salvano con la versione corrente.
	var old any
	for _, it := range asList(adm.do("GET", base+"/"+id+"/history", nil, http.StatusOK)["items"]) {
		if asObj(it)["version"] == 1.0 {
			old = asObj(it)["rules"]
		}
	}
	if old == nil {
		t.Fatal("lo storico non ha la v1")
	}
	pv := adm.do("POST", base+"/"+id+"/preview", map[string]any{"rules": old}, http.StatusOK)
	if len(asList(pv["changes"])) == 0 {
		t.Fatalf("«Cosa cambia» vuoto: %v", pv)
	}
	out := adm.do("PUT", base+"/"+id, map[string]any{"version": 3, "rules": old, "restored_from_version": 1}, http.StatusOK)
	if out["version"] != 4.0 || jsonString(asObj(out["rules"])["rules"]) != jsonString(asObj(old)["rules"]) {
		t.Fatalf("versione nuova con le regole della v1: %v", out)
	}
	// Lo storico resta intero: v1, v2, v3 e la v4 in vigore.
	h := asList(adm.do("GET", base+"/"+id+"/history", nil, http.StatusOK)["items"])
	if len(h) != 4 {
		t.Fatalf("storico: %d versioni", len(h))
	}
	ev := eventi(t, adm, "approvals", "approval.policy.update")
	if len(ev) == 0 || asObj(ev[0]["payload"])["restored_from_version"] != 1.0 || asObj(ev[0]["payload"])["version"] != 4.0 {
		t.Fatalf("audit con la versione di origine: %v", ev)
	}
	// Chi non gestisce l'iter non salva.
	e.as("nessuno").do("PUT", base+"/"+id, map[string]any{"version": 4, "rules": old, "restored_from_version": 1}, http.StatusForbidden)
}

func TestRestoreValues(t *testing.T) {
	e := newRespEnv(t, viewers("nessuno", "dso:devsecops_admin", "rm:risk_manager"))
	adm, nessuno, dso, rm := e.adm, e.as("nessuno"), e.as("dso"), e.as("rm")
	restore := func(seq int64, dry bool) string {
		q := ""
		if dry {
			q = "?dry=1"
		}
		return fmt.Sprintf("/api/v1/config-audit/%d/restore%s", seq, q)
	}

	// --- SLA delle vulnerabilità: due modifiche, poi si torna ai valori di prima della seconda.
	cfg := asObj(adm.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"])
	days := func(pol map[string]any, sev, crit string) any {
		return asObj(asObj(pol["matrix"])[sev])[crit]
	}
	orig := days(cfg, "critical", "high")
	set := func(who *user, v float64) {
		cfg = asObj(adm.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"])
		asObj(asObj(cfg["matrix"])["critical"])["high"] = v
		who.do("PUT", "/api/v1/devsecops/vuln/config/policy", cfg, http.StatusOK)
	}
	set(adm, 5)
	set(dso, 9)
	ev := eventi(t, adm, "devsecops", "devsecops.vuln_policy")
	if len(ev) != 2 || ev[0]["restorable"] != true || asObj(ev[0]["payload"])["before"] == nil {
		t.Fatalf("eventi dell'SLA ripristinabili: %v", ev)
	}
	last, first := seqOf(ev[0]), seqOf(ev[1])
	// Anteprima: cambia un solo valore (9 → 5), nessuna modifica dopo.
	var pv map[string]any
	silent(t, adm, "anteprima del ripristino", func() {
		pv = adm.do("POST", restore(last, true), nil, http.StatusOK)
	})
	ch := asList(pv["changes"])
	if len(ch) != 1 || asObj(ch[0])["field"] != "matrix.critical.high" || asObj(ch[0])["from"] != "9" || asObj(ch[0])["to"] != "5" || pv["newer"] != 0.0 || pv["restored"] != false {
		t.Fatalf("anteprima: %v", pv)
	}
	// L'anteprima non scrive.
	if got := days(asObj(adm.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"]), "critical", "high"); got != 9.0 {
		t.Fatalf("l'anteprima ha scritto: %v", got)
	}
	// Permessi: chi non configura l'SLA non ripristina (403), nemmeno chi gestisce i rischi.
	nessuno.do("POST", restore(last, true), nil, http.StatusForbidden)
	rm.do("POST", restore(last, false), nil, http.StatusForbidden)
	// Il ripristino: i valori tornano quelli di prima, e l'audit lo lega all'evento.
	var done map[string]any
	announced(t, dso, "ripristino dei valori", func() {
		done = dso.do("POST", restore(last, false), nil, http.StatusOK)
	})
	if r := done; r["restored"] != true {
		t.Fatalf("ripristino: %v", r)
	}
	if got := days(asObj(adm.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"]), "critical", "high"); got != 5.0 {
		t.Fatalf("valore dopo il ripristino: %v", got)
	}
	ev = eventi(t, adm, "devsecops", "devsecops.vuln_policy")
	if len(ev) != 3 || asObj(ev[0]["payload"])["restored_from_seq"] != float64(last) {
		t.Fatalf("audit del ripristino con restored_from_seq: %v", ev[0])
	}
	// Di nuovo: ora è già così, niente da ripristinare (422).
	adm.do("POST", restore(last, false), nil, http.StatusUnprocessableEntity)
	// La prima modifica: dopo ce ne sono state altre due (la seconda e il ripristino).
	pv = adm.do("POST", restore(first, true), nil, http.StatusOK)
	if pv["newer"] != 2.0 {
		t.Fatalf("modifiche dopo la prima: %v", pv["newer"])
	}
	adm.do("POST", restore(first, false), nil, http.StatusOK)
	if got := days(asObj(adm.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"]), "critical", "high"); got != orig {
		t.Fatalf("tornato al valore iniziale %v, trovato %v", orig, got)
	}

	// --- Matrice dei rischi: la creazione non ha il «prima» (422), la modifica sì.
	mat := func(name string, appetite int) map[string]any {
		return map[string]any{"name": name, "appetite_score": appetite,
			"likelihood": []any{map[string]any{"value": 1, "name": "Bassa"}, map[string]any{"value": 2, "name": "Media"}, map[string]any{"value": 3, "name": "Alta"}},
			"impact":     []any{map[string]any{"value": 1, "name": "Basso"}, map[string]any{"value": 2, "name": "Medio"}, map[string]any{"value": 3, "name": "Alto"}},
			"bands": []any{map[string]any{"key": "basso", "name": "Basso", "min": 1, "max": 2, "tone": "ok"},
				map[string]any{"key": "medio", "name": "Medio", "min": 3, "max": 4, "tone": "neutral"},
				map[string]any{"key": "alto", "name": "Alto", "min": 5, "max": 9, "tone": "danger"}}}
	}
	adm.do("PUT", "/api/v1/risk-config/matrices/tre", mat("Matrice 3×3", 4), http.StatusOK)
	adm.do("PUT", "/api/v1/risk-config/matrices/tre", mat("Matrice tre per tre", 6), http.StatusOK)
	ev = eventi(t, adm, "risks", "risk_matrix.save")
	if len(ev) != 2 || ev[0]["restorable"] != true || ev[1]["restorable"] != false {
		t.Fatalf("eventi della matrice: %v", ev)
	}
	adm.do("POST", restore(seqOf(ev[1]), false), nil, http.StatusUnprocessableEntity) // creazione: nessun «prima»
	dso.do("POST", restore(seqOf(ev[0]), false), nil, http.StatusForbidden)           // devsecops.admin non gestisce i rischi
	// La matrice è sensibile (quattro occhi): il risk manager che non amministra prepara una
	// proposta, e i valori tornano quelli di prima solo quando l'amministratore la approva.
	prop := rm.do("POST", restore(seqOf(ev[0]), false), nil, http.StatusOK)
	if prop["proposed"] != true || prop["restored"] != false {
		t.Fatalf("ripristino sensibile come proposta: %v", prop)
	}
	name := func() any {
		for _, m := range asList(adm.do("GET", "/api/v1/risk-config", nil, http.StatusOK)["matrices"]) {
			if asObj(m)["key"] == "tre" {
				return asObj(m)["name"]
			}
		}
		return nil
	}
	if name() != "Matrice tre per tre" {
		t.Fatalf("la proposta non deve cambiare la matrice: %v", name())
	}
	adm.do("POST", "/api/v1/config-proposals/"+prop["proposal_id"].(string)+"/approve", nil, http.StatusOK)
	if name() != "Matrice 3×3" {
		t.Fatalf("nome della matrice dopo l'approvazione del ripristino: %v", name())
	}
	// L'amministratore ripristina direttamente (qui annulla l'ultima modifica, quella approvata):
	// l'audit del salvataggio lo lega all'evento.
	ev = eventi(t, adm, "risks", "risk_matrix.save")
	adm.do("POST", restore(seqOf(ev[0]), false), nil, http.StatusOK)
	ev = eventi(t, adm, "risks", "risk_matrix.save")
	if asObj(ev[0]["payload"])["restored_from_seq"] == nil {
		t.Fatalf("audit senza restored_from_seq: %v", ev[0])
	}

	// --- Impostazioni dei rischi.
	rs := func(days int) map[string]any {
		return map[string]any{"register_columns": []any{}, "contract_notice_days": days, "review_notice_days": 14, "notification_warning_hours": 4}
	}
	rm.do("PUT", "/api/v1/risk-config/settings", rs(60), http.StatusOK)
	rm.do("PUT", "/api/v1/risk-config/settings", rs(30), http.StatusOK)
	ev = eventi(t, adm, "risks", "risk_settings.update")
	rm.do("POST", restore(seqOf(ev[0]), false), nil, http.StatusOK)
	if got := adm.do("GET", "/api/v1/risk-config", nil, http.StatusOK); asObj(got["settings"])["contract_notice_days"] != 60.0 {
		t.Fatalf("impostazioni dopo il ripristino: %v", got["settings"])
	}

	// --- Un evento che non è un'impostazione ripristinabile: 422; uno che non c'è: 404.
	other := adm.do("GET", "/api/v1/config-audit?area=processes&limit=1", nil, http.StatusOK)
	if items := asList(other["items"]); len(items) > 0 {
		adm.do("POST", restore(seqOf(items[0]), true), nil, http.StatusUnprocessableEntity)
	}
	adm.do("POST", restore(99999999, true), nil, http.StatusNotFound)
	adm.do("POST", "/api/v1/config-audit/abc/restore", nil, http.StatusBadRequest)

	// --- Un'altra organizzazione non vede gli eventi di questa.
	e2 := newRespEnv(t, viewers("x"))
	if !strings.Contains(e2.slug, "resp-") {
		t.Fatal("ambiente")
	}
	e2.adm.do("POST", restore(first, true), nil, http.StatusNotFound)
}
