package itest

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

// Il gate di rilascio dove si lavora (verifica di usabilità R2, R3, R4, L28, L30): il pannello sul change, i link dei
// motivi che portano a schede che esistono, la versione da valutare presa dal rilascio pianificato o dall'ultimo
// deploy (e «indica la versione e il change» quando non si sa), la prova per versione e istante con l'override.
func TestGateDoveSiLavora(t *testing.T) {
	e := newAvantiEnv(t, "gatelav")
	ctx := context.Background()
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nVUO;Senza storia;bassa\n"}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/devsecops/gate/approvers", map[string]any{"approvers": []any{map[string]any{"member": e.ao.member}}}, http.StatusOK)

	// Un change con un rilascio pianificato per SIN e uno già in produzione per POL.
	chg := e.rm.do("POST", "/api/v1/changes", map[string]any{"title": "Nuovo calcolo della franchigia", "class": "Normale", "applications": []string{"SIN", "POL"}}, http.StatusCreated)
	number, chgKey := chg["number"].(string), chg["key"].(string)
	e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "4.1.0", "application": "SIN", "change": number, "environment": "prod", "planned_for": "2026-12-17"}, http.StatusCreated)
	e.release("prod", "7.0.0", number)

	panel := func(u *user, key string) map[string]any {
		return u.do("GET", "/api/v1/devsecops/elements/"+key+"/gate", nil, http.StatusOK)
	}
	cellOf := func(p map[string]any, app, version string) map[string]any {
		for _, c := range chgList(p["cells"]) {
			x := chgObj(c)
			if chgObj(x["application"])["code"] == app && (version == "" || x["version"] == version) {
				return x
			}
		}
		return nil
	}

	// R2: il change ha il suo pannello, con una cella per ogni versione collegata e ambiente.
	pc := panel(e.rm, chgKey)
	if chgObj(pc["subject"])["type"] != "change" {
		t.Fatalf("soggetto del pannello: %v", pc["subject"])
	}
	plan := cellOf(pc, "SIN", "4.1.0")
	dep := cellOf(pc, "POL", "7.0.0")
	if plan == nil || plan["source"] != "planned" || plan["change"] != number || plan["environment"] != "prod" || plan["outcome"] == nil {
		t.Fatalf("cella del rilascio pianificato sul change: %v", pc["cells"])
	}
	if dep == nil || dep["source"] != "deployed" {
		t.Fatalf("cella del rilascio già fatto sul change: %v", pc["cells"])
	}
	// Il change non è autorizzato: il gate blocca per quella versione, e il link non porta a una scheda che non c'è.
	if chgObj(plan["outcome"])["result"] != "fail" {
		t.Fatalf("change non autorizzato: %v", plan["outcome"])
	}

	// R4: autorizzato il change, la versione già in produzione passa, con il change dell'ultimo deploy.
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, number)
		if err != nil || ca == nil {
			t.Fatalf("change: %+v %v", ca, err)
		}
		return devsecops.SetChangeAuthorized(ctx, tx, engine.Actor{MemberID: e.admin.member}, ca.ID, devsecops.ChangeViaResponsabile, "")
	})
	pol := cellOf(panel(e.rm, "POL"), "POL", "7.0.0")
	if pol == nil || pol["source"] != "deployed" || pol["change"] != number || pol["needs_input"] == true {
		t.Fatalf("applicazione con un deploy: %v", pol)
	}
	if o := chgObj(pol["outcome"]); o["result"] != "pass" || !strings.Contains(jsonString(o["reasons"]), number+" è autorizzato") {
		t.Fatalf("la 7.0.0 in produzione col change autorizzato non passa: %v", pol["outcome"])
	}
	// L28: della versione già installata vale la decisione presa prima di installarla, non una domanda fatta dopo; sulla
	// decisione passata non si chiede l'override e la scheda dell'applicazione non dice «bloccato».
	if _, err := e.d.Owner.Exec(ctx, `insert into gate_decisions (tenant_id, application_element_id, environment, version, outcome, raw_outcome, mode, overridden, digest, created_at)
		select d.tenant_id, d.application_element_id, 'prod', '7.0.0', x.o, 'fail', 'block', x.o = 'pass', 'prova', d.started_at + x.dopo
		from deployments d, (values ('pass', interval '-1 hour'), ('fail', interval '1 hour')) x(o, dopo)
		where d.tenant_id = $1 and d.version = '7.0.0'`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	pp := panel(e.admin, "POL")
	if c := cellOf(pp, "POL", "7.0.0"); c == nil || c["installed"] != true || chgObj(c["recorded"])["outcome"] != "pass" {
		t.Fatalf("decisione registrata della versione installata: %v", c)
	}
	viste := 0
	for _, d := range chgList(pp["decisions"]) {
		if x := chgObj(d); x["version"] == "7.0.0" {
			if viste++; x["can_override"] == true || x["override_by"] != nil {
				t.Fatalf("override offerto su una versione già installata: %v", x)
			}
			// La domanda fatta un'ora dopo l'installazione si riconosce: in cima resta la risposta data prima.
			if (x["result"] == "fail") != (x["after_install"] == true) {
				t.Fatalf("risposta data dopo l'installazione: %v", x)
			}
		}
	}
	if viste != 2 {
		t.Fatalf("decisioni della 7.0.0: %d", viste)
	}

	// R3: i link dei motivi portano a schede che esistono per quel tipo di elemento.
	e.checkGateLinks(panel(e.rm, chgKey), panel(e.rm, "POL"), panel(e.rm, "SIN"))

	// R4: senza rilascio pianificato, deploy né domande della pipeline il pannello non risponde «bloccato»: chiede.
	vuo := cellOf(panel(e.rm, "VUO"), "VUO", "")
	if vuo == nil || vuo["needs_input"] != true || vuo["outcome"] != nil || vuo["source"] != "none" {
		t.Fatalf("applicazione senza storia: %v", vuo)
	}

	// La simulazione: stessa versione, senza dire il change, vale quello dell'ultimo deploy; e l'istante si può scegliere.
	at := "2026-12-17T21:30:00+01:00"
	o := e.rm.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "POL", "environment": "prod", "version": "7.0.0", "at": at}, http.StatusOK)
	if o["result"] != "pass" || !strings.HasPrefix(o["checked_at"].(string), "2026-12-17T20:30:00") {
		t.Fatalf("prova per istante e versione: %v %v", o["result"], o["checked_at"])
	}
	e.rm.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "POL", "environment": "prod", "at": "giovedì sera"}, http.StatusUnprocessableEntity)

	// Un secondo rilascio per SIN, più vicino e con un change non autorizzato: è quello che il pannello valuta e che blocca.
	chg2 := e.rm.do("POST", "/api/v1/changes", map[string]any{"title": "Correzione urgente", "class": "Normale", "applications": []string{"SIN"}}, http.StatusCreated)
	e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "5.0.0", "application": "SIN", "change": chg2["number"], "environment": "prod", "planned_for": "2026-12-10"}, http.StatusCreated)

	t.Run("stessa applicazione, versione e ambiente, change con esiti opposti", func(t *testing.T) {
		checks := []devsecops.ReleaseGateItem{
			{CheckID: "approvato", Application: "SIN", Version: "4.1.0", Environment: "prod", Change: number},
			{CheckID: "in-attesa", Application: "SIN", Version: "4.1.0", Environment: "prod", Change: chg2["number"].(string)},
		}
		got := chgList(e.rm.do("POST", "/api/v1/devsecops/gate/release", map[string]any{"items": checks}, http.StatusOK)["items"])
		if len(got) != 2 || chgObj(got[0])["check_id"] != "approvato" || chgObj(got[0])["result"] != "pass" || chgObj(got[0])["blocked"] != false ||
			chgObj(got[1])["check_id"] != "in-attesa" || chgObj(got[1])["result"] != "fail" || chgObj(got[1])["blocked"] != true {
			t.Fatalf("gate distinti per change: %v", got)
		}
	})

	// L28: l'override si chiede anche dalla prova. Chi non può scrivere non lascia nemmeno la decisione.
	prova := map[string]any{"application": "SIN", "environment": "prod", "version": "9.9.9"}
	e.reader.do("POST", "/api/v1/devsecops/gate/overrides", map[string]any{"prova": prova, "reason": "Provo"}, http.StatusForbidden)
	var before int
	if err := e.d.Owner.QueryRow(ctx, "select count(*) from gate_decisions where tenant_id = $1 and version = '9.9.9'", e.ten.TenantID).Scan(&before); err != nil || before != 0 {
		t.Fatalf("decisioni del lettore: %d %v", before, err)
	}
	// La cella dice al lettore a chi chiederlo, a chi può il pulsante.
	if c := cellOf(panel(e.reader, "SIN"), "SIN", "5.0.0"); c == nil || c["can_override"] == true || c["override_by"] == nil {
		t.Fatalf("il lettore non chiede l'override ma deve sapere a chi: %v", c)
	}
	if c := cellOf(panel(e.admin, "SIN"), "SIN", "5.0.0"); c == nil || c["can_override"] != true {
		t.Fatalf("chi può scrivere chiede l'override dalla cella: %v", c)
	}
	ov := e.admin.do("POST", "/api/v1/devsecops/gate/overrides", map[string]any{"prova": prova, "reason": "Correzione urgente concordata"}, http.StatusCreated)
	if ov["status"] != "pending" || ov["version"] != "9.9.9" || ov["environment"] != "prod" {
		t.Fatalf("override dalla prova: %v", ov)
	}
	var dec int
	if err := e.d.Owner.QueryRow(ctx, "select count(*) from gate_decisions where tenant_id = $1 and version = '9.9.9' and raw_outcome = 'fail'", e.ten.TenantID).Scan(&dec); err != nil || dec != 1 {
		t.Fatalf("decisione registrata dalla prova: %d %v", dec, err)
	}
	// Ora ce n'è uno in attesa: la cella lo dice invece di offrire un secondo.
	if c := cellOf(panel(e.admin, "SIN"), "SIN", "5.0.0"); c == nil || c["override_pending"] != true || c["can_override"] == true {
		t.Fatalf("override già in attesa: %v", c)
	}

	// L30: le decisioni si filtrano per change, per la pagina del change.
	l := e.rm.do("GET", "/api/v1/devsecops/gate/decisions?change="+url.QueryEscape(number), nil, http.StatusOK)
	for _, d := range chgList(l["items"]) {
		if chgObj(d)["change"] != number {
			t.Fatalf("decisione di un altro change: %v", d)
		}
	}
}

func str(v any) string { s, _ := v.(string); return s }

// checkGateLinks: ogni link dei motivi (e delle celle) chiede, di un elemento, una scheda che per quel tipo esiste
// (devsecops.GateLinkTabs, uguale a tabsFor di ElementPage.tsx).
func (e *avantiEnv) checkGateLinks(panels ...map[string]any) {
	e.t.Helper()
	seen := map[string]bool{}
	check := func(raw string) {
		if raw == "" {
			return
		}
		u, err := url.Parse(raw)
		if err != nil || !strings.HasPrefix(u.Path, "/e/") || seen[raw] {
			return
		}
		seen[raw] = true
		tab := u.Query().Get("scheda")
		if tab == "" {
			return
		}
		key := strings.TrimPrefix(u.Path, "/e/")
		typeKey, _ := chgObj(e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"])["type"].(string)
		if !slices.Contains(devsecops.GateLinkTabs[typeKey], tab) {
			e.t.Errorf("il link %s chiede la scheda «%s», che un elemento di tipo %s non ha", raw, tab, typeKey)
		}
	}
	for _, p := range panels {
		for _, c := range chgList(p["cells"]) {
			o := chgObj(chgObj(c)["outcome"])
			check(str(o["url"]))
			for _, r := range chgList(o["reasons"]) {
				check(str(chgObj(r)["url"]))
			}
		}
	}
}
