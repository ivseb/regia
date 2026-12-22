package todo

import (
	"testing"
	"time"

	"regia/internal/modules/todo/internal/todosql"
)

// Una seduta già tenuta senza verbale chiede il verbale; con il verbale scritto tocca al presidente.
func TestMeetingItemHeld(t *testing.T) {
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	held := now.Add(-time.Hour)
	r := todosql.MeetingItemsRow{ID: "m1", Title: "", Body: "Comitato", Status: "held", ScheduledAt: held, HeldAt: &held}
	it, kind := meetingItem(r, now)
	if kind != meetingShow || it.Kind != "meeting_minutes" || it.Title != "Comitato" || it.Due != "" || it.Since == nil {
		t.Fatalf("senza verbale: %+v %d", it, kind)
	}
	r.HasMinutes = true
	if _, kind := meetingItem(r, now); kind != meetingSkip {
		t.Fatalf("con verbale e senza presidenza: %d", kind)
	}
	r.IsChair = true
	if it, _ := meetingItem(r, now); it.Kind != "meeting_approve" {
		t.Fatalf("presidente: %+v", it)
	}
}

// Una finestra lontana senza prenotazioni si conta e non produce una voce.
func TestMeetingItemQuietWindow(t *testing.T) {
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	r := todosql.MeetingItemsRow{ID: "m1", Body: "Comitato", Status: "planned", ScheduledAt: now.AddDate(0, 0, QuietWindowDays+1)}
	if _, kind := meetingItem(r, now); kind != meetingQuiet {
		t.Fatalf("finestra quieta: %d", kind)
	}
	r.Own = 1
	if it, kind := meetingItem(r, now); kind != meetingShow || it.Kind != "meeting_agenda" {
		t.Fatalf("senza ordine del giorno: %+v %d", it, kind)
	}
}

// Il comitato valuta i rischi nuovi, il resto è del titolare.
func TestRiskItemOwnership(t *testing.T) {
	r := todosql.RiskItemsRow{ID: "r1", Title: "Rischio", Phase: "Nuovo", Category: "todo", Reporter: "Ada", IsCommittee: true}
	it, ok := riskItem(r, "2026-01-10")
	if !ok || it.Kind != "risk_assess" || it.By != "Ada" {
		t.Fatalf("valutazione: %+v %v", it, ok)
	}
	r.Category = "in_progress"
	r.Phase = "Valutato"
	r.HasOwner = true
	if _, ok := riskItem(r, "2026-01-10"); ok {
		t.Fatal("il comitato non tratta un rischio che ha già un titolare")
	}
	r.HasOwner = false
	if it, ok := riskItem(r, "2026-01-10"); !ok || it.Kind != "risk_treat" {
		t.Fatalf("senza titolare: %+v %v", it, ok)
	}
	r.AcceptanceStage = "pending"
	if _, ok := riskItem(r, "2026-01-10"); ok {
		t.Fatal("l'accettazione la decidono gli approvatori")
	}
}
