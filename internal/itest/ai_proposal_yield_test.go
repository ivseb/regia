//go:build devtools

package itest

import (
	"math"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// Resa delle proposte: per funzione, proposte create, accettate, modificate, scartate,
// in attesa e non riuscite, con il tasso di accettazione e il costo per proposta accettata, dalle
// tabelle delle proposte e dal registro delle chiamate. Solo per chi vede il consumo.
func TestAIResa(t *testing.T) {
	e := newOndata2(t, "aires")
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta per la resa", "description": "Testo."}, http.StatusCreated)
	reqID := req["id"].(string)

	if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{}, func(tx pgx.Tx) error {
		var member string
		if err := tx.QueryRow(e.ctx, `select id::text from members order by created_at limit 1`).Scan(&member); err != nil {
			return err
		}
		ins := func(sql string, args ...any) error { _, err := tx.Exec(e.ctx, sql, args...); return err }
		// Assistente (feature vuota): 2 applicate, 1 rifiutata, 1 in attesa, 1 non riuscita, più una
		// di 40 giorni fa che conta solo nei 90 giorni. Bozze: 1 applicata.
		for _, st := range []string{"applied", "applied", "rejected", "pending", "failed"} {
			if err := ins(`insert into ai_proposals (tenant_id, member_id, tool, status) values (app_tenant(), $1, 'crea', $2)`, member, st); err != nil {
				return err
			}
		}
		if err := ins(`insert into ai_proposals (tenant_id, member_id, tool, status, created_at) values (app_tenant(), $1, 'crea', 'applied', now() - interval '40 days')`, member); err != nil {
			return err
		}
		if err := ins(`insert into ai_proposals (tenant_id, member_id, tool, status, feature) values (app_tenant(), $1, 'commenta', 'applied', 'bozze')`, member); err != nil {
			return err
		}
		// Questionari: accettata, modificata, scartata, in attesa; la superata non conta.
		for i, st := range []string{"accepted", "edited", "discarded", "proposed", "superseded"} {
			if err := ins(`insert into questionnaire_ai_proposals (tenant_id, review_id, question_key, confidence, status, created_by)
				values (app_tenant(), $1, $2, 'medium', $3, $4)`, reqID, "d"+string(rune('a'+i)), st, member); err != nil {
				return err
			}
		}
		// GRC: decisioni solo nel registro (2 accettate, 1 scartata) e una chiamata al modello.
		for _, o := range []string{"accepted_by_user", "accepted_by_user", "rejected_by_user"} {
			if err := ins(`insert into ai_calls (tenant_id, member_id, feature, provider, model, outcome) values (app_tenant(), $1, 'grc', 'regia', 'proposta:collega_evidenza', $2)`, member, o); err != nil {
				return err
			}
		}
		// Costi: assistente 0,30 $, questionari 0,10 $, grc 0,40 $, riassunti 0,05 $ (non propone).
		for f, c := range map[string]float64{"assistente": 0.30, "questionari": 0.10, "grc": 0.40, "riassunti": 0.05} {
			if err := ins(`insert into ai_calls (tenant_id, member_id, feature, provider, model, outcome, cost_usd) values (app_tenant(), $1, $2, 'fake', 'finto', 'ok', $3)`, member, f, c); err != nil {
				return err
			}
		}
		// La decisione dell'assistente nel registro non si conta due volte.
		return ins(`insert into ai_calls (tenant_id, member_id, feature, provider, model, outcome) values (app_tenant(), $1, 'assistente', 'regia', 'proposta:crea', 'accepted_by_user')`, member)
	}); err != nil {
		t.Fatal(err)
	}

	e.ed.do("GET", "/api/v1/ai/yield", nil, http.StatusForbidden)
	e.admin.do("GET", "/api/v1/ai/yield?days=7", nil, http.StatusUnprocessableEntity)

	byFeature := func(y map[string]any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, r := range e.list(y["features"]) {
			m := e.obj(r)
			out[m["feature"].(string)] = m
		}
		return out
	}
	near := func(v any, want float64) bool { f, ok := v.(float64); return ok && math.Abs(f-want) < 1e-6 }

	y := e.admin.do("GET", "/api/v1/ai/yield", nil, http.StatusOK)
	if y["days"] != float64(30) {
		t.Fatalf("periodo di default: %v", y["days"])
	}
	f := byFeature(y)
	a := f["assistente"]
	if a["created"] != float64(5) || a["accepted"] != float64(2) || a["discarded"] != float64(1) || a["pending"] != float64(1) || a["failed"] != float64(1) || a["edited"] != nil {
		t.Fatalf("assistente: %v", a)
	}
	if !near(a["acceptance_rate"], 2.0/3) || !near(a["cost_usd"], 0.30) || !near(a["cost_per_accepted"], 0.15) || a["calls"] != float64(1) {
		t.Fatalf("assistente, tasso e costo: %v", a)
	}
	if b := f["bozze"]; b["created"] != float64(1) || b["accepted"] != float64(1) || b["cost_per_accepted"] != float64(0) {
		t.Fatalf("bozze: %v", b)
	}
	q := f["questionari"]
	if q["created"] != float64(4) || q["accepted"] != float64(2) || q["edited"] != float64(1) || q["discarded"] != float64(1) || q["pending"] != float64(1) || !near(q["cost_per_accepted"], 0.05) {
		t.Fatalf("questionari: %v", q)
	}
	g := f["grc"]
	if g["created"] != float64(3) || g["accepted"] != float64(2) || g["discarded"] != float64(1) || g["pending"] != nil || !near(g["cost_per_accepted"], 0.20) || g["calls"] != float64(1) {
		t.Fatalf("grc: %v", g)
	}
	if r := f["riassunti"]; r == nil || r["proposes"] != false || !near(r["cost_usd"], 0.05) {
		t.Fatalf("riassunti: %v", r)
	}
	if c := f["classificazione"]; c == nil || c["created"] != float64(0) || c["acceptance_rate"] != nil {
		t.Fatalf("classificazione senza dati: %v", c)
	}
	tot := e.obj(y["total"])
	if tot["created"] != float64(13) || tot["accepted"] != float64(7) || !near(tot["cost_usd"], 0.85) {
		t.Fatalf("totale: %v", tot)
	}

	// Su 90 giorni entra anche la proposta di 40 giorni fa.
	y = e.admin.do("GET", "/api/v1/ai/yield?days=90", nil, http.StatusOK)
	if a := byFeature(y)["assistente"]; a["created"] != float64(6) || a["accepted"] != float64(3) {
		t.Fatalf("assistente su 90 giorni: %v", a)
	}
}
