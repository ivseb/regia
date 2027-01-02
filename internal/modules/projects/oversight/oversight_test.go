package oversight

import (
	"slices"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/oversightsql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/platform/calendar"
)

// at è un giorno di marzo 2026 (il 2 è lunedì, senza festività fino al 6 aprile).
func at(d int) time.Time { return time.Date(2026, 3, d, 10, 0, 0, 0, time.UTC) }

func on(d int) *time.Time { t := at(d); return &t }

func today(d int) clock { return clock{cal: calendar.Default, today: calendar.Day(at(d))} }

// sample è un progetto nato il 2 marzo su un percorso di tre fasi; la prima non si lascia con una valutazione aperta.
func sample() *record {
	w := &engine.Workflow{
		Phases: []engine.Phase{{Name: "Prepara", Category: "todo", MaxDays: 5}, {Name: "Lavora", Category: "in_progress"}, {Name: "Fine", Category: "done"}},
		Transitions: []engine.Transition{
			{From: []string{"Prepara"}, To: "Lavora", Label: "Parti", Gates: []string{"reviews", "money"}},
			{From: []string{"Lavora"}, To: "Fine", Label: "Chiudi", Roles: []string{"owner"}},
		},
		Gates: []engine.Gate{
			{Key: "reviews", Name: "Le valutazioni sono chiuse", Condition: "-open_mandatory_project_assessments: >0"},
			{Key: "money", Name: "I soldi ci sono", Condition: "budget_approved: sì", Message: "manca il budget"},
		},
	}
	return &record{el: &engine.Element{ID: "p", State: "Prepara", StateCategory: "todo", CreatedAt: at(2)}, flow: &engine.Flow{W: w}, phases: w.Phases,
		numbers: &numbers.Numbers{Signal: "green"}, planners: []string{"pm"}, roles: map[string]string{"owner": "Referente"},
		holders: []oversightsql.HoldersRow{{RoleKey: "pm", HolderID: "1", Name: "Anna", Person: true}, {RoleKey: "owner", HolderID: "2", Name: "Bruno", Person: true}},
		next:    &engine.Passage{Transition: w.Transitions[0], Gates: []engine.GateResult{{Key: "reviews"}, {Key: "money", Passed: true}}}}
}

func review() oversightsql.ReviewsRow {
	return oversightsql.ReviewsRow{ID: "r", TypeName: "Sicurezza", Stage: "submitted", Mandatory: true, Team: "Team sicurezza", Lead: "Carla", CreatedAt: at(2), SubmittedAt: on(3), DueOn: on(10), SlaDays: 5}
}

func only(t *testing.T, steps []placed, kind string) Step {
	t.Helper()
	var out []Step
	for _, s := range steps {
		if s.Kind == kind {
			out = append(out, s.Step)
		}
	}
	if len(out) != 1 {
		t.Fatalf("passi %s: %+v", kind, out)
	}
	return out[0]
}

// Una risposta in ritardo ferma il progetto; il nome della persona esce solo allora.
func TestLateReviewStalls(t *testing.T) {
	r := sample()
	r.reviews = []oversightsql.ReviewsRow{review()}
	early, late := r.waits(today(6)), r.waits(today(17))
	if len(early) != 1 || early[0].Late != 0 || early[0].People != nil || early[0].Who != "Team sicurezza" || early[0].Holds != "Lavora" {
		t.Fatalf("nei termini: %+v", early)
	}
	if late[0].Late != 5 || late[0].Days != 10 || !slices.Equal(late[0].People, []string{"Carla"}) {
		t.Fatalf("in ritardo: %+v", late[0])
	}
	if s, why := r.judge(today(17), r.steps(today(17)), late); s != Stalled || why[0].Code != "wait_review" || why[1].Code != "phase_over" {
		t.Fatalf("stato: %s %+v", s, why)
	}
	if s, _ := r.judge(today(6), r.steps(today(6)), early); s != Regular {
		t.Fatalf("nei termini è in regola: %s", s)
	}
	steps := r.steps(today(17))
	if s := only(t, steps, "review"); s.Status != Missed {
		t.Fatalf("valutazione: %+v", s)
	}
	// Il controllo sulle valutazioni non si conta due volte: resta quello sui soldi.
	if s := only(t, steps, "gate"); s.What != "I soldi ci sono" || s.Status != OnTime {
		t.Fatalf("controlli: %+v", s)
	}
}

// Passare con una valutazione aperta la fa risultare saltata, con chi e perché, e il progetto resta a rischio.
func TestForcedPassage(t *testing.T) {
	r := sample()
	r.reviews = []oversightsql.ReviewsRow{review()}
	r.passages = []oversightsql.PassagesRow{{FromPhase: "Prepara", ToPhase: "Lavora", CreatedAt: at(5), Who: "Anna", Comment: "scadenza di legge", Forced: true, OpenGates: []string{"reviews"}}}
	r.el.State, r.el.StateCategory, r.at, r.next = "Lavora", "in_progress", 1, nil
	steps := r.steps(today(6))
	if s := only(t, steps, "review"); s.Status != Skipped || s.Reason != "scadenza di legge" || s.Who != "Anna" {
		t.Fatalf("valutazione saltata: %+v", s)
	}
	if s := only(t, steps, "gate"); s.Status != OnTime {
		t.Fatalf("il controllo superato resta fatto: %+v", s)
	}
	if s := only(t, steps, "phase"); s.Status != OnTime || s.Days != 3 {
		t.Fatalf("permanenza: %+v", s)
	}
	if s, why := r.judge(today(6), steps, r.waits(today(6))); s != AtRisk || why[0].Code != "started_open" {
		t.Fatalf("stato: %s %+v", s, why)
	}
	if c := count(steps); c != (Counts{Due: 3, OnTime: 2, Skipped: 1}) {
		t.Fatalf("conti: %+v", c)
	}
	// Un passaggio di prima che si registrassero le chiavi si riconosce dalla frase letta.
	r.passages[0].OpenGates, r.passages[0].OpenChecks = nil, []string{"manca il budget"}
	if s := only(t, r.steps(today(6)), "gate"); s.Status != Skipped {
		t.Fatalf("dalla frase: %+v", s)
	}
}

// A chi spetta la mossa: al ruolo del passaggio se è tutto a posto, a chi coordina se manca ancora qualcosa.
func TestWhoMovesNext(t *testing.T) {
	r := sample()
	if w := r.passageWait(today(4)); w == nil || !w.Coordinator || w.Limit != 5 || w.Late != 0 {
		t.Fatalf("mancano le valutazioni: %+v", w)
	}
	r.el.State, r.at = "Lavora", 1
	r.next = &engine.Passage{Transition: r.flow.W.Transitions[1]}
	if w := r.passageWait(today(4)); w == nil || w.Coordinator || w.Who != "Referente" || w.Holds != "Fine" {
		t.Fatalf("tocca al referente: %+v", w)
	}
	r.next.Gates = []engine.GateResult{{Key: "money"}}
	if w := r.passageWait(today(4)); w != nil {
		t.Fatalf("senza limite è il lavoro della fase: %+v", w)
	}
	r.at = -1
	if w := r.waits(today(30)); w != nil {
		t.Fatalf("un progetto sospeso non aspetta nessuno: %+v", w)
	}
}

// Tornando indietro la fase non è più conclusa: i suoi controlli si rivalutano.
func TestGoingBackReopens(t *testing.T) {
	r := sample()
	r.passages = []oversightsql.PassagesRow{{FromPhase: "Prepara", ToPhase: "Lavora", CreatedAt: at(4)}, {FromPhase: "Lavora", ToPhase: "Prepara", CreatedAt: at(5)}}
	if len(r.stays()) != 0 {
		t.Fatalf("fasi concluse: %+v", r.stays())
	}
	if days, _ := r.stayNow(today(6)); days != 1 {
		t.Fatalf("il conto riparte dal ritorno: %d", days)
	}
}

func TestChangeSinceLastPoint(t *testing.T) {
	pt := point{taken: at(10), states: map[string]string{"a": Regular, "b": Watch, "c": Stalled}}
	for _, x := range []struct {
		id, now, want string
		born          int
	}{{"a", AtRisk, ChangeNew, 2}, {"b", Stalled, ChangeWorse, 2}, {"c", Regular, ChangeRecovered, 2}, {"c", Watch, "", 2}, {"a", Regular, "", 2}, {"d", Watch, ChangeNew, 12}, {"d", Watch, "", 2}, {"d", Regular, "", 12}} {
		if got := change(pt, x.id, &engine.Element{CreatedAt: at(x.born)}, x.now); got != x.want {
			t.Errorf("%s ora %s: %q, atteso %q", x.id, x.now, got, x.want)
		}
	}
	if got := change(point{}, "a", &engine.Element{}, Stalled); got != "" {
		t.Errorf("senza una fotografia non si confronta: %q", got)
	}
}

// La scadenza slittata per un chiarimento non allunga i giorni di attesa.
func TestTermAndMedian(t *testing.T) {
	c := today(17)
	if got := c.termOf(at(2), on(17), 5); got != (term{days: 5, limit: 5}) {
		t.Errorf("slittata: %+v", got)
	}
	if got := c.termOf(at(2), on(13), 5); got != (term{days: 7, limit: 5, late: 2}) {
		t.Errorf("scaduta: %+v", got)
	}
	if got := c.termOf(at(10), nil, 0); got != (term{days: 5}) {
		t.Errorf("senza termine: %+v", got)
	}
	for want, in := range map[int][]int{0: nil, 3: {9, 3, 1}, 4: {3, 4}} {
		if got := median(in); got != want {
			t.Errorf("mediana di %v: %d", in, got)
		}
	}
}
