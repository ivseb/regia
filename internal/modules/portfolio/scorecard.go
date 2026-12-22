package portfolio

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Service è il modulo; usa il motore per i fatti delle richieste (valori proposti).
type Service struct {
	eng *engine.Service
}

func New(eng *engine.Service) *Service { return &Service{eng: eng} }

// Definition è il contenuto di una versione della scorecard.
type Definition struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Method      string      `json:"method"`       // per ora solo "weighted"
	ScorerRoles []string    `json:"scorer_roles"` // ruoli sulla richiesta che possono votare
	Criteria    []Criterion `json:"criteria"`
}

// Criterion è un criterio della scorecard.
type Criterion struct {
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Weight      float64 `json:"weight"`
	// Direction: higher_better (più alto è meglio) o lower_better (più alto pesa contro, es. rischio).
	Direction string  `json:"direction"`
	Scale     []Level `json:"scale"`
	// Suggest: valore proposto dalla prima condizione vera sui fatti della richiesta.
	Suggest []Suggestion `json:"suggest,omitempty"`
	// SuggestFact: in alternativa, il valore proposto è quello di un fatto, se è un valore della scala.
	SuggestFact string `json:"suggest_fact,omitempty"`
}

type Level struct {
	Value float64 `json:"value"`
	Label string  `json:"label"`
}

type Suggestion struct {
	When  string  `json:"when"`
	Value float64 `json:"value"`
}

func (c Criterion) bounds() (lo, hi float64) { return c.Scale[0].Value, c.Scale[len(c.Scale)-1].Value }

func (c Criterion) level(v float64) (Level, bool) {
	for _, l := range c.Scale {
		if l.Value == v {
			return l, true
		}
	}
	return Level{}, false
}

// normalized porta il voto in [0, 1] secondo la direzione del criterio.
func (c Criterion) normalized(v float64) float64 {
	lo, hi := c.bounds()
	n := (v - lo) / (hi - lo)
	if c.Direction == "lower_better" {
		n = 1 - n
	}
	return n
}

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// Problem è un errore di validazione della definizione, con il percorso del campo.
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// validateCriterion controlla un criterio (chiave unica, nome, peso, direzione, scala e suggerimenti) e segnala i problemi con add.
func validateCriterion(c *Criterion, p string, seen map[string]bool, add func(path, format string, args ...any)) {
	c.Name = strings.TrimSpace(c.Name)
	if !keyRe.MatchString(c.Key) {
		add(p+".key", "chiave non valida (minuscole, cifre e _)")
	} else if seen[c.Key] {
		add(p+".key", "chiave %q ripetuta", c.Key)
	}
	seen[c.Key] = true
	if c.Name == "" {
		add(p+".name", "il nome è obbligatorio")
	}
	if !(c.Weight > 0) || math.IsInf(c.Weight, 0) {
		add(p+".weight", "il peso deve essere maggiore di zero")
	}
	if c.Direction == "" {
		c.Direction = "higher_better"
	}
	if c.Direction != "higher_better" && c.Direction != "lower_better" {
		add(p+".direction", "direzione non ammessa (higher_better, lower_better)")
	}
	if len(c.Scale) < 2 {
		add(p+".scale", "la scala ha almeno due livelli")
	}
	for j, l := range c.Scale {
		if strings.TrimSpace(l.Label) == "" {
			add(fmt.Sprintf("%s.scale[%d].label", p, j), "ogni livello ha un'etichetta")
		}
		if j > 0 && l.Value <= c.Scale[j-1].Value {
			add(fmt.Sprintf("%s.scale[%d].value", p, j), "i valori della scala vanno in ordine crescente, senza ripetizioni")
		}
	}
	for j, sg := range c.Suggest {
		if _, err := engine.ParseCondition(sg.When); err != nil {
			add(fmt.Sprintf("%s.suggest[%d].when", p, j), "condizione non valida: %v", err)
		}
		if len(c.Scale) >= 2 {
			if _, ok := c.level(sg.Value); !ok {
				add(fmt.Sprintf("%s.suggest[%d].value", p, j), "il valore proposto non è un livello della scala")
			}
		}
	}
	if c.SuggestFact != "" && !keyRe.MatchString(strings.ReplaceAll(c.SuggestFact, ".", "_")) {
		add(p+".suggest_fact", "nome di fatto non valido")
	}
}

func (d *Definition) validate() []Problem {
	var ps []Problem
	add := func(path, format string, args ...any) {
		ps = append(ps, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
	}
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" {
		add("name", "il nome è obbligatorio")
	}
	if d.Method == "" {
		d.Method = "weighted"
	}
	if d.Method != "weighted" {
		add("method", "metodo non ammesso: per ora solo «weighted» (punteggio pesato)")
	}
	if len(d.ScorerRoles) == 0 {
		add("scorer_roles", "indica almeno un ruolo che può votare")
	}
	if len(d.Criteria) == 0 {
		add("criteria", "serve almeno un criterio")
	}
	seen := map[string]bool{}
	for i := range d.Criteria {
		validateCriterion(&d.Criteria[i], fmt.Sprintf("criteria[%d]", i), seen, add)
	}
	return ps
}

// ErrInvalidDefinition accompagna i problemi di validazione.
type InvalidDefinition struct{ Problems []Problem }

func (e *InvalidDefinition) Error() string {
	if len(e.Problems) == 0 {
		return "definizione della scorecard non valida"
	}
	return "definizione della scorecard non valida: " + e.Problems[0].Path + ": " + e.Problems[0].Message
}

// Version è una versione della scorecard.
type Version struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Version     int         `json:"version"`
	Status      string      `json:"status"` // draft | published | superseded
	Type        *string     `json:"type"`   // chiave del tipo valutato
	Notes       string      `json:"notes"`
	CreatedAt   time.Time   `json:"created_at"`
	PublishedAt *time.Time  `json:"published_at"`
	PublishedBy *string     `json:"published_by"`
	Results     int         `json:"results"` // punteggi dati con questa versione
	Definition  *Definition `json:"definition,omitempty"`
}

// versionOf costruisce la versione dalla riga letta: le tre query che la leggono (per chiave, per id, la
// pubblicata di un tipo) restituiscono le stesse colonne, quindi le righe si convertono tra loro.
func versionOf(r portfoliosql.ScorecardVersionByIDRow) (*Version, error) {
	v := &Version{ID: r.ID, Key: r.Key, Version: int(r.Version), Status: r.Status, Type: r.TypeKey, Notes: r.Notes, CreatedAt: r.CreatedAt,
		PublishedAt: r.PublishedAt, PublishedBy: r.PublishedBy, Results: int(r.Results),
		Definition: &Definition{Name: r.Name, Description: r.Description, Method: r.Method, ScorerRoles: r.ScorerRoles}}
	if err := json.Unmarshal(r.Criteria, &v.Definition.Criteria); err != nil {
		return nil, err
	}
	return v, nil
}

// Scorecard è una scorecard con le sue versioni.
type Scorecard struct {
	Key      string     `json:"key"`
	Name     string     `json:"name"`
	Type     *string    `json:"type"`
	Current  *Version   `json:"current"`
	Draft    *Version   `json:"draft"`
	Versions []*Version `json:"versions"` // dalla più recente, senza definizione
	CanEdit  bool       `json:"can_edit"`
}

// Scorecards elenca le scorecard del tenant.
func (s *Service) Scorecards(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Scorecard, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	keys, err := portfoliosql.New(tx).ScorecardKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := []Scorecard{}
	for _, k := range keys {
		sc, err := s.Scorecard(ctx, tx, actor, k)
		if err != nil {
			return nil, err
		}
		out = append(out, *sc)
	}
	return out, nil
}

// Scorecard restituisce una scorecard con versione corrente, bozza e storia delle versioni.
func (s *Service) Scorecard(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Scorecard, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := portfoliosql.New(tx).ScorecardVersionsByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	vs := make([]*Version, 0, len(rows))
	for _, r := range rows {
		v, err := versionOf(portfoliosql.ScorecardVersionByIDRow(r))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	if len(vs) == 0 {
		return nil, engine.ErrNotFound
	}
	sc := &Scorecard{Key: key, Type: vs[0].Type, CanEdit: actor.Has(rbac.PortfolioAdmin), Versions: []*Version{}}
	for _, v := range vs {
		switch v.Status {
		case "published":
			sc.Current = v
		case "draft":
			sc.Draft = v
		}
		light := *v
		light.Definition = nil
		sc.Versions = append(sc.Versions, &light)
	}
	if sc.Current != nil {
		sc.Name = sc.Current.Definition.Name
	} else {
		sc.Name = vs[0].Definition.Name
	}
	return sc, nil
}

func requireAdmin(actor engine.Actor) error {
	if !actor.Has(rbac.PortfolioAdmin) {
		return engine.ErrForbidden
	}
	return nil
}

// validateRoles verifica che i ruoli che votano esistano nel tenant.
func validateRoles(ctx context.Context, tx pgx.Tx, roles []string) []Problem {
	var ps []Problem
	q := portfoliosql.New(tx)
	for i, r := range roles {
		if ok, err := q.ObjectRoleExists(ctx, r); err != nil || !ok {
			ps = append(ps, Problem{Path: fmt.Sprintf("scorer_roles[%d]", i), Message: fmt.Sprintf("ruolo %q inesistente", r)})
		}
	}
	return ps
}

// SaveDraft crea o sostituisce la bozza della scorecard. Una chiave nuova crea una
// nuova scorecard per il tipo indicato (default: business request).
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, def Definition, typeKey, notes string) (*Scorecard, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if !keyRe.MatchString(key) {
		return nil, engine.InvalidValue("key", "chiave della scorecard non valida")
	}
	ps := def.validate()
	ps = append(ps, validateRoles(ctx, tx, def.ScorerRoles)...)
	if len(ps) > 0 {
		return nil, &InvalidDefinition{Problems: ps}
	}
	criteria, _ := json.Marshal(def.Criteria)
	q := portfoliosql.New(tx)
	head, err := q.ScorecardTypeAndMaxVersion(ctx, key)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	typeID, maxVersion := head.TypeID, int(head.MaxVersion)
	if maxVersion == 0 {
		if typeKey == "" {
			typeKey = "business_request"
		}
		id, err := q.ElementTypeID(ctx, typeKey)
		if err != nil {
			return nil, engine.NotFound("type", "type", "tipo di elemento %q inesistente", typeKey)
		}
		typeID = &id
	}
	n, err := q.UpdateScorecardDraft(ctx, portfoliosql.UpdateScorecardDraftParams{Key: key, Name: def.Name, Description: def.Description,
		Method: def.Method, ScorerRoles: def.ScorerRoles, Criteria: criteria, Notes: notes})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		if err := q.InsertScorecardDraft(ctx, portfoliosql.InsertScorecardDraftParams{ID: db.NewID(), Key: key, Version: head.MaxVersion + 1, TypeID: typeID,
			Name: def.Name, Description: def.Description, Method: def.Method, ScorerRoles: def.ScorerRoles, Criteria: criteria, Notes: notes,
			CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
	}
	ev := audit.Event{Action: "scorecard.draft", EntityType: "scorecard", ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	if err := audit.AppendPayload(ctx, tx, ev, scorecardDraftPayload{Key: key, Criteria: len(def.Criteria)}); err != nil {
		return nil, err
	}
	return s.Scorecard(ctx, tx, actor, key)
}

// DiscardDraft scarta la bozza.
func (s *Service) DiscardDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	n, err := portfoliosql.New(tx).DeleteScorecardDraft(ctx, key)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	ev := audit.Event{Action: "scorecard.discard", EntityType: "scorecard", ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	return audit.AppendPayload(ctx, tx, ev, scorecardKeyPayload{Key: key})
}

// Publish pubblica la bozza: diventa la versione corrente, la precedente passa a
// "precedente". I punteggi già dati restano legati alla loro versione.
func (s *Service) Publish(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, notes string) (*Scorecard, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	q := portfoliosql.New(tx)
	draft, err := q.LockScorecardDraft(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.no_draft", "draft", "non c'è una bozza da pubblicare")
	}
	if err != nil {
		return nil, err
	}
	row, err := q.ScorecardVersionByID(ctx, draft.ID)
	if err != nil {
		return nil, err
	}
	v, err := versionOf(row)
	if err != nil {
		return nil, err
	}
	if ps := append(v.Definition.validate(), validateRoles(ctx, tx, v.Definition.ScorerRoles)...); len(ps) > 0 {
		return nil, &InvalidDefinition{Problems: ps}
	}
	if err := q.SupersedePublishedScorecard(ctx, key); err != nil {
		return nil, err
	}
	if notes != "" {
		if err := q.SetScorecardNotes(ctx, portfoliosql.SetScorecardNotesParams{ID: draft.ID, Notes: notes}); err != nil {
			return nil, err
		}
	}
	if err := q.PublishScorecardDraft(ctx, portfoliosql.PublishScorecardDraftParams{ID: draft.ID, PublishedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	ev := audit.Event{Action: "scorecard.publish", EntityType: "scorecard", EntityID: draft.ID, ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	if err := audit.AppendPayload(ctx, tx, ev, scorecardPublishPayload{Key: key, Version: int(draft.Version)}); err != nil {
		return nil, err
	}
	return s.Scorecard(ctx, tx, actor, key)
}

// current è la versione pubblicata della scorecard che valuta il tipo dell'elemento.
func current(ctx context.Context, tx pgx.Tx, typeID string) (*Version, error) {
	row, err := portfoliosql.New(tx).PublishedScorecardForType(ctx, typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return versionOf(portfoliosql.ScorecardVersionByIDRow(row))
}

// Vote è il voto di un criterio.
type Vote struct {
	Value float64 `json:"value"`
	Note  string  `json:"note,omitempty"`
}

// Result è un punteggio registrato.
type Result struct {
	ID        string          `json:"id"`
	Version   int             `json:"version"`
	VersionID string          `json:"version_id"`
	Values    map[string]Vote `json:"values"`
	Total     float64         `json:"total"`
	Comment   string          `json:"comment"`
	ScoredBy  *string         `json:"scored_by"`
	ScoredAt  time.Time       `json:"scored_at"`
}

// Proposal è il valore proposto per un criterio, con il motivo.
type Proposal struct {
	Value  float64 `json:"value"`
	Reason string  `json:"reason"`
}

// Evaluation è la sezione "Valutazione" del dettaglio della richiesta.
type Evaluation struct {
	Scorecard *Version `json:"scorecard"` // versione corrente (con definizione)
	CanScore  bool     `json:"can_score"`
	Score     *float64 `json:"score"` // punteggio corrente (ext_demand.score)
	Current   *Result  `json:"current"`
	// CurrentDefinition: la definizione della versione del punteggio corrente, se diversa dalla corrente.
	CurrentDefinition *Definition         `json:"current_definition,omitempty"`
	Stale             bool                `json:"stale"` // punteggio dato con una versione precedente
	Proposals         map[string]Proposal `json:"proposals"`
	History           []Result            `json:"history"`
	// FactNames: i nomi leggibili dei fatti citati dai motivi delle proposte (chiave → nome), così
	// «proposto 2 da importo: <50k» si legge «da Importo per le soglie minore di 50k».
	FactNames map[string]string `json:"fact_names"`
	// ValueNames: i nomi leggibili dei valori che sono codici, per gli stessi fatti (fatto → valore → nome).
	ValueNames map[string]map[string]string `json:"value_names"`
}

func (s *Service) loadRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ok, err := portfoliosql.New(tx).DemandExists(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// mayScore: l'attore ha sulla richiesta uno dei ruoli che la scorecard ammette al voto.
func mayScore(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, v *Version) (bool, error) {
	if v == nil || el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return false, nil
	}
	ok, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, v.Definition.ScorerRoles)
	return ok || engine.ActsAsAdmin(actor), err // chi amministra valuta d'ufficio (engine/by_admin.go)
}

// loadEvaluationHistory legge lo storico dei punteggi della richiesta e, se l'ultimo è di una versione diversa dalla scorecard corrente, anche la definizione di quella versione.
func loadEvaluationHistory(ctx context.Context, q *portfoliosql.Queries, out *Evaluation, v *Version, elementID string) error {
	results, err := q.ScoreResults(ctx, elementID)
	if err != nil {
		return err
	}
	for _, row := range results {
		r := Result{ID: row.ID, Version: int(row.Version), VersionID: row.VersionID, Total: row.Total, Comment: row.Comment, ScoredBy: row.ScoredBy, ScoredAt: row.ScoredAt}
		if err := json.Unmarshal(row.VoteValues, &r.Values); err != nil {
			return err
		}
		out.History = append(out.History, r)
	}
	if len(out.History) > 0 {
		cur := out.History[0]
		out.Current = &cur
		if v == nil || cur.VersionID != v.ID {
			out.Stale = true
			oldRow, err := q.ScorecardVersionByID(ctx, cur.VersionID)
			if err != nil {
				return err
			}
			old, err := versionOf(oldRow)
			if err != nil {
				return err
			}
			out.CurrentDefinition = old.Definition
		}
	}
	return nil
}

// addProposals aggiunge le proposte di voto ricavate dai fatti della richiesta e i nomi leggibili dei fatti e dei valori usati.
func (s *Service) addProposals(ctx context.Context, tx pgx.Tx, el *engine.Element, v *Version, out *Evaluation) error {
	facts, err := s.eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return err
	}
	for _, c := range v.Definition.Criteria {
		if p, ok := propose(c, facts); ok {
			out.Proposals[c.Key] = p
		}
	}
	if len(out.Proposals) > 0 {
		names, values, err := s.eng.FactAndValueNames(ctx, tx, el.TypeKey)
		if err != nil {
			return err
		}
		for _, p := range out.Proposals {
			keys := []string{strings.ToLower(p.Reason)}
			if c, err := engine.ParseCondition(p.Reason); err == nil && strings.Contains(p.Reason, ":") {
				keys = c.Keys()
			}
			for _, k := range keys {
				if n, ok := names[k]; ok {
					out.FactNames[k] = n
				}
				if v, ok := values[k]; ok {
					out.ValueNames[k] = v
				}
			}
		}
	}
	return nil
}

// Evaluation restituisce scorecard, punteggio corrente, proposte e storia della richiesta.
func (s *Service) Evaluation(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Evaluation, error) {
	el, err := s.loadRequest(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	v, err := current(ctx, tx, el.TypeID)
	if err != nil {
		return nil, err
	}
	out := &Evaluation{Scorecard: v, Proposals: map[string]Proposal{}, History: []Result{}, FactNames: map[string]string{}, ValueNames: map[string]map[string]string{}}
	if out.CanScore, err = mayScore(ctx, tx, actor, el, v); err != nil {
		return nil, err
	}
	q := portfoliosql.New(tx)
	if out.Score, err = q.DemandScore(ctx, el.ID); err != nil {
		return nil, err
	}
	if err := loadEvaluationHistory(ctx, q, out, v, el.ID); err != nil {
		return nil, err
	}
	if v != nil {
		if err := s.addProposals(ctx, tx, el, v, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// propose calcola il valore proposto di un criterio dai fatti della richiesta.
func propose(c Criterion, f engine.Facts) (Proposal, bool) {
	for _, sg := range c.Suggest {
		cond, err := engine.ParseCondition(sg.When)
		if err != nil || cond.Empty() {
			continue
		}
		if cond.Eval(f) {
			return Proposal{Value: sg.Value, Reason: sg.When}, true
		}
	}
	if c.SuggestFact != "" {
		for _, x := range f[strings.ToLower(c.SuggestFact)] {
			if n, ok := x.(float64); ok {
				if _, in := c.level(n); in {
					return Proposal{Value: n, Reason: c.SuggestFact}, true
				}
			}
		}
	}
	return Proposal{}, false
}

// ScoreInput è una valutazione completa: un voto per ogni criterio della versione corrente.
type ScoreInput struct {
	// VersionID: la versione vista da chi vota; se nel frattempo ne è stata pubblicata
	// un'altra la valutazione è rifiutata, così non si mescolano criteri diversi.
	VersionID string          `json:"version_id"`
	Values    map[string]Vote `json:"values"`
	Comment   string          `json:"comment"`
}

// Total calcola il punteggio pesato da 0 a 100 (una cifra decimale).
func Total(def *Definition, values map[string]Vote) (float64, error) {
	var sum, weights float64
	for _, c := range def.Criteria {
		v, ok := values[c.Key]
		if !ok {
			return 0, engine.Required(c.Key, "manca il voto per «%s»", c.Name)
		}
		if _, in := c.level(v.Value); !in {
			lo, hi := c.bounds()
			// I parametri del messaggio sono la mappa che chiede engine.InvalidParams: le chiavi servono ai cataloghi i18n.
			return 0, engine.InvalidParams("validation.portfolio.vote_not_level", c.Key, map[string]any{"name": c.Name, "min": lo, "max": hi}, "il voto per «%s» non è un livello della scala (%g-%g)", c.Name, lo, hi)
		}
		sum += c.Weight * c.normalized(v.Value)
		weights += c.Weight
	}
	if weights == 0 {
		return 0, engine.InvalidCode("validation.portfolio.scorecard_no_criteria", "criteria", "scorecard senza criteri")
	}
	return math.Round(1000*sum/weights) / 10, nil
}

// Score registra una valutazione: nuovo risultato nella storia, punteggio corrente in
// ext_demand.score (il fatto "punteggio"), voce nella storia della richiesta e audit.
func (s *Service) Score(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ScoreInput) (*Result, error) {
	el, err := s.loadRequest(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	v, err := current(ctx, tx, el.TypeID)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, engine.InvalidCode("validation.portfolio.scorecard_unpublished", "scorecard", "nessuna scorecard pubblicata per questo tipo di richiesta")
	}
	ok, err := mayScore(ctx, tx, actor, el, v)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	if own, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, v.Definition.ScorerRoles); err != nil {
		return nil, err
	} else if !own {
		ids, names, err := engine.RoleHolders(ctx, tx, el.ID, v.Definition.ScorerRoles)
		if err != nil {
			return nil, err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "portfolio.score", ElementID: el.ID, Once: true,
			InPlaceOf: engine.InPlaceOfRole(names, "chi valuta la richiesta"), Members: ids}); err != nil {
			return nil, err
		}
	}
	if in.VersionID != "" && in.VersionID != v.ID {
		return nil, engine.InvalidParams("validation.portfolio.scorecard_new_version", "version_id", map[string]any{"version": v.Version}, "nel frattempo è stata pubblicata la versione %d della scorecard: ricarica e rivaluta", v.Version)
	}
	for k := range in.Values {
		if !slices.ContainsFunc(v.Definition.Criteria, func(c Criterion) bool { return c.Key == k }) {
			return nil, engine.NotFound(k, "", "criterio inesistente nella versione %d", v.Version)
		}
	}
	for k, vote := range in.Values {
		vote.Note = strings.TrimSpace(vote.Note)
		if len(vote.Note) > 2000 {
			return nil, engine.TooLong(k, 2000, "nota troppo lunga (massimo 2000 caratteri)")
		}
		in.Values[k] = vote
	}
	total, err := Total(v.Definition, in.Values)
	if err != nil {
		return nil, err
	}
	in.Comment = strings.TrimSpace(in.Comment)
	r, err := s.storeScore(ctx, tx, actor, el, v, in, total)
	if err != nil {
		return nil, err
	}
	ev := audit.Event{Action: "scorecard.score", EntityType: "business_request", EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	return r, audit.AppendPayload(ctx, tx, ev, scorePayload{ResultID: r.ID, ScorecardID: v.ID, Total: total, Version: v.Version})
}

// storeScore scrive il risultato nella storia, aggiorna il punteggio corrente della richiesta (che resta
// bloccata fino alla fine della transazione) e aggiunge la voce alla storia della richiesta.
func (s *Service) storeScore(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, v *Version, in ScoreInput, total float64) (*Result, error) {
	q := portfoliosql.New(tx)
	if err := q.LockDemand(ctx, el.ID); err != nil {
		return nil, err
	}
	prev, err := q.DemandScore(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(in.Values)
	r := &Result{ID: db.NewID(), Version: v.Version, VersionID: v.ID, Values: in.Values, Total: total, Comment: in.Comment}
	if r.ScoredAt, err = q.InsertScoreResult(ctx, portfoliosql.InsertScoreResultParams{ID: r.ID, ElementID: el.ID, ScorecardID: v.ID, VoteValues: raw,
		Total: total, Comment: in.Comment, ScoredBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := q.SetDemandScore(ctx, portfoliosql.SetDemandScoreParams{ElementID: el.ID, Score: &total, ScorecardID: v.ID, ScoredAt: r.ScoredAt}); err != nil {
		return nil, err
	}
	name, err := q.MemberDisplayName(ctx, actor.MemberID)
	if err == nil {
		r.ScoredBy = &name
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// removed resta nil (nessun valore, non un oggetto vuoto) quando la richiesta non aveva un punteggio.
	var removed any
	if prev != nil {
		removed = scoreRemoved{Total: *prev}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "score", v.Key, scoreAdded{Comment: in.Comment, Total: total, Version: v.Version}, removed); err != nil {
		return nil, err
	}
	return r, nil
}
