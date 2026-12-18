//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Decisione d'ufficio: chi amministra l'organizzazione decide un passo di approvazione anche se non è
// tra chi lo decide e anche su una richiesta che ha fatto lui; la scheda glielo dice (by_admin) e
// l'audit lo segna. Per gli altri la separazione dei passi resta com'era.
func TestDecisioneDUfficio(t *testing.T) {
	e := newDafareEnv(t)
	d := needDB(t)
	u := e.users
	dm, admin := u["dm1"], u["admin"]
	ctx := context.Background()
	rules, _ := json.Marshal([]any{map[string]any{"when": map[string]any{}, "steps": []any{
		map[string]any{"approvers": []any{map[string]any{"member": dm.member}}},
	}}})
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_policies set rules = jsonb_set(rules, '{rules}', $1::jsonb) where stage = 'Approvazione'`, string(rules))
		return err
	})
	step := func(who *user, id string) map[string]any {
		return who.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)
	}
	decideWith := func(who *user, s map[string]any, comment string, want int) map[string]any {
		return who.do("POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": comment}, want)
	}
	decide := func(who *user, s map[string]any, want int) {
		decideWith(who, s, "urgenza: chi decide è assente", want)
	}
	open := func(who *user) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range who.do("GET", "/api/v1/approvals/open", nil, http.StatusOK)["items"].([]any) {
			m := x.(map[string]any)
			out[m["element_id"].(string)] = m
		}
		return out
	}
	byAdmin := func(stepID string) string {
		var v string
		if err := d.Owner.QueryRow(ctx, `select coalesce(payload->>'by_admin', '') from audit_log
			where tenant_id = $1 and action = 'approval.decision' and entity_id = $2`, e.ten.TenantID, stepID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Ha chiesto il demand manager, che è anche l'unico a decidere: lui resta escluso, l'amministratore
	// (che non è tra chi decide) decide d'ufficio.
	id := e.toPrioritization("Archivio del laboratorio")
	budgetApprovato(t, id)
	e.move("dm1", id, "Approvazione", "")
	if s := step(dm, id); s["can_decide"] == true || s["not_you"] != "requested" || s["by_admin"] == true {
		t.Fatalf("chi ha chiesto e non amministra non decide: %v", s)
	}
	decide(dm, step(dm, id), http.StatusForbidden)
	s := step(admin, id)
	if s["can_decide"] != true || s["by_admin"] != true || s["not_you"] != nil {
		t.Fatalf("l'amministratore decide d'ufficio: %v", s)
	}
	// Approvazioni ferme: l'unica persona del passo è chi ha chiesto, quindi nessuno può decidere.
	// La vede chi amministra l'iter; chi non amministra nulla riceve un elenco vuoto.
	if it := open(admin)[id]; it == nil || it["why"] != "nobody" || it["deciders"] != float64(0) || it["waiting"] == "" {
		t.Fatalf("approvazione ferma senza nessuno che decida: %v", it)
	}
	if got := open(u["req"]); len(got) != 0 {
		t.Fatalf("chi non amministra non vede le approvazioni aperte: %v", got)
	}
	// Senza motivazione la decisione d'ufficio si rifiuta.
	if r := decideWith(admin, s, "  ", http.StatusUnprocessableEntity); !strings.Contains(fmt.Sprint(r), "validation.by_admin_reason") {
		t.Fatalf("serve la motivazione: %v", r)
	}
	decide(admin, s, http.StatusNoContent)
	// Chi avrebbe deciso il passo riceve l'avviso con la motivazione.
	var avvisi int
	if err := d.Owner.QueryRow(ctx, `select count(*) from notifications where tenant_id = $1 and member_id = $2 and kind = 'approval'
		and payload->>'event' = 'by_admin_approved' and payload->>'reason' <> ''`, e.ten.TenantID, dm.member).Scan(&avvisi); err != nil || avvisi != 1 {
		t.Fatalf("avviso a chi avrebbe deciso: %d (%v)", avvisi, err)
	}
	if it := open(admin)[id]; it != nil {
		t.Fatalf("decisa: non è più tra le aperte: %v", it)
	}
	if got := byAdmin(s["id"].(string)); got != "true" {
		t.Fatalf("audit della decisione d'ufficio: by_admin = %q", got)
	}

	// Ha chiesto l'amministratore stesso: decide comunque.
	id2 := e.toPrioritization("Sala prove")
	budgetApprovato(t, id2)
	e.move("admin", id2, "Approvazione", "")
	s = step(admin, id2)
	if s["can_decide"] != true || s["by_admin"] != true {
		t.Fatalf("l'amministratore decide anche la richiesta che ha fatto lui: %v", s)
	}
	decide(admin, s, http.StatusNoContent)

	// Chi è tra chi decide e non ha chiesto decide normalmente: niente «d'ufficio» nell'audit.
	id3 := e.toPrioritization("Magazzino")
	budgetApprovato(t, id3)
	e.move("admin", id3, "Approvazione", "")
	if it := open(admin)[id3]; it == nil || it["why"] != "waiting" || it["deciders"] != float64(1) {
		t.Fatalf("approvazione in attesa con una persona che decide: %v", it)
	}
	s = step(dm, id3)
	if s["can_decide"] != true || s["by_admin"] == true {
		t.Fatalf("il passo è del demand manager: %v", s)
	}
	decide(dm, s, http.StatusNoContent)
	if got := byAdmin(s["id"].(string)); got != "" {
		t.Fatalf("decisione ordinaria: by_admin = %q", got)
	}
}
