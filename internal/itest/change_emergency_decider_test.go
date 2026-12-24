//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	setuphttp "regia/internal/api/setup"
)

// Con qualunque modello, e anche senza, un change d'emergenza trova chi decide: il CAB ristretto se c'è, altrimenti il
// CAB, altrimenti il responsabile dell'applicazione. «Chi approva» mostra lo stesso nome e si può salvare.
func TestEmergencyChangeAlwaysFindsADecider(t *testing.T) {
	expected := map[string]struct{ kind, name string }{
		"":                     {"", "Responsabile dell'applicazione"},
		"bank_insurance":       {"cab", "Comitato modifiche (CAB)"},
		setuphttp.LeanModelKey: {"", "Responsabile dell'applicazione"},
		"regulated_sdlc":       {"cab_emergency", "CAB ristretto per le emergenze"},
	}
	for _, m := range setuphttp.SetupCatalogItem {
		// Il modello per una persona sola non aggiunge regole né comitati: vale il caso senza modello.
		if _, known := expected[m.Key]; m.Available && !m.Persona && !known {
			expected[m.Key] = expected[""]
		}
	}
	for model, want := range expected {
		t.Run("model="+model, func(t *testing.T) {
			e := newChangeEnv(t, "emer"+strings.ReplaceAll(model, "_", ""), setuphttp.BaseProvisioners())
			if model != "" {
				e.inTxFn(func(tx pgx.Tx) error {
					_, err := api.ApplyModel(context.Background(), tx, e.admin.member, model)
					return err
				})
			}
			e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"devsecops": true, "architecture": true}}, http.StatusOK)
			assertEmergencyDecider(t, e, want.kind, want.name)
		})
	}
}

func assertEmergencyDecider(t *testing.T, e *changeEnv, wantKind, wantName string) {
	t.Helper()
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\n"}, http.StatusOK)
	c := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Correzione urgente", "class": "Emergenza", "applications": []string{"POL"},
		"fields":       map[string]any{"tipo_intervento": "Correttivo", "strategia_rollback": "Si ripristina la versione precedente."},
		"window_start": "2026-12-16T22:00:00+01:00", "window_end": "2026-12-17T02:00:00+01:00"}, http.StatusCreated)
	key := c["key"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+e.eid(key)+"/stakeholders/application_owner", map[string]any{"member_id": e.ao.member, "replace": true}, http.StatusOK)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "In autorizzazione"}, http.StatusOK)
	var kind, role string
	e.inTxFn(func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select coalesce(b.kind, ''), coalesce(st.approver_role_key, '') from approval_steps st
			join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id join elements el on el.id = rq.element_id
			left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id where el.ref = $1`, key).Scan(&kind, &role)
	})
	if kind != wantKind || (kind == "") != (role == "application_owner") {
		t.Fatalf("decide l'organo %q o il ruolo %q, atteso l'organo %q", kind, role, wantKind)
	}
	for _, it := range e.admin.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"].([]any) {
		p := chgObj(it)
		if p["type_key"] != "change" && p["stage"] != "In autorizzazione" {
			continue
		}
		url := "/api/v1/approval-policies/" + p["id"].(string)
		det := e.admin.do("GET", url, nil, http.StatusOK)
		all := chgList(chgObj(det["rules"])["rules"])
		first := chgObj(chgList(chgObj(chgList(chgObj(all[0])["steps"])[0])["approvers"])[0])
		name := chgObj(det["names"])["role:application_owner"]
		if body, ok := first["body"].(string); ok {
			name = chgObj(det["names"])["body:"+body]
		}
		if name != wantName {
			t.Fatalf("«Chi approva» mostra %v per le emergenze, decide %q", name, wantName)
		}
		// La regola delle emergenze non impedisce di salvare le altre.
		if len(all) > 1 {
			chgObj(det["rules"])["rules"] = []any{all[0], all[len(all)-1]}
		}
		e.admin.do("POST", url+"/preview", map[string]any{"rules": det["rules"]}, http.StatusOK)
		return
	}
	t.Fatal("manca la politica di autorizzazione del change")
}
