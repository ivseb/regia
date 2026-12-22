package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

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
