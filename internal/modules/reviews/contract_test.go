package reviews

import (
	"encoding/json"
	"reflect"
	"testing"
)

// sameJSON confronta il JSON di un valore con quello che prima si costruiva con una mappa: stesse chiavi,
// stessi valori, e nessuna chiave in più o in meno.
func sameJSON(t *testing.T, name string, got any, want map[string]any) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	wantRaw, _ := json.Marshal(want)
	var wantBack map[string]any
	_ = json.Unmarshal(wantRaw, &wantBack)
	if !reflect.DeepEqual(back, wantBack) {
		t.Errorf("%s: %s, atteso %s", name, raw, wantRaw)
	}
}

func TestEventPayloadsKeepKeys(t *testing.T) {
	head := reviewHead{Review: "VAL-1", Type: "Sicurezza", Team: "sec"}
	base := map[string]any{"review": "VAL-1", "type": "Sicurezza", "team": "sec"}
	with := func(kv map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range kv {
			out[k] = v
		}
		return out
	}
	sameJSON(t, "cancelled", head, base)
	sameJSON(t, "decided", decidedEvent{reviewHead: head, Outcome: "Favorevole", Polarity: "positive", Prescriptions: 2},
		with(map[string]any{"outcome": "Favorevole", "polarity": "positive", "prescriptions": 2}))
	sameJSON(t, "dispute opened", disputeOpenedEvent{reviewHead: head, Note: "n", Who: "Anna", Outcome: "Non favorevole"},
		with(map[string]any{"note": "n", "who": "Anna", "outcome": "Non favorevole"}))
	sameJSON(t, "dispute decided, confermato", disputeDecidedEvent{reviewHead: head, Decision: "confirmed", Outcome: "x", Note: "n"},
		with(map[string]any{"decision": "confirmed", "outcome": "x", "note": "n"}))
	sameJSON(t, "dispute decided, cambiato", disputeDecidedEvent{reviewHead: head, Decision: "changed", Outcome: "x", Note: "n", Previous: "y"},
		with(map[string]any{"decision": "changed", "outcome": "x", "note": "n", "previous": "y"}))
}

func TestNoticePayloadsKeepKeys(t *testing.T) {
	sameJSON(t, "avviso senza esito", reviewNotice{Event: "submitted", Team: "sec"}, map[string]any{"event": "submitted", "team": "sec"})
	empty := ""
	sameJSON(t, "avviso con esito vuoto", reviewNotice{Event: "decided", Team: "sec", Outcome: &empty},
		map[string]any{"event": "decided", "team": "sec", "outcome": ""})
	sameJSON(t, "aperta", openedNotice{Event: "opened", Team: "sec", Type: "Sicurezza"},
		map[string]any{"event": "opened", "team": "sec", "type": "Sicurezza"})
	sameJSON(t, "sezione", sectionNotice{Event: "section", Section: "Dati", Team: "sec"},
		map[string]any{"event": "section", "section": "Dati", "team": "sec"})
}

func TestSLAPayloadKeepsKeys(t *testing.T) {
	base := slaPayload{Team: "sec", Due: "2026-12-01"}
	sameJSON(t, "storia ritardo", base, map[string]any{"team": "sec", "due": "2026-12-01"})
	sameJSON(t, "sollecito", base.withEvent("reminder"), map[string]any{"team": "sec", "due": "2026-12-01", "event": "reminder"})
	sameJSON(t, "escalation", base.withEvent("escalation").withLateDays(3),
		map[string]any{"team": "sec", "due": "2026-12-01", "event": "escalation", "late_days": "3"})
	sameJSON(t, "storia escalation", base.withLateDays(3), map[string]any{"team": "sec", "due": "2026-12-01", "late_days": "3"})
}

func TestDecideAuditKeepsKeys(t *testing.T) {
	sameJSON(t, "senza proposta", decideAudit{Outcome: "favorable", Prescriptions: 1, ByAdmin: false},
		map[string]any{"outcome": "favorable", "prescriptions": 1, "by_admin": false})
	no := false
	sameJSON(t, "con proposta", decideAudit{Outcome: "favorable", Prescriptions: 1, ByAdmin: true, Proposed: "unfavorable", Overridden: &no},
		map[string]any{"outcome": "favorable", "prescriptions": 1, "by_admin": true, "proposed": "unfavorable", "overridden": false})
}

func TestRevisitPayloadsKeepKeys(t *testing.T) {
	sameJSON(t, "da rivedere", revisitData{Data: []string{"a"}}, map[string]any{"data": []string{"a"}})
	sameJSON(t, "rivisto", revisitCleared{Note: "ok", Data: []string{"a"}}, map[string]any{"note": "ok", "data": []string{"a"}})
}
