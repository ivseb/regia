//go:build devtools

package itest

import (
	"testing"
	"time"
)

// Con Demand spento il CAB usa lo stesso change, anche se il primo rilascio
// lo cita per numero. La revisione del fascicolo non vale come voto.
func TestCABIndipendente(t *testing.T) {
	e := newAvantiEnv(t, "cabfiles")
	const root = "/api/v1/devsecops/cab"
	body := map[string]any{"name": "CAB Prova", "kind": "cab", "chair_id": e.ao.member, "quorum": 2, "members": []any{map[string]any{"member_id": e.rm.member, "voting": true}}}
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"demand": false, "projects": false, "grc": false}}, 200)
	e.admin.do("GET", "/api/v1/demand/requests", nil, 404)
	e.admin.do("GET", "/api/v1/governance/meetings", nil, 200) // le sedute servono anche al CAB
	bid := e.admin.do("POST", root+"/bodies", body, 201)["id"].(string)
	body["kind"] = "steering"
	body["name"] = "Altro organo"
	e.admin.do("POST", root+"/bodies", body, 404)
	c := e.rm.do("POST", "/api/v1/changes", map[string]any{"title": "Adeguamento calcolo premio", "class": "Normale", "applications": []string{"SIN", "POL"}}, 201)
	key, number := c["key"].(string), c["number"].(string)
	e.release("prod", "7.0.0", number)
	file := root + "/files/" + key
	initial := e.rm.do("GET", file, nil, 200)
	if len(chgList(initial["releases"])) != 1 || initial["version"] == "" {
		t.Fatalf("fascicolo senza rilascio %v", initial)
	}
	if e.rm.do("GET", root+"/files/"+number, nil, 200)["version"] != initial["version"] {
		t.Fatal("numero e codice del change puntano a versioni diverse")
	}
	review := map[string]any{"version": initial["version"]}
	e.rm.do("POST", file+"/review", review, 200)
	e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "4.1.0", "application": "SIN", "change": number, "environment": "prod", "planned_for": "2026-12-17"}, 201)
	e.rm.do("POST", file+"/review", review, 422)
	after := e.rm.do("GET", file, nil, 200)
	if len(chgList(after["releases"])) != 2 || jsonString(after["changed"]) != "[\"releases\"]" {
		t.Fatalf("differenze non riconosciute %v", after)
	}
	mid := e.admin.do("POST", root+"/meetings", map[string]any{"body_id": bid, "scheduled_at": time.Now().UTC().Format(time.RFC3339), "propose": false}, 201)["id"].(string)
	meeting := root + "/meetings/" + mid
	e.admin.do("POST", meeting+"/items", map[string]any{"element": key}, 200)
	e.admin.do("POST", meeting+"/status", map[string]any{"status": "held"}, 200)
	if len(chgList(e.ao.do("GET", root+"/inbox", nil, 200)["items"])) != 1 {
		t.Fatal("fascicolo non raggiungibile dai compiti del presidente")
	}
	decision := meeting + "/items/" + key + "/decision"
	deferVote := map[string]any{"decision": "deferred", "note": "Acquisire il verbale di collaudo", "evidence_version": e.ao.do("GET", file, nil, 200)["version"]}
	e.admin.do("PUT", meeting+"/attendance", map[string]any{"attendance": []any{map[string]any{"member_id": e.ao.member, "present": true}}}, 200)
	e.ao.do("POST", decision, deferVote, 422)
	e.admin.do("PUT", meeting+"/attendance", map[string]any{"attendance": []any{map[string]any{"member_id": e.ao.member, "present": true}, map[string]any{"member_id": e.rm.member, "present": true}}}, 200)
	deferVote["evidence_version"] = initial["version"]
	e.ao.do("POST", decision, deferVote, 422)
	version := e.ao.do("GET", file, nil, 200)["version"]
	deferVote["evidence_version"] = version
	e.ao.do("POST", decision, deferVote, 200)
	tasks := chgList(e.rm.do("GET", file, nil, 200)["sessions"])
	if len(tasks) != 1 || chgObj(tasks[0])["version"] != version || chgObj(tasks[0])["outcome"] != "deferred" {
		t.Fatalf("rinvio non associato alla versione esaminata %v", tasks)
	}
}

// Il CAB ristretto deve prima autorizzare. La ratifica di una decisione
// fuori seduta e la revisione del CAB ordinario sono attività distinte.
func TestCABEmergencyRatification(t *testing.T) {
	e := newAvantiEnv(t, "cabratifica")
	const root = "/api/v1/devsecops/cab"
	body := map[string]any{"name": "CAB urgenze", "kind": "cab_emergency", "chair_id": e.ao.member, "quorum": 1, "ratify_offsession": true, "members": []any{map[string]any{"member_id": e.rm.member, "voting": false}}}
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"demand": false}}, 200)
	bid := e.admin.do("POST", root+"/bodies", body, 201)["id"].(string)
	start := time.Now().UTC().Add(2 * time.Hour)
	c := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Correzione urgente", "class": "Emergenza", "applications": []string{"POL"}, "fields": map[string]any{"tipo_intervento": "Correttivo", "strategia_rollback": "Ripristinare la versione precedente"}, "window_start": start.Format(time.RFC3339), "window_end": start.Add(time.Hour).Format(time.RFC3339)}, 201)
	key := c["key"].(string)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "In autorizzazione"}, 200)
	var step string
	for _, req := range chgList(e.ao.do("GET", "/api/v1/elements/"+key, nil, 200)["approvals"]) {
		for _, st := range chgList(chgObj(req)["steps"]) {
			if chgObj(st)["decision"] == "pending" {
				step = chgObj(st)["id"].(string)
			}
		}
	}
	if step == "" {
		t.Fatal("manca lo step per il CAB ristretto")
	}
	endpoint := root + "/bodies/" + bid + "/to-ratify"
	if len(chgList(e.ao.do("GET", endpoint, nil, 200)["items"])) != 0 {
		t.Fatal("ratifica prima della decisione")
	}
	e.ao.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "Autorizzato il correttivo nella finestra urgente"}, 204)
	if len(chgList(e.ao.do("GET", endpoint, nil, 200)["items"])) != 1 {
		t.Fatal("manca la ratifica fuori seduta")
	}
	mid := e.admin.do("POST", root+"/meetings", map[string]any{"body_id": bid, "scheduled_at": start.Add(24 * time.Hour).Format(time.RFC3339)}, 201)["id"].(string)
	meeting := root + "/meetings/" + mid
	m := e.admin.do("POST", meeting+"/status", map[string]any{"status": "held"}, 200)
	if it := items(m)[key]; it == nil || it["purpose"] != "ratification" {
		t.Fatalf("ordine del giorno %v", m["items"])
	}
	e.admin.do("PUT", meeting+"/attendance", map[string]any{"attendance": []any{map[string]any{"member_id": e.ao.member, "present": true}}}, 200)
	version := e.ao.do("GET", root+"/files/"+key, nil, 200)["version"]
	e.ao.do("POST", meeting+"/items/"+key+"/decision", map[string]any{"decision": "approved", "evidence_version": version}, 200)
	if len(chgList(e.ao.do("GET", endpoint, nil, 200)["items"])) != 0 {
		t.Fatal("ratifica già eseguita ancora in attesa")
	}
}
