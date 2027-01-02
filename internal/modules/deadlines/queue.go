package deadlines

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

// La coda unica delle scadenze: una riga per ogni cosa che scade (deroghe ai requisiti, eccezioni, piani di
// rimedio, tappe dei piani, override del gate attivi...). Ogni modulo aggiunge la sua con Register, senza toccare
// questo pacchetto: una sorgente sa leggere le sue righe e dire quali azioni ammettono; le azioni vere stanno nelle
// rotte del modulo (rinnova, revoca, segna la tappa).

// Tipi di riga della coda.
const (
	KindEvidence  = "evidence"
	KindReview    = "review"
	KindTreatment = "treatment"
	KindWaiver    = "waiver"
	KindException = "exception"
	KindPiano     = "remediation_plan"
	KindTappa     = "step"
	KindOverride  = "override_gate"
	KindPentest   = "pentest" // la registra il modulo dei test di sicurezza
	statusInForce = "active"
	statusOverdue = "expired"
	statusDaFare  = "todo"
	statusDelay   = "late"
	// Quanto indietro guarda la coda per le scadute, e per quanti giorni dopo la scadenza si può ancora rinnovare.
	LookbackDays = 90
	RenewGrace   = 30
)

// Azioni possibili su una riga.
const (
	ActionRenew    = "renew"
	ActionRevoke   = "revoke"
	ActionStepDone = "step_done"
	ActionOpen     = "open"
)

// Item è una riga della coda.
type Item struct {
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	Key         string   `json:"key"`    // DER-n, EV-n
	Ref         string   `json:"ref"`    // dove si apre (chiave dell'elemento o dell'applicazione)
	Object      string   `json:"object"` // il requisito, le CVE, l'applicazione
	ObjectRef   string   `json:"object_ref"`
	Application string   `json:"application,omitempty"`
	Class       string   `json:"class"`     // nome della classe
	ClassKey    string   `json:"class_key"` //
	Body        string   `json:"body"`      // organo che decide o ha deciso
	BodyKind    string   `json:"body_kind"`
	BodyID      string   `json:"body_id"`
	DueOn       string   `json:"due_on"`
	DaysLeft    int      `json:"days_left"`
	Renewals    int      `json:"renewals"`
	MaxRenewals *int     `json:"max_renewals"` // nil: nessun massimo
	Status      string   `json:"status"`
	Actions     []string `json:"actions"`
	// Parent: per una tappa, la chiave del piano.
	Parent  string `json:"parent,omitempty"`
	Owner   string `json:"owner,omitempty"`
	OwnerID string `json:"owner_id,omitempty"`
}

// Filter restringe la coda. Today è il giorno di riferimento (il clock del servizio).
type Filter struct {
	Today  time.Time
	Within int // entro quanti giorni da oggi; 0 = tutto ciò che c'è
	Kind   string
	Body   string // id, tipo o nome dell'organo
	Status string
}

// Source è una sorgente di scadenze. Load restituisce le righe visibili all'attore, senza filtri: li applica la
// coda.
type Source struct {
	Kind  string
	Label string
	// Modules sono i moduli a cui la sorgente serve: le sue righe spariscono quando sono tutti spenti.
	// Vuoto: la sorgente c'è sempre.
	Modules []string
	Load    func(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]Item, error)
}

var (
	mu      sync.RWMutex
	sources []Source
)

// Register aggiunge una sorgente alla coda. La stessa chiave sostituisce la sorgente di prima: il pacchetto la
// può richiamare più volte (ricarichi, test) senza duplicare le righe.
func Register(s Source) {
	mu.Lock()
	defer mu.Unlock()
	for i := range sources {
		if sources[i].Kind == s.Kind {
			sources[i] = s
			return
		}
	}
	sources = append(sources, s)
}

// Kinds elenca i tipi di riga delle sorgenti registrate.
func Kinds() []Source {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Source, len(sources))
	for i, s := range sources {
		out[i] = Source{Kind: s.Kind, Label: s.Label}
	}
	return out
}

// Queue è la coda con i totali.
type Queue struct {
	Items   []Item         `json:"items"`
	Counts  map[string]int `json:"counts"` // per tipo di riga, prima dei filtri sul tipo
	Overdue int            `json:"overdue"`
	// Bodies: gli organi che hanno qualcosa in coda, prima di ogni filtro; sono le voci fra cui scegliere.
	Bodies []Body `json:"bodies"`
}

// Body è un organo fra cui filtrare; Value è ciò che si passa nel filtro.
type Body struct {
	Value string `json:"value"`
	Name  string `json:"name"`
}

// matches dice se la riga passa i filtri, tranne quello sul tipo: i totali per tipo si contano prima.
func (f Filter) matches(it Item) bool {
	switch {
	case f.Within > 0 && it.DaysLeft > f.Within:
		return false
	case f.Status != "" && it.Status != f.Status:
		return false
	case f.Body != "" && !strings.EqualFold(f.Body, it.BodyID) && !strings.EqualFold(f.Body, it.BodyKind) && !strings.EqualFold(f.Body, it.Body):
		return false
	}
	return true
}

// addBody mette l'organo della riga fra le scelte, una volta sola. Alcune righe portano solo il nome, senza l'organo.
func (q *Queue) addBody(it Item) {
	if it.Body == "" {
		return
	}
	b := Body{Value: it.BodyID, Name: it.Body}
	if b.Value == "" {
		b.Value = it.Body
	}
	if !slices.Contains(q.Bodies, b) {
		q.Bodies = append(q.Bodies, b)
	}
}

// add conta la riga e, se passa anche il filtro sul tipo, la mette in coda.
func (q *Queue) add(it Item, f Filter) {
	q.addBody(it)
	if !f.matches(it) {
		return
	}
	q.Counts[it.Kind]++
	if f.Kind != "" && it.Kind != f.Kind {
		return
	}
	if it.Actions == nil {
		it.Actions = []string{}
	}
	if it.DaysLeft < 0 {
		q.Overdue++
	}
	q.Items = append(q.Items, it)
}

// List raccoglie le righe di tutte le sorgenti, le filtra e le mette in ordine di scadenza.
func List(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) (*Queue, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	today := time.Date(f.Today.Year(), f.Today.Month(), f.Today.Day(), 0, 0, 0, 0, time.UTC)
	mu.RLock()
	list := slices.Clone(sources)
	mu.RUnlock()
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return nil, err
	}
	q := &Queue{Items: []Item{}, Counts: map[string]int{}, Bodies: []Body{}}
	for _, s := range list {
		if len(s.Modules) > 0 && !modules.AnyOn(off, s.Modules...) {
			continue
		}
		items, err := s.Load(ctx, tx, actor, today)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			q.add(it, f)
		}
	}
	slices.SortStableFunc(q.Items, func(a, b Item) int {
		if c := strings.Compare(a.DueOn, b.DueOn); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	slices.SortFunc(q.Bodies, func(a, b Body) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return q, nil
}

func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Hours() / 24)
}

// CanRenew dice se una scadenza è dentro la finestra di rinnovo: nel preavviso o scaduta da non più di RenewGrace
// giorni, con ancora rinnovi disponibili.
func CanRenew(daysLeft, notice, renewals int, max *int) bool {
	if max != nil && renewals >= *max {
		return false
	}
	return daysLeft <= notice && daysLeft >= -RenewGrace
}

// DueItem apre l'oggetto originale, senza duplicare piani o generare avvisi.
func DueItem(kind, id, key, title string, date, today time.Time) Item {
	day := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	days := daysBetween(today, day)
	status := "todo"
	if days < 0 {
		status = "late"
	}
	return Item{Kind: kind, ID: id, Key: key, Ref: key, Object: title, DueOn: day.Format(time.DateOnly), DaysLeft: days, Status: status, Actions: []string{ActionOpen}}
}
