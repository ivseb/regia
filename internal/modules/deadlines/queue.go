package deadlines

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/rbac"
)

// La coda unica delle scadenze: una riga per ogni cosa che scade (deroghe ai requisiti, eccezioni, piani di
// rimedio, tappe dei piani, override del gate attivi...). Ogni modulo aggiunge la sua con Register, senza toccare
// questo pacchetto: una sorgente sa leggere le sue righe e dire quali azioni ammettono; le azioni vere stanno nelle
// rotte del modulo (rinnova, revoca, segna la tappa).

// Tipi di riga della coda.
const (
	KindEvidence   = "evidenza"
	KindReview     = "riesame"
	KindTreatment  = "trattamento"
	KindDeroga     = "deroga"
	KindEccezione  = "eccezione"
	KindPiano      = "piano_rimedio"
	KindTappa      = "tappa"
	KindOverride   = "override_gate"
	KindPentest    = "pentest" // la registra il modulo dei test di sicurezza
	statusInVigore = "in_vigore"
	statusScaduta  = "scaduta"
	statusDaFare   = "da_fare"
	statusRitardo  = "in_ritardo"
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
	Load  func(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]Item, error)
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
	q := &Queue{Items: []Item{}, Counts: map[string]int{}}
	for _, s := range list {
		items, err := s.Load(ctx, tx, actor, today)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if f.Within > 0 && it.DaysLeft > f.Within {
				continue
			}
			if f.Status != "" && it.Status != f.Status {
				continue
			}
			if f.Body != "" && !strings.EqualFold(f.Body, it.BodyID) && !strings.EqualFold(f.Body, it.BodyKind) && !strings.EqualFold(f.Body, it.Body) {
				continue
			}
			q.Counts[it.Kind]++
			if f.Kind != "" && it.Kind != f.Kind {
				continue
			}
			if it.Actions == nil {
				it.Actions = []string{}
			}
			if it.DaysLeft < 0 {
				q.Overdue++
			}
			q.Items = append(q.Items, it)
		}
	}
	slices.SortStableFunc(q.Items, func(a, b Item) int {
		if c := strings.Compare(a.DueOn, b.DueOn); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	return q, nil
}

// Count conta le righe che scadono entro within giorni (le scadute comprese), per «Da fare».
func Count(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time, within int) (int, error) {
	q, err := List(ctx, tx, actor, Filter{Today: today, Within: within})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range q.Items {
		if it.Status != statusScaduta {
			n++
		}
	}
	return n, nil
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
	status := "da_fare"
	if days < 0 {
		status = "in_ritardo"
	}
	return Item{Kind: kind, ID: id, Key: key, Ref: key, Object: title, DueOn: day.Format(time.DateOnly), DaysLeft: days, Status: status, Actions: []string{ActionOpen}}
}
