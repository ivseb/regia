package gate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/i18n"
)

// Il gate nei rilasci: per ogni versione di un rilascio, che cosa dice il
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
	// CheckID è opaco e univoco nella richiesta. Non viene salvato né valutato dal gate.
	CheckID     string `json:"check_id,omitempty"`
	Service     string `json:"service,omitempty"`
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
	CheckID     string        `json:"check_id,omitempty"`
	CheckStatus string        `json:"check_status,omitempty"` // evaluated | no_policy | unavailable
	Production  bool          `json:"production"`
	Installed   bool          `json:"installed"`
	Application GateRef       `json:"application"`
	Version     string        `json:"version"`
	Environment string        `json:"environment"`
	Result      string        `json:"result"` // pass | warn | fail
	Blocked     bool          `json:"blocked"`
	Mode        string        `json:"mode"`
	Summary     string        `json:"summary"`
	Reasons     []GateReason  `json:"reasons"`
	Accepted    *GateAccepted `json:"accepted,omitempty"`
	// Recorded: per una versione già installata, la decisione che il gate ha registrato quando è stata installata:
	// una versione in produzione non si valuta «adesso» e non risulta mai «bloccata».
	Recorded *GateRecorded `json:"recorded,omitempty"`
	// Per il rimando alla regola e all'override.
	CanOverride bool `json:"can_override,omitempty"`
}

// ReleaseGates restituisce un esito per ogni check_id. I client precedenti,
// senza identificativo, ricevono ancora soltanto le verifiche valutate.
func (s *Service) ReleaseGates(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []ReleaseGateItem) ([]ReleaseGate, bool, error) {
	if !actor.Has(core.PermRead) {
		return nil, false, engine.ErrForbidden
	}
	const maxChecks = 60
	if len(items) > maxChecks {
		return nil, false, engine.OutOfRange("items", 0, maxChecks, "massimo %d verifiche per richiesta", maxChecks)
	}
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		if it.CheckID == "" {
			continue
		}
		if len(it.CheckID) > 128 || strings.TrimSpace(it.CheckID) != it.CheckID {
			return nil, false, engine.InvalidValue("check_id", "identificativo di verifica non valido")
		}
		if seen[it.CheckID] {
			return nil, false, engine.Duplicate("check_id", "identificativo di verifica ripetuto")
		}
		seen[it.CheckID] = true
	}
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	environments, err := gatesql.New(tx).ActiveEnvironments(ctx)
	if err != nil {
		return nil, false, err
	}
	// Come nella configurazione del gate, il prefisso vale solo per un
	// ambiente ancora assente dal catalogo.
	production := func(name string) bool {
		for _, e := range environments {
			if strings.EqualFold(name, e.Name) {
				return e.IsProduction
			}
		}
		return strings.HasPrefix(strings.ToLower(name), "prod")
	}
	active := func(p *GatePolicy) bool {
		return p != nil && p.Mode != "off" && slices.ContainsFunc(p.Rules, func(r GateRule) bool { return r.Enabled })
	}
	pickEnv := func(want string) string {
		if want != "" {
			return want
		}
		for _, e := range environments {
			if e.IsProduction && active(policyFor(policies, e.Name)) {
				return e.Name
			}
		}
		return ""
	}
	out := []ReleaseGate{}
	for _, it := range items {
		env := pickEnv(strings.TrimSpace(it.Environment))
		skip := func(status string) {
			if it.CheckID != "" {
				out = append(out, ReleaseGate{CheckID: it.CheckID, CheckStatus: status, Version: it.Version, Environment: env, Installed: it.Installed})
			}
		}
		if strings.TrimSpace(it.Application) == "" || strings.TrimSpace(it.Version) == "" {
			skip("unavailable")
			continue
		}
		policy := policyFor(policies, env)
		// Una decisione storica resta consultabile anche se le regole
		// dell'ambiente sono state disattivate in seguito.
		noPolicy := policy == nil || (it.CheckID != "" && !active(policy))
		if env == "" || (noPolicy && (!it.Installed || it.CheckID == "")) {
			skip("no_policy")
			continue
		}
		// Stessa simulazione di Evaluate, con le regole lette una volta per il lotto.
		input := GateInput{Application: it.Application, Service: it.Service, Environment: env, Version: it.Version, Change: it.Change, Prova: true}
		gate, err := s.resolve(ctx, tx, actor, input, policies)
		var o *GateOutcome
		if err == nil {
			o, err = s.evaluate(ctx, tx, actor, gate)
		}
		if err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) || errors.Is(err, engine.ErrNotFound) {
				skip("unavailable")
				continue
			}
			return nil, false, err
		}
		g := ReleaseGate{CheckID: it.CheckID, CheckStatus: "evaluated", Installed: it.Installed, Production: production(env), Application: o.Application, Version: it.Version, Environment: o.Environment, Result: o.Result, Mode: o.Mode,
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
			if g.Recorded, err = s.recordedReleaseDecision(ctx, tx, o.Application.ID, o.Environment, it); err != nil {
				return nil, false, err
			}
			if g.Recorded != nil {
				g.Result = g.Recorded.Outcome
			} else if noPolicy {
				skip("no_policy")
				continue
			}
		}
		g.Accepted = AcceptedBy(o, it.Installed, g.Recorded)
		if g.Blocked && !it.Installed {
			ab, err := s.abilityOf(ctx, tx, actor, policies, o.Application.ID, o)
			if err != nil {
				return nil, false, err
			}
			g.CanOverride = ab.can
		}
		out = append(out, *g.localized(ctx))
	}
	return out, core.CanConfigure(actor), nil
}

// localized traduce motivi e riepilogo nella lingua di chi legge (la stessa del pannello del gate).
func (g *ReleaseGate) localized(ctx context.Context) *ReleaseGate {
	o := &GateOutcome{Reasons: g.Reasons, Summary: g.Summary}
	o.In(i18n.Lang(ctx))
	g.Reasons, g.Summary = o.Reasons, o.Summary
	return g
}

// AcceptedBy: se la versione va avanti senza il via libera pieno del gate, in che modo e chi l'ha accettato.
func AcceptedBy(o *GateOutcome, installed bool, recorded *GateRecorded) *GateAccepted {
	// Una modifica alle regole di oggi non riscrive l'esito di ieri. Usa lo
	// stesso record mostrato dall'interfaccia, senza una seconda lettura.
	if installed {
		switch {
		case recorded == nil:
			return &GateAccepted{How: AcceptedNoDecision}
		case recorded.Overridden:
			// Se mancano i dati della deroga originale si mostra solo l'esito registrato.
			if o.Override == nil || o.Override.DecidedAt == nil || o.Override.DecidedAt.After(recorded.At) {
				return nil
			}
		case recorded.Outcome == "fail":
			return &GateAccepted{How: AcceptedIgnored, At: &recorded.At}
		default:
			return nil
		}
	}
	if o.Overridden && o.Override != nil {
		return &GateAccepted{How: AcceptedOverride, By: o.Override.RequestedBy, ApprovedBy: o.Override.ApprovedBy, At: o.Override.DecidedAt, Reason: o.Override.Reason}
	}
	if !installed && o.RawResult == "fail" && o.Mode == "warn" {
		return &GateAccepted{How: AcceptedWarn}
	}
	return nil
}

// La decisione deve precedere l'ultima installazione riuscita, salvo uno
// scarto fra orologi di dieci minuti. Una verifica puntuale distingue anche
// un rilascio senza change da uno con change. Valgono gli alias dello stesso
// change e le decisioni sull'intera applicazione (service_id nullo).
func (s *Service) recordedReleaseDecision(ctx context.Context, tx pgx.Tx, appID, env string, it ReleaseGateItem) (*GateRecorded, error) {
	var scope *string
	if it.CheckID != "" || it.Change != "" {
		change := plan.NormChange(it.Change)
		scope = &change
	}
	row, err := gatesql.New(tx).RecordedReleaseDecision(ctx, gatesql.RecordedReleaseDecisionParams{
		AppID: appID, Env: env, Version: it.Version, Change: scope, Service: strings.TrimSpace(it.Service)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &GateRecorded{Outcome: row.Outcome, Overridden: row.Overridden, Change: row.ChangeNumber, At: row.DecidedAt}, nil
}
