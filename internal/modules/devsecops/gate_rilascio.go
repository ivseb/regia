package devsecops

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
)

// Il gate nei rilasci (verifica di usabilità K12 e L31): per ogni versione di un rilascio, che cosa dice il
// gate dell'ambiente di produzione e, se la versione va avanti senza qualcosa che mancava, chi ha accettato di
// andare avanti (un override, il gate in avviso, la pipeline che non ha atteso).

// Come si è andati avanti senza il via libera del gate.
const (
	AcceptedOverride   = "override"    // un override approvato
	AcceptedWarn       = "warn"        // il gate dell'ambiente avvisa soltanto: non blocca
	AcceptedIgnored    = "ignored"     // il gate aveva detto no e la pipeline ha installato lo stesso
	AcceptedNoDecision = "no_decision" // la pipeline ha installato senza chiedere il gate
)

// ReleaseGateItem è una versione di cui si chiede lo stato del gate.
type ReleaseGateItem struct {
	Application string `json:"application"` // chiave o codice
	Version     string `json:"version"`
	Change      string `json:"change"`
	// Environment: l'ambiente di produzione (vuoto: il primo con regole).
	Environment string `json:"environment"`
	// Installed: la versione gira già nell'ambiente.
	Installed bool `json:"installed"`
}

// GateAccepted dice chi ha accettato di andare avanti e in che modo.
type GateAccepted struct {
	How        string     `json:"how"`
	By         string     `json:"by,omitempty"`
	ApprovedBy []string   `json:"approved_by,omitempty"`
	At         *time.Time `json:"at,omitempty"`
	Reason     string     `json:"reason,omitempty"`
}

// GateRecorded è la decisione registrata per una versione già installata: che cosa aveva risposto il gate, per quale
// change, e quando la versione è stata installata (o, senza deploy noto, quando il gate ha risposto).
type GateRecorded struct {
	Outcome    string    `json:"outcome"` // pass | warn | fail
	Overridden bool      `json:"overridden,omitempty"`
	Change     string    `json:"change,omitempty"`
	At         time.Time `json:"at"`
}

// ReleaseGate è lo stato del gate di una versione nell'ambiente di produzione.
type ReleaseGate struct {
	Application GateRef       `json:"application"`
	Version     string        `json:"version"`
	Environment string        `json:"environment"`
	Result      string        `json:"result"` // pass | warn | fail
	Blocked     bool          `json:"blocked"`
	Mode        string        `json:"mode"`
	Summary     string        `json:"summary"`
	Reasons     []GateReason  `json:"reasons"`
	Accepted    *GateAccepted `json:"accepted,omitempty"`
	// Recorded: per una versione già installata, la decisione che il gate ha registrato quando è stata installata
	// (L28): una versione in produzione non si valuta «adesso» e non risulta mai «bloccata».
	Recorded *GateRecorded `json:"recorded,omitempty"`
	// Per il rimando alla regola e all'override.
	CanOverride bool `json:"can_override,omitempty"`
}

// ReleaseGates risponde per un elenco di versioni (al massimo 60), nell'ordine dato; salta le versioni
// che il gate lascia passare perché l'ambiente non ha regole.
func (s *Service) ReleaseGates(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []ReleaseGateItem) ([]ReleaseGate, bool, error) {
	if !actor.Has(PermRead) {
		return nil, false, engine.ErrForbidden
	}
	if len(items) > 60 {
		items = items[:60]
	}
	policies, err := loadPolicies(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, "select name from environments where is_production and not ignored order by ordinal, name")
	if err != nil {
		return nil, false, err
	}
	prod, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, false, err
	}
	pickEnv := func(want string) string {
		if want != "" {
			return want
		}
		for _, e := range prod {
			if policyFor(policies, e) != nil {
				return e
			}
		}
		return ""
	}
	out := []ReleaseGate{}
	for _, it := range items {
		env := pickEnv(strings.TrimSpace(it.Environment))
		if env == "" || strings.TrimSpace(it.Application) == "" || strings.TrimSpace(it.Version) == "" || policyFor(policies, env) == nil {
			continue
		}
		o, err := s.Evaluate(ctx, tx, actor, GateInput{Application: it.Application, Environment: env, Version: it.Version, Change: it.Change, Prova: true}, nil)
		if err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) || errors.Is(err, engine.ErrNotFound) {
				continue
			}
			return nil, false, err
		}
		g := ReleaseGate{Application: o.Application, Version: it.Version, Environment: o.Environment, Result: o.Result, Mode: o.Mode,
			Blocked: o.Result == "fail" && !o.Overridden, Summary: o.Summary, Reasons: []GateReason{}}
		for _, r := range o.Reasons {
			if r.Status != "pass" {
				g.Reasons = append(g.Reasons, r)
			}
		}
		if it.Installed {
			// Già in produzione: non si valuta «adesso» (la finestra di oggi non dice nulla su ciò che è già uscito).
			// Vale la decisione registrata quando è stata installata; se non c'è, lo dice «accepted».
			g.Blocked, g.Reasons = false, []GateReason{}
			if g.Recorded, err = s.recordedDecision(ctx, tx, o.Application.ID, o.Environment, it.Version); err != nil {
				return nil, false, err
			}
			if g.Recorded != nil {
				g.Result = g.Recorded.Outcome
			}
		}
		if g.Accepted, err = s.acceptedBy(ctx, tx, o, it); err != nil {
			return nil, false, err
		}
		if g.Blocked && !it.Installed {
			ab, err := s.abilityOf(ctx, tx, actor, policies, o.Application.ID, o)
			if err != nil {
				return nil, false, err
			}
			g.CanOverride = ab.can
		}
		out = append(out, *g.localized(ctx))
	}
	return out, CanConfigure(actor), nil
}

// localized traduce motivi e riepilogo nella lingua di chi legge (la stessa del pannello del gate).
func (g *ReleaseGate) localized(ctx context.Context) *ReleaseGate {
	o := &GateOutcome{Reasons: g.Reasons, Summary: g.Summary}
	o.In(i18n.Lang(ctx))
	g.Reasons, g.Summary = o.Reasons, o.Summary
	return g
}

// acceptedBy: se la versione va avanti senza il via libera pieno del gate, in che modo e chi l'ha accettato.
func (s *Service) acceptedBy(ctx context.Context, tx pgx.Tx, o *GateOutcome, it ReleaseGateItem) (*GateAccepted, error) {
	if o.Overridden && o.Override != nil {
		return &GateAccepted{How: AcceptedOverride, By: o.Override.RequestedBy, ApprovedBy: o.Override.ApprovedBy, At: o.Override.DecidedAt, Reason: o.Override.Reason}, nil
	}
	if o.RawResult == "fail" && o.Mode == "warn" {
		return &GateAccepted{How: AcceptedWarn}, nil
	}
	if !it.Installed {
		return nil, nil
	}
	// Già in esercizio: la pipeline ha chiesto il gate prima di installare? E che cosa ha risposto?
	var outcome string
	var overridden bool
	var at time.Time
	err := tx.QueryRow(ctx, `select outcome, overridden, created_at from gate_decisions g
		where `+decisionAtInstall+` order by created_at desc limit 1`, o.Application.ID, o.Environment, it.Version).Scan(&outcome, &overridden, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return &GateAccepted{How: AcceptedNoDecision}, nil
	}
	if err != nil {
		return nil, err
	}
	if outcome == "fail" && !overridden {
		return &GateAccepted{How: AcceptedIgnored, At: &at}, nil
	}
	return nil, nil
}

// decisionAtInstall sceglie le decisioni del gate ($1 applicazione, $2 ambiente, $3 versione) prese prima dell'ultima
// installazione riuscita, con qualche minuto di scarto tra gli orologi: una domanda fatta dopo non dice niente su come
// la versione è uscita. Senza installazione nota valgono tutte.
const decisionAtInstall = `g.application_element_id::text = $1 and lower(g.environment) = lower($2) and lower(g.version) = lower($3)
	and g.created_at <= coalesce((select max(d.started_at) + interval '10 minutes' from deployments_live d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.application_element_id = g.application_element_id and lower(e.name) = lower($2) and lower(d.version) = lower($3) and d.status = 'succeeded'), 'infinity'::timestamptz)`

// recordedDecision è l'ultima decisione registrata dal gate per la versione nell'ambiente, con l'istante dell'ultima
// installazione riuscita se c'è. Nessuna decisione: nil.
func (s *Service) recordedDecision(ctx context.Context, tx pgx.Tx, appID, env, version string) (*GateRecorded, error) {
	var r GateRecorded
	var change *string
	err := tx.QueryRow(ctx, `select outcome, overridden, change_number, created_at from gate_decisions g
		where `+decisionAtInstall+` order by created_at desc limit 1`, appID, env, version).Scan(&r.Outcome, &r.Overridden, &change, &r.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if change != nil {
		r.Change = *change
	}
	var started time.Time
	err = tx.QueryRow(ctx, `select d.started_at from deployments_live d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.application_element_id::text = $1 and lower(e.name) = lower($2) and lower(d.version) = lower($3) and d.status = 'succeeded'
		order by d.started_at desc limit 1`, appID, env, version).Scan(&started)
	if err == nil {
		r.At = started
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return &r, nil
}
