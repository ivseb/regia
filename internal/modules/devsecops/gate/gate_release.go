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
	if err := validateReleaseItems(items); err != nil {
		return nil, false, err
	}
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	environments, err := gatesql.New(tx).ActiveEnvironments(ctx)
	if err != nil {
		return nil, false, err
	}
	rc := releaseContext{policies: policies, environments: environments}
	out := []ReleaseGate{}
	for _, it := range items {
		env := rc.pickEnv(strings.TrimSpace(it.Environment))
		g, skipStatus, err := s.releaseItemGate(ctx, tx, actor, it, env, rc)
		if err != nil {
			return nil, false, err
		}
		if skipStatus != "" {
			if it.CheckID != "" {
				out = append(out, ReleaseGate{CheckID: it.CheckID, CheckStatus: skipStatus, Version: it.Version, Environment: env, Installed: it.Installed})
			}
			continue
		}
		out = append(out, *g.localized(ctx))
	}
	return out, core.CanConfigure(actor), nil
}

// validateReleaseItems controlla il numero di verifiche e gli identificativi.
func validateReleaseItems(items []ReleaseGateItem) error {
	const maxChecks = 60
	if len(items) > maxChecks {
		return engine.OutOfRange("items", 0, maxChecks, "massimo %d verifiche per richiesta", maxChecks)
	}
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		if it.CheckID == "" {
			continue
		}
		if len(it.CheckID) > 128 || strings.TrimSpace(it.CheckID) != it.CheckID {
			return engine.InvalidValue("check_id", "identificativo di verifica non valido")
		}
		if seen[it.CheckID] {
			return engine.Duplicate("check_id", "identificativo di verifica ripetuto")
		}
		seen[it.CheckID] = true
	}
	return nil
}

// releaseContext tiene le politiche e gli ambienti letti una volta per il lotto.
type releaseContext struct {
	policies     []GatePolicy
	environments []gatesql.ActiveEnvironmentsRow
}

// production dice se l'ambiente è di produzione. Come nella configurazione del
// gate, il prefisso vale solo per un ambiente ancora assente dal catalogo.
func (rc releaseContext) production(name string) bool {
	for _, e := range rc.environments {
		if strings.EqualFold(name, e.Name) {
			return e.IsProduction
		}
	}
	return strings.HasPrefix(strings.ToLower(name), "prod")
}

func activePolicy(p *GatePolicy) bool {
	return p != nil && p.Mode != "off" && slices.ContainsFunc(p.Rules, func(r GateRule) bool { return r.Enabled })
}

func (rc releaseContext) pickEnv(want string) string {
	if want != "" {
		return want
	}
	for _, e := range rc.environments {
		if e.IsProduction && activePolicy(policyFor(rc.policies, e.Name)) {
			return e.Name
		}
	}
	return ""
}

// releaseItemGate valuta una verifica. skipStatus non vuoto indica che la
// verifica si salta con quello stato (e il cancello restituito non si usa).
func (s *Service) releaseItemGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, it ReleaseGateItem, env string, rc releaseContext) (g *ReleaseGate, skipStatus string, err error) {
	if strings.TrimSpace(it.Application) == "" || strings.TrimSpace(it.Version) == "" {
		return nil, "unavailable", nil
	}
	policy := policyFor(rc.policies, env)
	// Una decisione storica resta consultabile anche se le regole
	// dell'ambiente sono state disattivate in seguito.
	noPolicy := policy == nil || (it.CheckID != "" && !activePolicy(policy))
	if env == "" || (noPolicy && (!it.Installed || it.CheckID == "")) {
		return nil, "no_policy", nil
	}
	if it.Installed {
		return s.installedReleaseGate(ctx, tx, actor, it, env, rc)
	}
	o, skipStatus, err := s.evaluateReleaseItem(ctx, tx, actor, it, env, rc)
	if err != nil || skipStatus != "" {
		return nil, skipStatus, err
	}
	g = newReleaseGate(o, it, rc.production(env))
	g.Accepted = AcceptedBy(o, false, nil)
	if g.Blocked {
		ab, err := s.abilityOf(ctx, tx, actor, rc.policies, o.Application.ID, o)
		if err != nil {
			return nil, "", err
		}
		g.CanOverride = ab.can
	}
	return g, "", nil
}

// installedReleaseGate risponde per una versione già installata: non si valuta «adesso» (la finestra di oggi non dice
// nulla su ciò che è già uscito), vale la decisione registrata quando è stata installata. Le regole si rileggono solo
// se la decisione era stata superata, per dire chi ha accettato: con centinaia di componenti costerebbero decine di secondi.
func (s *Service) installedReleaseGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, it ReleaseGateItem, env string, rc releaseContext) (*ReleaseGate, string, error) {
	target, err := s.resolveTarget(ctx, tx, actor, it.input(env))
	if err != nil {
		return skipped(err)
	}
	rec, err := s.recordedReleaseDecision(ctx, tx, target.AppID, target.env, it)
	if err != nil {
		return nil, "", err
	}
	policy := policyFor(rc.policies, target.env)
	if rec == nil && (policy == nil || it.CheckID != "" && !activePolicy(policy)) {
		return nil, "no_policy", nil
	}
	o := &GateOutcome{Application: target.app, Environment: target.env, Mode: "none", Result: "warn"}
	if policy != nil {
		o.Mode = policy.Mode
	}
	if rec != nil {
		if rec.Overridden {
			var skip string
			if o, skip, err = s.evaluateReleaseItem(ctx, tx, actor, it, env, rc); err != nil || skip != "" {
				return nil, skip, err
			}
			o.Reasons = nil
		}
		o.Result = rec.Outcome
	}
	g := newReleaseGate(o, it, rc.production(env))
	g.Blocked, g.Recorded, g.Accepted = false, rec, AcceptedBy(o, true, rec)
	return g, "", nil
}

// input è la domanda al gate per la verifica: una simulazione, non registra niente.
func (it ReleaseGateItem) input(env string) GateInput {
	return GateInput{Application: it.Application, Service: it.Service, Environment: env, Version: it.Version, Change: it.Change, Prova: true}
}

// skipped trasforma una domanda che non si può risolvere o valutare (parametri non validi, elemento mancante) nello
// stato "unavailable"; gli altri errori restano errori.
func skipped(err error) (*ReleaseGate, string, error) {
	var ve *engine.ValidationError
	if errors.As(err, &ve) || errors.Is(err, engine.ErrNotFound) {
		return nil, "unavailable", nil
	}
	return nil, "", err
}

// evaluateReleaseItem simula il cancello per una verifica.
func (s *Service) evaluateReleaseItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, it ReleaseGateItem, env string, rc releaseContext) (o *GateOutcome, skipStatus string, err error) {
	// Stessa simulazione di Evaluate, con le regole lette una volta per il lotto.
	gate, err := s.resolve(ctx, tx, actor, it.input(env), rc.policies)
	if err == nil {
		o, err = s.evaluate(ctx, tx, actor, gate)
	}
	if err != nil {
		_, skipStatus, err = skipped(err)
		return nil, skipStatus, err
	}
	return o, "", nil
}

// newReleaseGate costruisce l'esito di una verifica valutata, con i soli motivi non superati.
func newReleaseGate(o *GateOutcome, it ReleaseGateItem, production bool) *ReleaseGate {
	g := &ReleaseGate{CheckID: it.CheckID, CheckStatus: "evaluated", Installed: it.Installed, Production: production, Application: o.Application, Version: it.Version, Environment: o.Environment, Result: o.Result, Mode: o.Mode,
		Blocked: o.Result == "fail" && !o.Overridden, Summary: o.Summary, Reasons: []GateReason{}}
	for _, r := range o.Reasons {
		if r.Status != "pass" {
			g.Reasons = append(g.Reasons, r)
		}
	}
	return g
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
