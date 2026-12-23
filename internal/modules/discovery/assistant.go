package discovery

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// Reading dice a che punto è la lettura di una fonte e quante proposte aspettano una persona.
type Reading struct {
	SourceID string `json:"source_id"`
	Version  int    `json:"version"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Pending  int    `json:"pending"`
	Total    int    `json:"total"`
}

// Suggestion è un punto, una pista o una domanda trovati in una fonte. Name è chi ha deciso.
type Suggestion struct {
	ID       string `json:"id"`
	SourceID string `json:"source_id"`
	Version  int    `json:"version"`
	Kind     string `json:"kind"`
	LeadKind string `json:"lead_kind"`
	TopicID  string `json:"topic_id"`
	// NewTopic è il titolo proposto quando nessuna cosa da capire c'entra.
	NewTopic string `json:"new_topic"`
	Text     string `json:"text"`
	Why      string `json:"why"`
	Quote    string `json:"quote"`
	Moment   string `json:"moment"`
	State    string `json:"state"`
	LeadID   string `json:"lead_id"`
	Rev      int    `json:"rev"`
	Name     string `json:"name"`
}

// AssistantState è l'uso dell'AI in una Discovery: spesa e tetto del mese in dollari, e se legge da sola il materiale nuovo.
type AssistantState struct {
	Reading bool    `json:"reading"`
	Reader  string  `json:"reader"`
	Spent   float64 `json:"spent"`
	Limit   float64 `json:"limit"`
	CanRead bool    `json:"can_read"` // l'organizzazione permette di far leggere il materiale all'AI
}

// AssistantSource è l'ultima versione di una fonte con ciò che serve a leggerla e a citarla.
type AssistantSource struct {
	ID, Title, Kind, Body, People, Area, TopicID, MeetingID string
	Version                                                 int
	Private                                                 bool
	At                                                      time.Time
	HeldAt                                                  *time.Time
}

// DueReading è una fonte da leggere, con la persona a nome della quale si legge.
type DueReading struct {
	TenantID, DiscoveryID, SourceID, MemberID string
	Version, Tries                            int
}

// SourceForAssistant legge l'ultima versione di una fonte visibile alla persona.
func SourceForAssistant(ctx context.Context, tx pgx.Tx, id, source string) (AssistantSource, error) {
	r, err := discoverysql.New(tx).SourceForAssistant(ctx, discoverysql.SourceForAssistantParams{DiscoveryID: id, ID: source})
	return AssistantSource{ID: source, Version: int(r.Version), Title: r.Title, Kind: r.Kind, Body: r.Body, Private: r.Private}, err
}

// SourcesForAssistant legge i testi delle fonti comuni e, se richiesto, delle note personali di chi chiede, dalla più recente.
func SourcesForAssistant(ctx context.Context, tx pgx.Tx, id string, ownNotes bool) ([]AssistantSource, error) {
	rows, err := discoverysql.New(tx).SourcesForAssistant(ctx, discoverysql.SourcesForAssistantParams{DiscoveryID: id, OwnNotes: ownNotes})
	if err != nil {
		return nil, err
	}
	out := make([]AssistantSource, len(rows))
	for i, r := range rows {
		out[i] = AssistantSource{ID: r.ID, Version: int(r.Version), Title: r.Title, Kind: r.Kind, Body: r.Body, Private: r.Private, At: r.At,
			HeldAt: instant(r.HeldAt), People: r.People, Area: r.Area, TopicID: r.TopicID, MeetingID: r.MeetingID}
	}
	slices.SortStableFunc(out, func(a, b AssistantSource) int { return b.At.Compare(a.At) })
	return out, nil
}

// AskReading mette una fonte in coda, anche se è già stata letta; false se è già in coda o in lettura.
func AskReading(ctx context.Context, tx pgx.Tx, id, source string, version int) (bool, error) {
	v, err := sqlval.Int32(version)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).AskReading(ctx, discoverysql.AskReadingParams{DiscoveryID: id, SourceID: source, Version: v})
	return n == 1, err
}

// DueReadings elenca le letture da fare in tutte le organizzazioni: quelle chieste, quelle interrotte e il materiale
// nuovo delle Discovery con la lettura automatica. Va chiamata con la connessione di servizio.
func DueReadings(ctx context.Context, conn discoverysql.DBTX, limit int32) ([]DueReading, error) {
	rows, err := discoverysql.New(conn).DueReadings(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]DueReading, len(rows))
	for i, r := range rows {
		out[i] = DueReading{TenantID: r.TenantID, DiscoveryID: r.DiscoveryID, SourceID: r.SourceID, MemberID: r.MemberID, Version: int(r.Version), Tries: int(r.Tries)}
	}
	return out, nil
}

// AbandonReading chiude una lettura che non si può più fare, con il motivo. Va chiamata con la connessione di servizio.
func AbandonReading(ctx context.Context, conn discoverysql.DBTX, d DueReading, reason string) error {
	v, err := sqlval.Int32(d.Version)
	if err != nil {
		return err
	}
	return discoverysql.New(conn).AbandonReading(ctx, discoverysql.AbandonReadingParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, SourceID: d.SourceID, Version: v, MemberID: d.MemberID, Error: reason})
}

// ClaimReading prende una lettura; false se nel frattempo l'ha presa un altro.
func ClaimReading(ctx context.Context, tx pgx.Tx, d DueReading) (bool, error) {
	v, err := sqlval.Int32(d.Version)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).ClaimReading(ctx, discoverysql.ClaimReadingParams{DiscoveryID: d.DiscoveryID, SourceID: d.SourceID, Version: v})
	return n == 1, err
}

// KeepReading rinnova la prenotazione di una lettura in corso. Va chiamata con la connessione di servizio.
func KeepReading(ctx context.Context, conn discoverysql.DBTX, d DueReading) error {
	v, err := sqlval.Int32(d.Version)
	if err != nil {
		return err
	}
	return discoverysql.New(conn).KeepReading(ctx, discoverysql.KeepReadingParams{TenantID: d.TenantID, DiscoveryID: d.DiscoveryID, SourceID: d.SourceID, Version: v})
}

// FinishReading chiude una lettura: done, failed con il motivo, o asked per riprovare.
func FinishReading(ctx context.Context, tx pgx.Tx, d DueReading, state, reason string) error {
	v, err := sqlval.Int32(d.Version)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).FinishReading(ctx, discoverysql.FinishReadingParams{DiscoveryID: d.DiscoveryID, SourceID: d.SourceID, Version: v, State: state, Error: reason})
}

// PauseReading rimette in attesa una lettura che non ha trovato il servizio AI.
func PauseReading(ctx context.Context, tx pgx.Tx, d DueReading, reason string) error {
	v, err := sqlval.Int32(d.Version)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).PauseReading(ctx, discoverysql.PauseReadingParams{DiscoveryID: d.DiscoveryID, SourceID: d.SourceID, Version: v, Error: reason})
}

// Readings dice per ogni fonte com'è andata l'ultima lettura.
func Readings(ctx context.Context, tx pgx.Tx, id string) ([]Reading, error) {
	rows, err := discoverysql.New(tx).Readings(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Reading, len(rows))
	for i, r := range rows {
		out[i] = Reading{SourceID: r.SourceID, Version: int(r.Version), State: r.State, Error: r.Error, Pending: int(r.Pending), Total: int(r.Total)}
	}
	return out, nil
}

// StoreSuggestions sostituisce le proposte ancora aperte di una fonte con quelle della lettura appena finita; ciò
// che una persona ha già deciso resta.
func StoreSuggestions(ctx context.Context, tx pgx.Tx, id string, found []Suggestion, source string, version int) error {
	v, err := sqlval.Int32(version)
	if err != nil {
		return err
	}
	q := discoverysql.New(tx)
	if err := q.DropPendingSuggestions(ctx, discoverysql.DropPendingSuggestionsParams{DiscoveryID: id, SourceID: source}); err != nil {
		return err
	}
	for i, g := range found {
		position, err := sqlval.Int32(i + 1)
		if err != nil {
			return err
		}
		if err := q.InsertSuggestion(ctx, discoverysql.InsertSuggestionParams{DiscoveryID: id, SourceID: source, Version: v, Position: position, Kind: g.Kind,
			LeadKind: g.LeadKind, TopicID: g.TopicID, NewTopic: g.NewTopic, Text: g.Text, Why: g.Why, Quote: g.Quote, Moment: g.Moment}); err != nil {
			return err
		}
	}
	return nil
}

// Suggestions elenca le proposte di una fonte, o di tutte con source vuoto.
func Suggestions(ctx context.Context, tx pgx.Tx, id, source string, onlyOpen bool) ([]Suggestion, error) {
	rows, err := discoverysql.New(tx).Suggestions(ctx, discoverysql.SuggestionsParams{DiscoveryID: id, SourceID: source, OnlyOpen: onlyOpen})
	if err != nil {
		return nil, err
	}
	out := make([]Suggestion, len(rows))
	for i, r := range rows {
		out[i] = Suggestion{ID: r.ID, SourceID: r.SourceID, Version: int(r.Version), Kind: r.Kind, LeadKind: r.LeadKind, TopicID: r.TopicID, NewTopic: r.NewTopic, Text: r.Text,
			Why: r.Why, Quote: r.Quote, Moment: r.Moment, State: r.State, LeadID: r.LeadID, Rev: int(r.Rev), Name: r.Name}
	}
	return out, nil
}

// Verdict è ciò che una persona decide su una proposta. NewTopic è il titolo di una cosa da capire da creare per lei.
type Verdict struct {
	ID       string `json:"id"`
	Rev      int    `json:"rev"`
	State    string `json:"state"`
	Text     string `json:"text"`
	TopicID  string `json:"topic_id"`
	NewTopic string `json:"new_topic"`
}

// Valid controlla decisione e limiti dei testi.
func (v Verdict) Valid() bool {
	return slices.Contains([]string{"new", "accepted", "discarded"}, v.State) && within(v.Text, 600) && within(v.NewTopic, 160)
}

// LockSuggestion legge una proposta e la tiene ferma fino alla fine della transazione.
func LockSuggestion(ctx context.Context, tx pgx.Tx, id, suggestion string) (Suggestion, error) {
	r, err := discoverysql.New(tx).LockSuggestion(ctx, discoverysql.LockSuggestionParams{DiscoveryID: id, ID: suggestion})
	return Suggestion{ID: r.ID, SourceID: r.SourceID, Version: int(r.Version), Kind: r.Kind, LeadKind: r.LeadKind, TopicID: r.TopicID, NewTopic: r.NewTopic, Text: r.Text,
		Why: r.Why, Quote: r.Quote, State: r.State, LeadID: r.LeadID, Rev: int(r.Rev)}, err
}

// RecordVerdict scrive la decisione su una proposta; false se nel frattempo è cambiata.
func RecordVerdict(ctx context.Context, tx pgx.Tx, id string, g Suggestion) (bool, error) {
	rev, err := sqlval.Int32(g.Rev)
	if err != nil {
		return false, err
	}
	n, err := discoverysql.New(tx).DecideSuggestion(ctx, discoverysql.DecideSuggestionParams{DiscoveryID: id, ID: g.ID, State: g.State, Text: g.Text,
		TopicID: g.TopicID, LeadID: g.LeadID, Rev: rev})
	return n == 1, err
}

// SourceRef è il riferimento «id:versione» con cui un testo cita una fonte.
func SourceRef(source string, version int) string { return source + ":" + strconv.Itoa(version) }

// TopicInUse dice se a una cosa da capire sono già legati piste, materiale, scelte o cose che servono.
func TopicInUse(ctx context.Context, tx pgx.Tx, id, topic string) (bool, error) {
	return discoverysql.New(tx).TopicInUse(ctx, discoverysql.TopicInUseParams{DiscoveryID: id, TopicID: topic})
}

// FindTopic legge una cosa da capire della Discovery.
func FindTopic(ctx context.Context, tx pgx.Tx, id, topic string) (Topic, error) {
	rows, err := discoverysql.New(tx).Topics(ctx, id)
	if err != nil {
		return Topic{}, err
	}
	for _, r := range rows {
		if r.ID == topic {
			return Topic{ID: r.ID, Title: r.Title, Known: r.Known, State: r.State, Cites: r.Cites, Position: int(r.Position), Rev: int(r.Rev)}, nil
		}
	}
	return Topic{}, pgx.ErrNoRows
}

// AddPoint aggiunge una frase in fondo a ciò che si sa, con la fonte da cui viene.
func (t *Topic) AddPoint(text, cite string) {
	if t.Known != "" {
		t.Known += "\n"
	}
	t.Known += text
	if !slices.Contains(t.Cites, cite) {
		t.Cites = append(slices.Clone(t.Cites), cite)
	}
}

// RemovePoint toglie una frase aggiunta in precedenza; false se nel frattempo è stata riscritta.
func (t *Topic) RemovePoint(text string) bool {
	lines := strings.Split(t.Known, "\n")
	i := slices.Index(lines, text)
	if i < 0 {
		return false
	}
	t.Known = strings.TrimSpace(strings.Join(slices.Delete(lines, i, i+1), "\n"))
	return true
}

// SourceStillCited dice se un'altra proposta accettata della stessa fonte sostiene ancora l'argomento.
func SourceStillCited(ctx context.Context, tx pgx.Tx, id string, g Suggestion) (bool, error) {
	return discoverysql.New(tx).SourceStillCited(ctx, discoverysql.SourceStillCitedParams{DiscoveryID: id, TopicID: g.TopicID, SourceID: g.SourceID, ID: g.ID})
}

// LoadAssistant legge spesa, tetto e lettura automatica.
func LoadAssistant(ctx context.Context, tx pgx.Tx, id string) (AssistantState, error) {
	r, err := discoverysql.New(tx).AssistantState(ctx, id)
	return AssistantState{Reading: r.Reading, Reader: r.Reader, Spent: r.Spent, Limit: r.SpendLimit}, err
}

// SetReader accende la lettura automatica a nome di chi chiama, o la spegne.
func SetReader(ctx context.Context, tx pgx.Tx, id string, on bool) error {
	return discoverysql.New(tx).SetReader(ctx, discoverysql.SetReaderParams{ID: id, Reading: on})
}

// SetSpendLimit cambia la spesa massima di un mese, in dollari.
func SetSpendLimit(ctx context.Context, tx pgx.Tx, id string, limit float64) error {
	return discoverysql.New(tx).SetSpendLimit(ctx, discoverysql.SetSpendLimitParams{ID: id, SpendLimit: limit})
}

// AddUse registra il costo di un uso dell'AI.
func AddUse(ctx context.Context, tx pgx.Tx, id, kind string, cost float64, tokens int64) error {
	return discoverysql.New(tx).AddUse(ctx, discoverysql.AddUseParams{DiscoveryID: id, Kind: kind, Cost: cost, Tokens: tokens})
}

// GithubRepositoryIsUnique controlla che il nome corrisponda a un solo archivio di un collegamento GitHub attivo.
func GithubRepositoryIsUnique(ctx context.Context, tx pgx.Tx, repo string) (bool, error) {
	return discoverysql.New(tx).GithubRepositoryIsUnique(ctx, repo)
}

// RelatedVision è un'altra area di lavoro leggibile da tutte le persone dell'area corrente.
type RelatedVision struct {
	ID, Title, Goal, Vision string
}

// RelatedVisions cerca altre aree sugli stessi temi che ogni persona dell'area corrente può già leggere.
func RelatedVisions(ctx context.Context, tx pgx.Tx, id string, topics []string) ([]RelatedVision, error) {
	rows, err := discoverysql.New(tx).RelatedVisions(ctx, discoverysql.RelatedVisionsParams{ID: id, Topics: topics})
	if err != nil {
		return nil, err
	}
	var out []RelatedVision
	for _, r := range rows {
		out = append(out, RelatedVision(r))
	}
	return out, nil
}
