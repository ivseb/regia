package discovery

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
)

// Lookup è una domanda fatta al codice del prodotto, con la risposta quando c'è. SourceID è la fonte in cui la
// risposta è stata salvata.
type Lookup struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Start      []string       `json:"start"`
	Question   string         `json:"question"`
	TopicID    string         `json:"topic_id"`
	Repository string         `json:"repository"`
	Production bool           `json:"production"`
	State      string         `json:"state"`
	Looking    string         `json:"looking,omitempty"`
	Error      string         `json:"error,omitempty"`
	Targets    []LookupTarget `json:"targets"`
	Outcome    string         `json:"outcome"`
	Result     LookupResult   `json:"result"`
	SourceID   string         `json:"source_id"`
	Cost       float64        `json:"cost"`
	Name       string         `json:"name"`
	Asked      time.Time      `json:"asked"`
	Finished   *time.Time     `json:"finished"`
}

// LookupTarget è un repository letto, con il commit. Partial dice che era troppo grande per leggerlo tutto.
type LookupTarget struct {
	Name    string `json:"name"`
	Commit  string `json:"commit"`
	Partial bool   `json:"partial,omitempty"`
}

// LookupResult è la risposta in parole semplici con le prove e ciò che resta incerto.
type LookupResult struct {
	Answer   string        `json:"answer"`
	Evidence []LookupProof `json:"evidence"`
	Unsure   []string      `json:"unsure"`
	Reach    *Reach        `json:"reach,omitempty"`
}

// LookupProof è una riga di codice che sostiene la risposta; URL la apre nel repository.
type LookupProof struct {
	Repo  string `json:"repo"`
	File  string `json:"file"`
	Line  int    `json:"line"`
	Shows string `json:"shows"`
	URL   string `json:"url"`
}

// DueLookup è una domanda da cercare, con la persona a nome della quale si legge.
type DueLookup struct {
	TenantID, DiscoveryID, ID, MemberID string
}

// Body è la risposta come testo di una fonte: la domanda, la risposta, le prove e i dubbi. say traduce una voce del
// catalogo dei testi.
func (l Lookup) Body(say func(string) string) string {
	if l.Result.Reach != nil {
		return l.reachBody(say)
	}
	var b strings.Builder
	b.WriteString(l.Question + "\n\n" + l.Result.Answer)
	for _, e := range l.Result.Evidence {
		b.WriteString("\n- " + e.Shows)
	}
	for _, u := range l.Result.Unsure {
		b.WriteString("\n? " + u)
	}
	return b.String()
}

// AskLookup mette in coda una domanda.
func AskLookup(ctx context.Context, tx pgx.Tx, id string, l Lookup) (string, error) {
	return discoverysql.New(tx).InsertLookup(ctx, discoverysql.InsertLookupParams{DiscoveryID: id, Kind: l.Kind, Start: l.Start, Question: l.Question, TopicID: l.TopicID, Repository: l.Repository, Production: l.Production})
}

// RetryLookup rimette in coda una domanda non riuscita, a nome di chi la richiede.
func RetryLookup(ctx context.Context, tx pgx.Tx, id, lookup string) (bool, error) {
	n, err := discoverysql.New(tx).RetryLookup(ctx, discoverysql.RetryLookupParams{DiscoveryID: id, ID: lookup})
	return n == 1, err
}

// DeleteLookup toglie una domanda senza risposta.
func DeleteLookup(ctx context.Context, tx pgx.Tx, id, lookup string) (bool, error) {
	n, err := discoverysql.New(tx).DeleteLookup(ctx, discoverysql.DeleteLookupParams{DiscoveryID: id, ID: lookup})
	return n == 1, err
}

// OpenLookups conta le domande ancora in corso.
func OpenLookups(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	n, err := discoverysql.New(tx).OpenLookups(ctx, id)
	return int(n), err
}

// Lookups elenca le domande fatte al codice, dalla più recente.
func Lookups(ctx context.Context, tx pgx.Tx, id string) ([]Lookup, error) {
	rows, err := discoverysql.New(tx).Lookups(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Lookup, len(rows))
	for i, r := range rows {
		l := Lookup{ID: r.ID, Kind: r.Kind, Start: r.Start, Question: r.Question, TopicID: r.TopicID, Repository: r.Repository, Production: r.Production, State: r.State, Looking: r.Looking, Error: r.Error,
			Outcome: r.Outcome, SourceID: r.SourceID, Cost: r.Cost, Name: r.Name, Asked: r.Asked.Time, Finished: instant(r.Finished)}
		if err := json.Unmarshal(r.Targets, &l.Targets); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(r.Result, &l.Result); err != nil {
			return nil, err
		}
		out[i] = l
	}
	return out, nil
}

// DueLookups elenca le domande da cercare in tutte le organizzazioni. Va chiamata con la connessione di servizio.
func DueLookups(ctx context.Context, conn discoverysql.DBTX) ([]DueLookup, error) {
	rows, err := discoverysql.New(conn).DueLookups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DueLookup, len(rows))
	for i, r := range rows {
		out[i] = DueLookup{TenantID: r.TenantID, DiscoveryID: r.DiscoveryID, ID: r.ID, MemberID: r.MemberID}
	}
	return out, nil
}

// ClaimLookup prende una domanda e dice quante volte è già stata tentata; pgx.ErrNoRows se l'ha presa un altro.
func ClaimLookup(ctx context.Context, tx pgx.Tx, d DueLookup) (l Lookup, tries int, err error) {
	r, err := discoverysql.New(tx).ClaimLookup(ctx, discoverysql.ClaimLookupParams{DiscoveryID: d.DiscoveryID, ID: d.ID})
	if err != nil {
		return l, 0, err
	}
	l = Lookup{ID: d.ID, Kind: r.Kind, Start: r.Start, Question: r.Question, TopicID: r.TopicID, Repository: r.Repository, Production: r.Production}
	return l, int(r.Tries), json.Unmarshal(r.Result, &l.Result)
}

// KeepLookup rinnova la prenotazione di una ricerca in corso. Va chiamata con la connessione di servizio.
func KeepLookup(ctx context.Context, conn discoverysql.DBTX, d DueLookup) error {
	return discoverysql.New(conn).KeepLookup(ctx, discoverysql.KeepLookupParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, ID: d.ID})
}

// LookupProgress segna che cosa si sta leggendo.
func LookupProgress(ctx context.Context, tx pgx.Tx, d DueLookup, looking string) error {
	return discoverysql.New(tx).LookupProgress(ctx, discoverysql.LookupProgressParams{DiscoveryID: d.DiscoveryID, ID: d.ID, Looking: looking})
}

// FinishLookup salva la risposta, con la fonte in cui è stata scritta.
func FinishLookup(ctx context.Context, tx pgx.Tx, d DueLookup, l Lookup) error {
	targets, err := json.Marshal(l.Targets)
	if err != nil {
		return err
	}
	result, err := json.Marshal(l.Result)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).FinishLookup(ctx, discoverysql.FinishLookupParams{DiscoveryID: d.DiscoveryID, ID: d.ID, Targets: targets, Outcome: l.Outcome, Result: result, SourceID: l.SourceID, Cost: l.Cost})
}

// FailLookup chiude una domanda senza risposta con il motivo. Va chiamata con la connessione di servizio: chi l'ha
// fatta può aver perso l'accesso.
func FailLookup(ctx context.Context, conn discoverysql.DBTX, d DueLookup, reason string, cost float64) error {
	return discoverysql.New(conn).FailLookup(ctx, discoverysql.FailLookupParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, ID: d.ID, Error: reason, Cost: cost})
}

// PauseLookup rimette in attesa una ricerca che non ha trovato il servizio AI. Va chiamata con la connessione di servizio.
func PauseLookup(ctx context.Context, conn discoverysql.DBTX, d DueLookup, reason string) error {
	return discoverysql.New(conn).PauseLookup(ctx, discoverysql.PauseLookupParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, ID: d.ID, Error: reason})
}
