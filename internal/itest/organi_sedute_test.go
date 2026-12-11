package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Organi e sedute (verifica di usabilità, giro 10/12): consegne con i ruoli negli organi (K18), «Cambia giorno o ora»
// su una serie di finestre (K20), avviso sulle feste (K22), «Riunisci questi organi» (A3), «Dove interviene» (A9).

func TestOrganiConsegneConIRuoliNegliOrgani(t *testing.T) {
	a := newComitatiEnv(t, "orgcons")
	h := "/api/v1/admin/members/" + a.chair + "/handover"
	var body []map[string]any
	for _, it := range a.list(a.admin.do("GET", h, nil, http.StatusOK)["items"]) {
		if m := a.obj(it); m["kind"] == "body" {
			body = append(body, m)
		}
	}
	if len(body) == 0 || body[0]["id"] != a.bodyID || body[0]["key"] != "chair" {
		t.Fatalf("il presidente deve comparire tra le consegne: %v", body)
	}
	res := a.admin.do("POST", h, map[string]any{"to": a.mem.member, "kinds": []string{"body"}}, http.StatusOK)
	if moved := a.obj(res["moved"]); moved["body"] == nil || moved["body"].(float64) < 1 {
		t.Fatalf("ruoli negli organi passati: %v", res)
	}
	var chair string
	for _, b := range a.list(a.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"]) {
		if a.obj(b)["id"] == a.bodyID {
			chair, _ = a.obj(b)["chair_id"].(string)
		}
	}
	if chair != a.mem.member {
		t.Fatalf("il presidente è ancora %s, doveva passare a %s", chair, a.mem.member)
	}
	// Chi aveva il ruolo non ha più voci negli organi.
	for _, it := range a.list(a.admin.do("GET", h, nil, http.StatusOK)["items"]) {
		if a.obj(it)["kind"] == "body" {
			t.Fatalf("restano ruoli negli organi: %v", it)
		}
	}
}

func TestOrganiSpostaSerieDiFinestre(t *testing.T) {
	a := newAgendaEnv(t, "orgsposta")
	ids := a.publish() // martedì 5, 12, 19 gennaio 2027, alle 10
	_, key := a.request("Prova spostamento")
	a.dm.do("POST", "/api/v1/governance/meetings/"+ids[0]+"/bookings", map[string]any{"element": key}, http.StatusCreated)
	move := "/api/v1/governance/slots/move"
	// Chi non gestisce l'organo non sposta.
	a.dm.do("POST", move, map[string]any{"meetings": ids, "weekday": 4}, http.StatusForbidden)
	// Senza niente da cambiare: 422.
	a.seg.do("POST", move, map[string]any{"meetings": ids}, http.StatusUnprocessableEntity)
	// Anteprima: non cambia niente, dice cosa si sposta.
	var pv map[string]any
	silent(t, a.seg, "anteprima dello spostamento", func() {
		pv = a.seg.do("POST", move, map[string]any{"meetings": ids, "weekday": 4, "preview": true}, http.StatusOK)
	})
	if len(a.list(pv["moves"])) != 3 || pv["bookings"] != float64(1) || pv["notified"].(float64) < 1 {
		t.Fatalf("anteprima: %v", pv)
	}
	if n := a.events("window_moved"); n != 0 {
		t.Fatalf("l'anteprima non avvisa nessuno: %d", n)
	}
	// Chi gestisce vede chi ha prenotato.
	var sawBooker bool
	for _, s := range a.list(a.seg.do("GET", "/api/v1/governance/bodies/"+a.bodyID+"/slots", nil, http.StatusOK)["items"]) {
		if bs := a.list(a.obj(s)["bookers"]); len(bs) == 1 && a.obj(bs[0])["key"] == key {
			sawBooker = true
		}
	}
	if !sawBooker {
		t.Fatal("la finestra prenotata deve dire chi ha prenotato")
	}
	// Spostare: il martedì diventa giovedì (stessa settimana), la prenotazione segue.
	res := a.seg.do("POST", move, map[string]any{"meetings": ids, "weekday": 4}, http.StatusOK)
	if len(a.list(res["moves"])) != 3 {
		t.Fatalf("spostamento: %v", res)
	}
	var days []string
	for _, s := range a.list(a.seg.do("GET", "/api/v1/governance/bodies/"+a.bodyID+"/slots", nil, http.StatusOK)["items"]) {
		days = append(days, a.obj(s)["scheduled_at"].(string)[:10])
	}
	if strings.Join(days, ",") != "2027-01-07,2027-01-14,2027-01-21" {
		t.Fatalf("giorni dopo lo spostamento: %v", days)
	}
	if n := a.events("window_moved"); n != 1 {
		t.Fatalf("avvisi a chi ha prenotato: %d", n)
	}
	if a.auditCount("governance.slot.move") != 3 {
		t.Fatalf("audit: %d", a.auditCount("governance.slot.move"))
	}
	// Cambiare solo l'ora: le finestre restano nello stesso giorno.
	a.seg.do("POST", move, map[string]any{"meetings": ids, "time": "15:30"}, http.StatusOK)
	pv2 := a.seg.do("POST", move, map[string]any{"meetings": ids[:1], "time": "09:00", "preview": true}, http.StatusOK)
	if m := a.obj(a.list(pv2["moves"])[0]); !strings.HasPrefix(m["to"].(string), "2027-01-07T09:00") {
		t.Fatalf("solo l'ora: %v", m)
	}
}

func TestOrganiPubblicaAvvisaSulleFeste(t *testing.T) {
	a := newAgendaEnv(t, "orgfeste")
	slots := "/api/v1/governance/bodies/" + a.bodyID + "/slots"
	// Lunedì 25 dicembre 2028 e lunedì 1 gennaio 2029: due feste.
	in := map[string]any{"from": "2028-12-20", "weeks": 2, "weekday": 1, "time": "10:00", "duration": 60, "capacity": 1}
	var pv map[string]any
	silent(t, a.seg, "anteprima delle finestre", func() {
		pv = a.seg.do("POST", slots, map[string]any{"from": "2028-12-20", "weeks": 2, "weekday": 1, "time": "10:00", "duration": 60, "capacity": 1, "preview": true}, http.StatusCreated)
	})
	if len(a.list(pv["holidays"])) != 2 || len(a.list(pv["created"])) != 0 {
		t.Fatalf("anteprima delle feste: %v", pv)
	}
	if len(a.list(a.seg.do("GET", "/api/v1/governance/bodies/"+a.bodyID+"/slots?from=2028-12-01", nil, http.StatusOK)["items"])) != 0 {
		t.Fatal("l'anteprima non scrive finestre")
	}
	in["skip_holidays"] = true
	res := a.seg.do("POST", slots, in, http.StatusCreated)
	if len(a.list(res["created"])) != 0 || res["skipped"] != float64(2) {
		t.Fatalf("salta le feste: %v", res)
	}
	delete(in, "skip_holidays")
	res = a.seg.do("POST", slots, in, http.StatusCreated)
	if len(a.list(res["created"])) != 2 || len(a.list(res["holidays"])) != 2 {
		t.Fatalf("pubblica comunque: %v", res)
	}
}

func TestOrganiRiunisciDueOrgani(t *testing.T) {
	a := newAgendaEnv(t, "orgmerge")
	ids := a.publish()
	// Un secondo organo dello stesso tipo, con un membro in più.
	second := a.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Board architetture (doppio)", "kind": "architecture_board",
		"chair_id": a.chair, "members": []any{map[string]any{"member_id": a.dm.member}}}, http.StatusCreated)["id"].(string)
	merge := "/api/v1/governance/bodies/" + a.bodyID + "/merge"
	a.dm.do("POST", merge, map[string]any{"into": second, "preview": true}, http.StatusForbidden)
	a.admin.do("POST", merge, map[string]any{"into": a.bodyID}, http.StatusUnprocessableEntity)
	var pv map[string]any
	silent(t, a.admin, "anteprima dell'unione di due organi", func() {
		pv = a.admin.do("POST", merge, map[string]any{"into": second, "preview": true}, http.StatusOK)
	})
	if pv["meetings"] != float64(len(ids)) || pv["applied"] != false {
		t.Fatalf("anteprima: %v", pv)
	}
	// Anteprima: niente è cambiato.
	var archived bool
	if err := testDB.Owner.QueryRow(context.Background(), `select archived from governance_bodies where id = $1`, a.bodyID).Scan(&archived); err != nil || archived {
		t.Fatalf("l'anteprima non archivia: %v %v", archived, err)
	}
	res := a.admin.do("POST", merge, map[string]any{"into": second}, http.StatusOK)
	if res["applied"] != true {
		t.Fatalf("riunione: %v", res)
	}
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from meetings where body_id = $1`, second).Scan(&n); err != nil || n != len(ids) {
		t.Fatalf("le finestre passano all'organo scelto: %d %v", n, err)
	}
	if err := testDB.Owner.QueryRow(context.Background(), `select archived from governance_bodies where id = $1`, a.bodyID).Scan(&archived); err != nil || !archived {
		t.Fatalf("l'organo riunito si archivia: %v %v", archived, err)
	}
	if a.auditCount("governance.body.merge") != 1 {
		t.Fatal("audit della riunione")
	}
	// Dove interviene: la chiamata risponde anche senza regole.
	u := a.admin.do("GET", "/api/v1/governance/bodies/"+second+"/usage", nil, http.StatusOK)
	if _, ok := u["policies"].([]any); !ok {
		t.Fatalf("dove interviene: %v", u)
	}
	// Una regola di «Chi approva» che nomina l'organo, per id o per tipo, si trova.
	for _, nome := range []string{second, "architecture_board"} {
		rules := `{"outcomes":{},"rules":[{"when":{},"steps":[{"approvers":[{"role":"sponsor"}]},{"approvers":[{"body":"` + nome + `"}],"mode":"all"}]}]}`
		if tag, err := testDB.Owner.Exec(context.Background(), `update approval_policies set rules = $2::jsonb where id = (select id from approval_policies where active and tenant_id = (select tenant_id from governance_bodies where id = $1) order by id limit 1)`, second, rules); err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("regola di prova: %v %v", tag, err)
		}
		pol := a.admin.do("GET", "/api/v1/governance/bodies/"+second+"/usage", nil, http.StatusOK)["policies"].([]any)
		if len(pol) != 1 || pol[0].(map[string]any)["by_kind"] != (nome != second) {
			t.Fatalf("la regola che nomina %s non risulta: %v", nome, pol)
		}
	}
}
