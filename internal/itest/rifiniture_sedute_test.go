package itest

import (
	"net/http"
	"testing"

	"regia/internal/engine/notify"
)

// Avviso ai partecipanti di una seduta (rifiniture dopo la quarta ondata): spostarla, cambiarne il luogo o
// annullarla manda una notifica a chi è nelle presenze, al presidente e al segretario, tolto chi l'ha fatto.
// Il tipo «meeting» si silenzia dalle preferenze come gli altri.
func TestSedutaAvvisoAiPartecipanti(t *testing.T) {
	c := newComitatiEnv(t, "sedav")
	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "title": "Comitato di marzo",
		"scheduled_at": "2027-03-02T15:00:00+01:00", "location": "Sala A"}, http.StatusCreated)
	mid := mt["id"].(string)
	path := "/api/v1/governance/meetings/" + mid
	meetingNotes := func(u *user) []map[string]any {
		var out []map[string]any
		for _, n := range c.list(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			if m := c.obj(n); m["kind"] == notify.KindMeeting {
				out = append(out, m)
			}
		}
		return out
	}
	// Il presidente (l'amministratore) e il consigliere partecipano; il segretario fa i cambiamenti.
	if len(meetingNotes(c.mem)) != 0 || len(meetingNotes(c.admin)) != 0 {
		t.Fatal("nessun avviso prima dei cambiamenti")
	}

	// Spostata: data e ora prima e dopo, nel fuso dell'organizzazione.
	c.seg.do("PATCH", path, map[string]any{"title": "Comitato di marzo", "scheduled_at": "2027-03-09T10:00:00+01:00", "location": "Sala A"}, http.StatusOK)
	ns := meetingNotes(c.mem)
	if len(ns) != 1 {
		t.Fatalf("avvisi al consigliere dopo lo spostamento: %v", ns)
	}
	p := c.obj(ns[0]["payload"])
	if p["event"] != "moved" || p["meeting_id"] != mid || p["before_date"] != "2027-03-02" || p["before_time"] != "15:00" ||
		p["date"] != "2027-03-09" || p["time"] != "10:00" || p["title"] != "Comitato di marzo" || p["body"] != "Comitato investimenti" ||
		ns[0]["actor_name"] != "segretario" || ns[0]["element_id"] != nil {
		t.Fatalf("avviso dello spostamento: %v", ns[0])
	}
	if len(meetingNotes(c.admin)) != 1 || len(meetingNotes(c.seg)) != 0 {
		t.Fatalf("il presidente riceve l'avviso, chi sposta no: presidente %d, segretario %d", len(meetingNotes(c.admin)), len(meetingNotes(c.seg)))
	}
	// Chi non partecipa non riceve niente.
	if len(meetingNotes(c.dm)) != 0 {
		t.Fatal("il demand manager non partecipa alla seduta")
	}
	// Il testo (email) lo dice per intero.
	text := notify.Describe(notify.Item{Kind: notify.KindMeeting, Payload: p, ActorName: "segretario"})
	if text != "segretario ha spostato la seduta «Comitato di marzo» (Comitato investimenti) dal 02/03/2027 alle 15:00 al 09/03/2027 alle 10:00" {
		t.Fatalf("testo dello spostamento: %q", text)
	}

	// Stessa data, un altro luogo.
	c.seg.do("PATCH", path, map[string]any{"title": "Comitato di marzo", "scheduled_at": "2027-03-09T10:00:00+01:00", "location": "Sala B"}, http.StatusOK)
	if ns := meetingNotes(c.mem); len(ns) != 2 || c.obj(ns[0]["payload"])["event"] != "relocated" || c.obj(ns[0]["payload"])["location"] != "Sala B" {
		t.Fatalf("avviso del nuovo luogo: %v", ns)
	}
	// Niente cambia, niente avviso.
	c.seg.do("PATCH", path, map[string]any{"title": "Comitato di marzo", "scheduled_at": "2027-03-09T10:00:00+01:00", "location": "Sala B"}, http.StatusOK)
	if ns := meetingNotes(c.mem); len(ns) != 2 {
		t.Fatalf("una modifica senza cambiamenti non avvisa: %v", ns)
	}

	// Il presidente silenzia gli avvisi delle sedute; il consigliere riceve l'annullamento con il perché.
	c.admin.do("PUT", "/api/v1/me/notification-prefs", map[string]any{"kinds": []any{map[string]any{"kind": notify.KindMeeting, "in_app": false, "email": false}}}, http.StatusOK)
	c.seg.do("POST", path+"/status", map[string]any{"status": "cancelled", "reason": "Il presidente è assente"}, http.StatusOK)
	ns = meetingNotes(c.mem)
	if len(ns) != 3 || c.obj(ns[0]["payload"])["event"] != "cancelled" || c.obj(ns[0]["payload"])["reason"] != "Il presidente è assente" {
		t.Fatalf("avviso dell'annullamento: %v", ns)
	}
	if len(meetingNotes(c.admin)) != 2 {
		t.Fatalf("avvisi silenziati: %d", len(meetingNotes(c.admin)))
	}
}
