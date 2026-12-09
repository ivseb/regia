package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/tenant"
)

// Ondata 3, agente B, secondo tempo: i modelli di change standard con change veri (POST /api/v1/changes), il
// CAB ristretto per le emergenze, la politica di autorizzazione instradata e i punti automatici del CAB.
func TestChangeModelloStandardECAB(t *testing.T) {
	e := newChangeEnv(t, "cmod", []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision, changemodel.Provision})
	ctx := context.Background()
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\n"}, http.StatusOK)
	meeting := func(body string, days int) string {
		at := time.Now().Add(time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339)
		return e.admin.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": body, "scheduled_at": at}, http.StatusCreated)["id"].(string)
	}
	hold := func(mid string) {
		e.admin.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "held"}, http.StatusOK)
		e.admin.do("PUT", "/api/v1/governance/meetings/"+mid+"/attendance", map[string]any{"attendance": []any{map[string]any{"member_id": e.ao.member, "present": true}}}, http.StatusOK)
	}
	mkBody := func(name, kind string) string {
		return e.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": name, "kind": kind, "chair_id": e.ao.member, "quorum": 1, "auto_agenda": true, "sample_size": 1,
			"members": []any{map[string]any{"member_id": e.ops.member, "voting": false}}}, http.StatusCreated)["id"].(string)
	}
	cab, ristretto := mkBody("CAB", "cab"), mkBody("CAB ristretto", "cab_emergency")

	// Il modello: approvato dal CAB in seduta.
	m := e.admin.do("POST", "/api/v1/change-models", map[string]any{"title": "Correttivi", "condition": "tipo_intervento: Correttivo -applicazione.criticita: critical -cve_bloccanti_aperte: >0"}, http.StatusCreated)
	mkey := m["key"].(string)
	e.admin.do("POST", "/api/v1/elements/"+m["id"].(string)+"/transitions", map[string]any{"to": "In approvazione"}, http.StatusOK)
	m1 := meeting(cab, -3)
	hold(m1)
	e.ao.do("POST", "/api/v1/governance/meetings/"+m1+"/items/"+mkey+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)

	newChange := func(class, tipo string, extra map[string]any) string {
		f := map[string]any{"tipo_intervento": tipo, "strategia_rollback": "Si ripristina la versione precedente."}
		if class == "Standard" {
			f["modello_standard"] = mkey
		}
		for k, v := range extra {
			f[k] = v
		}
		c := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Change " + tipo + " " + class, "class": class, "applications": []string{"POL"}, "fields": f,
			"window_start": "2026-12-16T22:00:00+01:00", "window_end": "2026-12-17T02:00:00+01:00"}, http.StatusCreated)
		return c["key"].(string)
	}
	// Un correttivo standard si autorizza da solo, con il modello come riferimento.
	k1 := newChange("Standard", "Correttivo", nil)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(k1)+"/transitions", map[string]any{"to": "Autorizzato"}, http.StatusOK)
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, k1)
		if err != nil || ca.Via != devsecops.ChangeViaStandard || ca.Ref != mkey {
			t.Fatalf("autorizzazione dal modello: %+v %v", ca, err)
		}
		return nil
	})
	// Un evolutivo non rispetta la condizione: il passaggio è bloccato e il fatto dice perché.
	k2 := newChange("Standard", "Evolutivo minore", nil)
	r := e.admin.doRaw("POST", "/api/v1/elements/"+e.eid(k2)+"/transitions", map[string]any{"to": "Autorizzato"})
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("evolutivo con il modello: %d %s", r.status, r.body)
	}
	e.inTxFn(func(tx pgx.Tx) error {
		ok, why, err := changemodel.Check(ctx, tx, mkey, map[string]any{"tipo_intervento": "Evolutivo minore"}, time.Time{})
		if err != nil || ok || !strings.Contains(why, "non rispetta la condizione") {
			t.Fatalf("check evolutivo: %v %q %v", ok, why, err)
		}
		return nil
	})
	// Una CVE grave aperta sull'applicazione toglie il diritto al modello.
	k3 := newChange("Standard", "Correttivo", nil)
	e.inTxFn(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into findings (tenant_id, fingerprint, source, severity, application_element_id, status)
			select app_tenant(), 'fp-1', 'test', 'critical', a.element_id, 'open' from ext_application a where a.code = 'POL'`)
		return err
	})
	r = e.admin.doRaw("POST", "/api/v1/elements/"+e.eid(k3)+"/transitions", map[string]any{"to": "Autorizzato"})
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("con una CVE grave aperta: %d %s", r.status, r.body)
	}
	e.inTxFn(func(tx pgx.Tx) error { _, err := tx.Exec(ctx, `update findings set status = 'fixed'`); return err })
	e.admin.do("POST", "/api/v1/elements/"+e.eid(k3)+"/transitions", map[string]any{"to": "Autorizzato"}, http.StatusOK)

	// I due correttivi arrivano in produzione.
	e.release("production", "1.0.0", k1)
	e.release("production", "1.0.1", k3)

	// Emergenza: la politica la instrada al CAB ristretto, che la autorizza in seduta.
	mr := meeting(ristretto, 1)
	ke := newChange("Emergenza", "Correttivo", nil)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(ke)+"/transitions", map[string]any{"to": "In autorizzazione"}, http.StatusOK)
	hold(mr)
	if it := items(e.admin.do("GET", "/api/v1/governance/meetings/"+mr, nil, http.StatusOK))[ke]; it == nil || it["type"] != "change" {
		t.Fatalf("l'emergenza è all'ordine del giorno del CAB ristretto: %v", it)
	}
	e.ao.do("POST", "/api/v1/governance/meetings/"+mr+"/items/"+ke+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	if got := e.element(ke)["state"]; got != "Autorizzato" {
		t.Fatalf("emergenza autorizzata: %v", got)
	}
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, ke)
		if err != nil || ca.Via != devsecops.ChangeViaCABRistretto {
			t.Fatalf("via dell'emergenza: %+v %v", ca, err)
		}
		return nil
	})
	// Un rischio alto va al CAB (non al responsabile).
	kh := newChange("Normale", "Evolutivo minore", map[string]any{"impatto_change": "Alto", "esposizione_change": "Alto"})
	e.admin.do("POST", "/api/v1/elements/"+e.eid(kh)+"/transitions", map[string]any{"to": "In autorizzazione"}, http.StatusOK)
	var bodyKind string
	e.inTxFn(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select b.kind from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
			join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id join elements el on el.id = rq.element_id where el.ref = $1`, kh).Scan(&bodyKind)
	})
	if bodyKind != "cab" {
		t.Fatalf("rischio alto: organo %q", bodyKind)
	}

	// Alla convocazione del CAB: un correttivo a campione, l'altro per informazione, l'emergenza da rivedere.
	m2 := meeting(cab, 10)
	cv := e.admin.do("POST", "/api/v1/governance/meetings/"+m2+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	its := items(cv)
	purposes := map[string]string{}
	for k, it := range its {
		purposes[k], _ = it["purpose"].(string)
	}
	if purposes[ke] != "revisione_a_posteriori" || (purposes[k1] == purposes[k3]) || !((purposes[k1] == "campione" && purposes[k3] == "informazione") || (purposes[k1] == "informazione" && purposes[k3] == "campione")) {
		t.Fatalf("punti del CAB: %v", purposes)
	}
	if purposes[kh] != "decisione" {
		t.Fatalf("il rischio alto aspetta la decisione del CAB: %v", purposes)
	}
	// La revisione a posteriori si decide: confermata. Il fatto del change lo dice.
	hold(m2)
	e.ao.do("POST", "/api/v1/governance/meetings/"+m2+"/items/"+ke+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	e.inTxFn(func(tx pgx.Tx) error {
		ok, _, err := changemodel.Check(ctx, tx, mkey, map[string]any{"tipo_intervento": "Correttivo"}, time.Time{})
		if err != nil || !ok {
			t.Fatalf("modello ancora valido: %v %v", ok, err)
		}
		days, from, to, tz, has, err := changemodel.Window(ctx, tx, mkey)
		if err != nil || has || days != nil || from != "" || to != "" || tz != "" {
			t.Fatalf("finestra senza finestra: %v %s %s %s %v %v", days, from, to, tz, has, err)
		}
		return nil
	})
	// Una seduta successiva non riporta l'emergenza già rivista.
	m3 := meeting(cab, 20)
	cv = e.admin.do("POST", "/api/v1/governance/meetings/"+m3+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	if it := items(cv)[ke]; it != nil {
		t.Fatalf("emergenza già rivista: %v", it)
	}
}

// La finestra del modello vale per un change standard senza finestra propria: il gate lo lascia passare dentro
// e lo ferma fuori (il collegamento è devsecops.ModelWindow, impostato dal modulo dei modelli).
func TestChangeModelloFinestraNelGate(t *testing.T) {
	e := newChgEnv(t, "cmwin")
	admin := e.admin
	m := admin.do("POST", "/api/v1/change-models", map[string]any{"title": "Giovedì sera", "condition": "tipo_intervento: Correttivo"}, http.StatusCreated)
	mkey := m["key"].(string)
	admin.do("PATCH", "/api/v1/change-models/"+mkey, map[string]any{"window": map[string]any{"days": []int{4}, "from": "20:00", "to": "23:00", "timezone": "Europe/Rome"}}, http.StatusOK)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "window", "enabled": true, "level": "block", "params": map[string]any{"days": []int{1, 2, 3, 4, 5}, "from": "08:00", "to": "18:00",
			"timezone": "Europe/Rome", "blackouts": []any{}, "use_change_window": true}}}}, http.StatusOK)
	e.setChange("CHG-W-3", "Standard", "", "", mkey, true)
	ask := func() (string, string) {
		g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"format": "regia.devsecops/v1", "application": "POL",
			"environment": "prod", "version": "7.4.0", "change": "CHG-W-3"}, http.StatusOK)
		for _, r := range cList(g["reasons"]) {
			if cObj(r)["kind"] == "window" {
				return cObj(r)["status"].(string), cObj(r)["message"].(string)
			}
		}
		t.Fatalf("manca il motivo della finestra: %v", g)
		return "", ""
	}
	e.setClock(2026, 12, 10, 21, 0) // giovedì sera: dentro la finestra del modello, fuori dalle ore standard
	if st, msg := ask(); st != "pass" || !strings.Contains(msg, "Dentro la finestra del modello standard "+mkey) {
		t.Fatalf("dentro la finestra del modello: %s %q", st, msg)
	}
	e.setClock(2026, 12, 9, 10, 0) // mercoledì mattina: ore standard, ma il modello vale solo il giovedì sera
	if st, msg := ask(); st != "fail" || !strings.Contains(msg, "Fuori dalla finestra del modello standard "+mkey) {
		t.Fatalf("fuori dalla finestra del modello: %s %q", st, msg)
	}
}
