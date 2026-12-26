package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// Che tipo di domanda è: una cosa sola da cercare nel codice, oppure dove tocca un lavoro.
const (
	LookupQuestion = "question"
	LookupReach    = "reach"
)

// Che cosa si sa di un'applicazione raggiunta.
const (
	ReachChange = "change"
	ReachSame   = "same"
	ReachAsk    = "ask"
	// ReachUnread: il suo codice non si può leggere, da qui o con i permessi di chi ha chiesto.
	ReachUnread = "unread"
)

// Reach dice dove tocca un lavoro: le applicazioni nell'ordine in cui il cambiamento le raggiunge, i collegamenti
// visti nel codice che in Architettura mancano e le domande da chiarire prima di partire. Hidden conta le
// applicazioni sulla strada che chi ha chiesto non può vedere; More dice che oltre il limite ce ne sono altre;
// Skipped conta quelle fuori strada non confrontate con le applicazioni guardate.
type Reach struct {
	Apps    []ReachApp  `json:"apps"`
	Links   []ReachLink `json:"links"`
	Decide  []string    `json:"decide"`
	Hidden  int         `json:"hidden,omitempty"`
	More    bool        `json:"more,omitempty"`
	Skipped int         `json:"skipped,omitempty"`
}

// ReachApp è un'applicazione della strada. From è l'applicazione da cui ci si arriva; Verdict è vuoto finché non è
// stata guardata.
type ReachApp struct {
	ID       string        `json:"id"`
	Key      string        `json:"key"`
	Name     string        `json:"name"`
	Type     string        `json:"type"`
	Team     string        `json:"team,omitempty"`
	Level    int           `json:"level"`
	From     string        `json:"from,omitempty"`
	Via      string        `json:"via,omitempty"`
	Needed   bool          `json:"needed,omitempty"`
	Code     bool          `json:"code,omitempty"`
	Verdict  string        `json:"verdict,omitempty"`
	Note     string        `json:"note,omitempty"`
	Answer   string        `json:"answer,omitempty"`
	Evidence []LookupProof `json:"evidence,omitempty"`
}

// ReachLink è un collegamento visto nel codice di App e assente in Architettura. Target è l'applicazione del catalogo
// a cui corrisponde With, vuoto se non se ne riconosce una; Added dice che una persona l'ha aggiunto.
type ReachLink struct {
	App    string `json:"app"`
	With   string `json:"with"`
	How    string `json:"how"`
	Target string `json:"target,omitempty"`
	Added  bool   `json:"added,omitempty"`
}

// App restituisce l'applicazione con quell'identificativo, nil se la strada non ci passa.
func (r *Reach) App(id string) *ReachApp {
	if i := slices.IndexFunc(r.Apps, func(a ReachApp) bool { return a.ID == id }); i >= 0 {
		return &r.Apps[i]
	}
	return nil
}

// reachBody scrive l'esito come testo di una fonte, così entra nel quadro e nelle risposte come gli altri.
func (l Lookup) reachBody(say func(string) string) string {
	var b strings.Builder
	b.WriteString(l.Question + "\n\n" + l.Result.Answer + "\n")
	for _, a := range l.Result.Reach.Apps {
		b.WriteString("\n- " + a.Name + ": " + say("discovery.reach."+a.Verdict) + ".")
		if a.Note != "" {
			b.WriteString(" " + a.Note)
		}
	}
	for _, x := range l.Result.Reach.Links {
		if a := l.Result.Reach.App(x.App); a != nil {
			b.WriteString("\n- " + a.Name + " ↔ " + x.With + ": " + x.How + " " + say("discovery.reach.missing"))
		}
	}
	for _, q := range l.Result.Reach.Decide {
		b.WriteString("\n? " + q)
	}
	return b.String()
}

// SaveLookupResult salva ciò che si è visto finora in una ricerca ancora in corso.
func SaveLookupResult(ctx context.Context, tx pgx.Tx, d DueLookup, r LookupResult) error {
	result, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).SaveLookupResult(ctx, discoverysql.SaveLookupResultParams{DiscoveryID: d.DiscoveryID, ID: d.ID, Result: result})
}

// LockReach legge e blocca l'esito di una ricerca finita; ok è falso se non c'è.
func LockReach(ctx context.Context, tx pgx.Tx, id, lookup string) (r LookupResult, ok bool, err error) {
	row, err := discoverysql.New(tx).FinishedReach(ctx, discoverysql.FinishedReachParams{DiscoveryID: id, ID: lookup})
	if errors.Is(err, pgx.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	err = json.Unmarshal(row, &r)
	return r, err == nil && r.Reach != nil, err
}

// SaveReach riscrive l'esito di una ricerca finita, dopo che una persona ha deciso su un collegamento.
func SaveReach(ctx context.Context, tx pgx.Tx, id, lookup string, r LookupResult) error {
	result, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).SaveReach(ctx, discoverysql.SaveReachParams{DiscoveryID: id, ID: lookup, Result: result})
}
