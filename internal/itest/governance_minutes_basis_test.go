//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/engine/notify"
)

// Il verbale salvato ricorda a quando risalgono le decisioni da cui nasce: una decisione presa dopo si riconosce anche
// se qualcuno ritocca la bozza, e solo ripartendo dalla bozza di adesso il testo torna aggiornato. Non blocca.
func TestMinutesRememberTheDecisionsTheyComeFrom(t *testing.T) {
	c := newComitatiEnv(t, "verbase")
	_, first := c.toApproval("Data platform", 300)
	_, second := c.toApproval("Portale clienti", 300)
	c.toCommittee(first)
	c.toCommittee(second)
	meeting := "/api/v1/governance/meetings/" + c.heldMeeting(t, "2027-04-06T15:00:00+02:00")
	when := func(m map[string]any, field string) time.Time {
		t.Helper()
		s, _ := m[field].(string)
		at, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatalf("%s: %v", field, m[field])
		}
		return at
	}
	decided := func(m map[string]any, key string) time.Time {
		t.Helper()
		for _, it := range c.list(m["items"]) {
			if it := c.obj(it); it["key"] == key {
				return when(it, "decided_at")
			}
		}
		t.Fatalf("manca %s", key)
		return time.Time{}
	}
	m := c.seg.do("POST", meeting+"/items/"+first+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	if m["minutes_based_at"] != nil {
		t.Fatalf("senza un testo salvato non c'è una data: %v", m["minutes_based_at"])
	}
	c.seg.do("PUT", meeting+"/minutes", map[string]any{"text": m["minutes_draft"], "based_at": m["minutes_draft_at"]}, http.StatusOK)
	c.seg.do("POST", meeting+"/items/"+second+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	m = c.seg.do("PUT", meeting+"/minutes", map[string]any{"text": m["minutes_draft"].(string) + "\nLa seduta termina alle 16:10."}, http.StatusOK)
	if based := when(m, "minutes_based_at"); !decided(m, second).After(based) || decided(m, first).After(based) {
		t.Fatalf("la decisione arrivata dopo la bozza non si riconosce: bozza %v, punti %v", based, m["items"])
	}
	m = c.seg.do("PUT", meeting+"/minutes", map[string]any{"text": m["minutes_draft"], "based_at": m["minutes_draft_at"]}, http.StatusOK)
	if decided(m, second).After(when(m, "minutes_based_at")) {
		t.Fatalf("il testo rigenerato risulta ancora vecchio: %v", m["minutes_based_at"])
	}
	// Una data nel futuro non nasconde le decisioni che verranno.
	m = c.seg.do("PUT", meeting+"/minutes", map[string]any{"text": "x", "based_at": time.Now().AddDate(1, 0, 0)}, http.StatusOK)
	if when(m, "minutes_based_at").After(time.Now().Add(time.Minute)) {
		t.Fatalf("data della bozza nel futuro: %v", m["minutes_based_at"])
	}
	if m = c.admin.do("POST", meeting+"/minutes/approve", nil, http.StatusOK); m["status"] != "minuted" {
		t.Fatalf("chi approva può comunque proseguire: %v", m["status"])
	}
}

// Chi aveva prenotato un punto tolto dall'ordine del giorno legge il perché; l'organo che si archivia dice quante sedute
// restano in calendario.
func TestRemovedBookingSaysWhyAndBodyCountsMeetings(t *testing.T) {
	a := newAgendaEnv(t, "toltoperche")
	a.publish()
	day := time.Now().AddDate(0, 1, 0)
	meeting := "/api/v1/governance/meetings/" + a.seg.do("POST", "/api/v1/governance/bodies/"+a.bodyID+"/slots", map[string]any{"from": day.Format(time.DateOnly),
		"weeks": 1, "weekday": int(day.Weekday()+6)%7 + 1, "time": "09:00", "duration": 120, "capacity": 2}, http.StatusCreated)["created"].([]any)[0].(map[string]any)["meeting_id"].(string)
	_, key := a.request("Piattaforma casse")
	a.dm.do("POST", meeting+"/bookings", map[string]any{"element": key}, http.StatusCreated)
	if it := a.obj(a.list(a.seg.do("GET", meeting, nil, http.StatusOK)["items"])[0]); it["booked_by"] != "demandmanager" {
		t.Fatalf("non si vede chi riceverà l'avviso: %v", it)
	}
	a.seg.do("DELETE", meeting+"/items/"+key, map[string]any{"reason": strings.Repeat("x", 501)}, http.StatusUnprocessableEntity)
	a.seg.do("DELETE", meeting+"/items/"+key, map[string]any{"reason": "Manca la stima dei costi"}, http.StatusOK)
	var payload map[string]any
	if err := testDB.Owner.QueryRow(context.Background(), `select payload from notifications where tenant_id = $1 and payload->>'event' = 'booking_removed'`,
		a.e.tenantID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if text := notify.Describe(notify.Item{Kind: notify.KindMeeting, ElementKey: key, Payload: payload}); !strings.Contains(text, "Motivo: Manca la stima dei costi") {
		t.Fatalf("l'avviso non dice il motivo: %s", text)
	}
	u := a.admin.do("GET", "/api/v1/governance/bodies/"+a.bodyID+"/usage", nil, http.StatusOK)
	if u["upcoming_meetings"].(float64) < 1 || u["next_meeting"] == nil {
		t.Fatalf("sedute ancora in calendario: %v", u)
	}
}
