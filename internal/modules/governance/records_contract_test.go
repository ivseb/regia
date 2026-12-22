package governance

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// contractJSON confronta chiave per chiave, distinguendo assente, null e lista vuota.
func contractJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: serializzazione: %v", name, err)
	}
	var a, b any
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("%s: JSON non valido: %v", name, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("%s: atteso non valido: %v", name, err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s:\n  ottenuto %s\n  atteso   %s", name, raw, want)
	}
}

// I contenuti che prima erano mappe: stesse chiavi, null dove c'era un puntatore vuoto, chiavi facoltative assenti.
func TestRecordContracts(t *testing.T) {
	at := time.Date(2027, 1, 12, 15, 0, 0, 0, time.UTC)
	stamp := `"2027-01-12T15:00:00Z"`
	contractJSON(t, "stato senza motivo", statusAudit{From: "planned", To: "convened"}, `{"from":"planned","to":"convened"}`)
	contractJSON(t, "stato annullato", statusAudit{From: "planned", To: "cancelled", Reason: "sala chiusa"},
		`{"from":"planned","to":"cancelled","reason":"sala chiusa"}`)
	contractJSON(t, "avviso con ora", bookingNotice{Event: "booked", MeetingID: "m", Body: "CAB", Date: "2027-01-12", Time: ptr("15:00")},
		`{"event":"booked","meeting_id":"m","body":"CAB","date":"2027-01-12","time":"15:00"}`)
	contractJSON(t, "avviso con motivo", bookingNotice{Event: "window_cancelled", MeetingID: "m", Body: "CAB", Date: "2027-01-12", Time: ptr("15:00"), Reason: "chiusura"},
		`{"event":"window_cancelled","meeting_id":"m","body":"CAB","date":"2027-01-12","time":"15:00","reason":"chiusura"}`)
	contractJSON(t, "avviso della data promessa", bookingNotice{Event: "promised", MeetingID: "m", Body: "CAB", Date: "2027-02-01"},
		`{"event":"promised","meeting_id":"m","body":"CAB","date":"2027-02-01"}`)
	contractJSON(t, "avviso di consegna", bookingNotice{Event: "delivered", MeetingID: "m", Body: "CAB", Date: ""},
		`{"event":"delivered","meeting_id":"m","body":"CAB","date":""}`)
	contractJSON(t, "avviso di spostamento", bookingNotice{Event: "window_moved", MeetingID: "m", Body: "CAB", Date: "2027-01-14", Time: ptr("10:00"), Before: ptr("2027-01-12")},
		`{"event":"window_moved","meeting_id":"m","body":"CAB","date":"2027-01-14","time":"10:00","before":"2027-01-12"}`)
	contractJSON(t, "seduta spostata", meetingMoved{MeetingID: "m", Body: "CAB", ScheduledAt: at, Before: at},
		`{"meeting_id":"m","body":"CAB","scheduled_at":`+stamp+`,"before":`+stamp+`}`)
	contractJSON(t, "seduta annullata", meetingCancelled{MeetingID: "m", Body: "CAB", ScheduledAt: at, Reason: "r"},
		`{"meeting_id":"m","body":"CAB","scheduled_at":`+stamp+`,"reason":"r"}`)
	contractJSON(t, "decisione senza passo", decisionAudit{ElementID: "e", Decision: "approved", Present: 3, Required: 2, Conflicts: []string{}},
		`{"element_id":"e","decision":"approved","step_id":null,"present":3,"required":2,"conflicts":[],"conflict_confirmed":false}`)
	contractJSON(t, "correzione senza passi", correctionAudit{ElementID: "e", From: "approved", Decision: "rejected", Reason: "errore"},
		`{"element_id":"e","from":"approved","decision":"rejected","reason":"errore","step_reopened":null,"step_decided":null}`)
	contractJSON(t, "ratifica", ratifyAudit{ElementID: "e", Outcome: Ratified, Steps: []string{"s"}, Note: ""},
		`{"element_id":"e","outcome":"ratified","steps":["s"],"note":""}`)
	contractJSON(t, "riunione di organi", mergeAudit{From: "a", FromName: "A", IntoName: "B", Members: 1},
		`{"from":"a","from_name":"A","into_name":"B","members":1,"groups":0,"meetings":0,"bookings":0,"proposals":0,"open_steps":0,"rules":0}`)
	contractJSON(t, "pubblicazione di finestre", publishAudit{Created: 2, Weekday: 2, Capacity: 3, Meetings: []string{"a", "b"}},
		`{"created":2,"existing":0,"weekday":2,"capacity":3,"meetings":["a","b"],"skipped_holidays":0}`)
	contractJSON(t, "iscrizione all'ordine del giorno", agendaActivity{MeetingID: "m", Body: "CAB", ScheduledAt: at, Purpose: PurposeDecision},
		`{"meeting_id":"m","body":"CAB","scheduled_at":`+stamp+`,"purpose":"decision"}`)
	contractJSON(t, "fatto della seduta", meetingFact{MeetingID: "m", Body: "CAB", ScheduledAt: at},
		`{"meeting_id":"m","body":"CAB","scheduled_at":`+stamp+`}`)
}

func ptr[T any](v T) *T { return &v }
