package gate

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/sqlval"
)

// Valutazione del gate di rilascio. Una chiamata della pipeline (o l'anteprima dell'editor)
// dà un esito pass, warn o fail con i motivi, uno per regola.

// GateInput è la domanda della pipeline: dove si vuole rilasciare e che cosa.
type GateInput struct {
	Digest      string `json:"digest,omitempty"`
	Application string `json:"application"` // codice, chiave o id; si può omettere se c'è il servizio associato
	Service     string `json:"service"`     // nome del servizio (facoltativo)
	Environment string `json:"environment"`
	Change      string `json:"change"`  // numero di change (CHG0045120) o chiave della richiesta
	Request     string `json:"request"` // chiave della richiesta di Regia (DEM-12)
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	// At: l'istante da simulare («passerà giovedì sera?»). Solo l'anteprima e la richiesta di override dalla
	// simulazione lo impostano; la pipeline valuta sempre l'istante della chiamata.
	At *time.Time `json:"-"`
	// Prova: è una simulazione (pannello, anteprima): senza change dichiarato vale quello dell'ultimo deploy
	// della stessa versione. La pipeline non lo imposta: per lei un change non dichiarato resta non dichiarato.
	Prova bool `json:"-"`
}

// GateRef è un elemento citato nell'esito, con il suo indirizzo.
type GateRef struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Code  string `json:"code,omitempty"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// GateReason è il motivo di una regola.
type GateReason struct {
	Rule       string `json:"rule"` // id della regola
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Status     string `json:"status"`           // pass | warn | fail
	Message    string `json:"message"`          // la frase che si legge: che cosa manca e quanto
	Detail     string `json:"detail,omitempty"` // i nomi e i codici dietro la frase, per chi deve sistemarli
	URL        string `json:"url,omitempty"`
	Overridden bool   `json:"overridden,omitempty"`
}

// GateOutcome è la risposta del gate.
type GateOutcome struct {
	Result      string       `json:"result"`     // pass | warn | fail
	RawResult   string       `json:"raw_result"` // prima della modalità dell'ambiente e dell'override
	Mode        string       `json:"mode"`       // off | warn | block | none (nessuna regola)
	Environment string       `json:"environment"`
	Application GateRef      `json:"application"`
	Request     *GateRef     `json:"request,omitempty"`
	Service     string       `json:"service,omitempty"`
	Version     string       `json:"version,omitempty"`
	Reasons     []GateReason `json:"reasons"`
	Summary     string       `json:"summary"`
	Overridden  bool         `json:"overridden,omitempty"`
	Override    *OverrideRef `json:"override,omitempty"`
	DecisionID  string       `json:"decision_id,omitempty"`
	URL         string       `json:"url"`
	CheckedAt   time.Time    `json:"checked_at"`
}

// OverrideRef è l'override che ha superato (o che si può chiedere per) la decisione.
type OverrideRef struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	Reason    string     `json:"reason"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	// Chi l'ha chiesto, chi l'ha approvato e quando: «chi ha accettato di andare avanti».
	RequestedBy string     `json:"requested_by,omitempty"`
	ApprovedBy  []string   `json:"approved_by,omitempty"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
}

// Link compone l'indirizzo assoluto di un percorso dell'interfaccia con l'URL pubblico
// dell'istanza; senza URL pubblico restituisce il percorso così com'è.
func (s *Service) Link(path string) string {
	if s.PublicURL == "" {
		return path
	}
	return strings.TrimRight(s.PublicURL, "/") + path
}

func (s *Service) elementLink(key, tab string) string {
	p := "/e/" + key
	if tab != "" {
		p += "?tab=" + tab
	}
	return s.Link(p)
}

// GateCtx è il contesto di una valutazione del cancello: applicazione, richiesta, servizi, ambiente e
// politica già risolti, condivisi da tutte le regole. Si costruisce una volta per domanda.
type GateCtx struct {
	overrideScope string
	evidence      []string
	in            GateInput
	AppID         string
	app           GateRef
	reqID         string
	req           *GateRef
	reqEl         *engine.Element
	appEl         *engine.Element
	svcIDs        []string
	svcName       map[string]string
	policy        *GatePolicy
	env           string
	now           time.Time
}

func (s *Service) elementRefByID(ctx context.Context, tx pgx.Tx, id string) (GateRef, error) {
	row, err := gatesql.New(tx).ElementRefByID(ctx, id)
	var g GateRef
	if err != nil {
		return g, err
	}
	g = GateRef{ID: row.ID, Key: row.Ref, Title: row.Title, Code: sqlval.Deref(row.Code)}
	typeKey := row.Key
	// Applicazione e richiesta si aprono sul gate; un change sulla sua scheda (la finestra e l'autorizzazione stanno lì).
	tab := "gate"
	if typeKey == "change" {
		tab = "details"
	}
	g.URL = s.elementLinkOf(typeKey, g.Key, tab)
	return g, nil
}

// resolveTarget trova applicazione e servizio della domanda, senza cercare la richiesta né le regole.
func (s *Service) resolveTarget(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput) (*GateCtx, error) {
	g := &GateCtx{in: in, now: s.NowUTC(), svcName: map[string]string{}}
	if in.At != nil {
		g.now = in.At.UTC()
	}
	if err := g.normalizeInput(in); err != nil {
		return nil, err
	}
	svcApp, err := s.resolveService(ctx, tx, g)
	if err != nil {
		return nil, err
	}
	if err := s.resolveApplication(ctx, tx, actor, g, svcApp); err != nil {
		return nil, err
	}
	if g.appEl, err = s.Eng.Get(ctx, tx, readerOnly(actor), g.AppID); err != nil {
		return nil, err
	}
	g.app, err = s.elementRefByID(ctx, tx, g.AppID)
	return g, err
}

// readerOnly è chi chiede, con la sola lettura: la visibilità resta la sua.
func readerOnly(actor engine.Actor) engine.Actor {
	return engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}
}

// resolve risolve applicazione, richiesta e servizi della domanda.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput, policies []GatePolicy) (*GateCtx, error) {
	g, err := s.resolveTarget(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	if err := s.resolvePipelineServices(ctx, tx, g); err != nil {
		return nil, err
	}
	if err := s.resolveRequest(ctx, tx, g); err != nil {
		return nil, err
	}
	if g.reqID != "" {
		ref, err := s.elementRefByID(ctx, tx, g.reqID)
		if err != nil {
			return nil, err
		}
		if actor.OnlyApplication != "" { // la richiesta può essere di altri: alla pipeline basta la chiave
			ref.Title = ""
		}
		g.req = &ref
		if g.reqEl, err = s.Eng.Get(ctx, tx, readerOnly(actor), g.reqID); err != nil {
			return nil, err
		}
	}
	g.policy = policyFor(policies, g.env)
	return g, nil
}

// normalizeInput normalizza e valida ambiente, impronta e testi liberi della domanda.
func (g *GateCtx) normalizeInput(in GateInput) error {
	g.in.Environment = core.NormEnv(in.Environment)
	g.in.Digest = strings.ToLower(strings.TrimSpace(in.Digest))
	if g.in.Digest != "" {
		b, e := hex.DecodeString(strings.TrimPrefix(g.in.Digest, "sha256:"))
		if e != nil || len(b) != 32 || !strings.HasPrefix(g.in.Digest, "sha256:") {
			return engine.InvalidValue("digest", "indica sha256 seguito da due punti e 64 cifre esadecimali")
		}
	}
	g.env = g.in.Environment
	if g.env == "" {
		return engine.Required("environment", "indica l'ambiente di destinazione")
	}
	g.in.Service, g.in.Version, g.in.Commit = core.Clip(in.Service, 200), core.Clip(in.Version, 200), core.Clip(in.Commit, 80)
	g.in.Application, g.in.Change, g.in.Request = core.Clip(in.Application, 200), core.Clip(in.Change, 120), core.Clip(in.Request, 120)
	return nil
}

// resolveService risolve il servizio indicato e restituisce l'applicazione a cui è associato.
func (s *Service) resolveService(ctx context.Context, tx pgx.Tx, g *GateCtx) (string, error) {
	if g.in.Service == "" {
		return "", nil
	}
	svc, err := gatesql.New(tx).ServiceByName(ctx, g.in.Service)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidValue("service", "servizio sconosciuto: %s", g.in.Service)
	}
	if err != nil {
		return "", err
	}
	g.svcIDs, g.svcName[svc.ID] = []string{svc.ID}, g.in.Service
	return sqlval.Deref(svc.ApplicationElementID), nil
}

// resolveApplication determina l'applicazione dalla domanda o, in sua assenza, dal servizio.
func (s *Service) resolveApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, g *GateCtx, svcApp string) error {
	if err := s.declaredApplication(ctx, tx, g, svcApp, actor.OnlyApplication); err != nil {
		return err
	}
	if actor.OnlyApplication != "" && g.AppID != actor.OnlyApplication {
		return engine.ErrForbidden
	}
	return nil
}

// declaredApplication: fallback è l'applicazione della chiave, se la domanda non ne nomina una.
func (s *Service) declaredApplication(ctx context.Context, tx pgx.Tx, g *GateCtx, svcApp, fallback string) error {
	if g.in.Application != "" {
		id, err := deploy.AppByRef(ctx, tx, g.in.Application)
		if err != nil {
			return err
		}
		if id == "" {
			return engine.InvalidValue("application", "applicazione sconosciuta: %s", g.in.Application)
		}
		g.AppID = id
		if svcApp != "" && svcApp != id {
			return engine.InvalidParams("validation.devsecops.service_other_app", "service", map[string]any{"service": g.in.Service}, "il servizio %s è associato a un'altra applicazione", g.in.Service)
		}
	} else if svcApp != "" {
		g.AppID = svcApp
	}
	if g.AppID == "" {
		g.AppID = fallback
	}
	if g.AppID == "" {
		return engine.Required("application", "indica l'applicazione (codice del catalogo o chiave), oppure un servizio già associato")
	}
	return nil
}

// resolvePipelineServices usa i servizi dell'applicazione sulla pipeline, se non indicato.
func (s *Service) resolvePipelineServices(ctx context.Context, tx pgx.Tx, g *GateCtx) error {
	if len(g.svcIDs) != 0 {
		return nil
	}
	services, err := gatesql.New(tx).PipelineServices(ctx, g.AppID)
	if err != nil {
		return err
	}
	for _, sv := range services {
		g.svcIDs = append(g.svcIDs, sv.ID)
		g.svcName[sv.ID] = sv.Name
	}
	return nil
}

// resolveRequest trova la richiesta: dalla chiave, dal numero di change o dal campo configurato.
func (s *Service) resolveRequest(ctx context.Context, tx pgx.Tx, g *GateCtx) error {
	switch {
	case g.in.Request != "":
		id, err := plan.RequestByRef(ctx, tx, g.in.Request)
		if err != nil {
			return err
		}
		if id == "" {
			return engine.InvalidValue("request", "richiesta sconosciuta: %s", g.in.Request)
		}
		g.reqID = id
	case g.in.Change != "":
		id, err := s.requestOfChange(ctx, tx, g.in.Change)
		if err != nil {
			return err
		}
		g.reqID = id
	default:
		// La pipeline non dice il change: vale quello del rilascio pianificato (plans.go).
		n, err := plan.PlannedChange(ctx, tx, g.AppID, g.svcIDs, g.in.Version, g.env)
		if err != nil {
			return err
		}
		if n == "" && g.in.Prova {
			if n, err = deployedChange(ctx, tx, g.AppID, g.svcIDs, g.in.Version, g.env); err != nil {
				return err
			}
		}
		if n != "" {
			g.in.Change = n
			if g.reqID, err = s.requestOfChange(ctx, tx, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// requestOfChange trova la richiesta di un numero di change: un change già noto, la chiave di
// una richiesta o il campo configurato nelle impostazioni.
func (s *Service) requestOfChange(ctx context.Context, tx pgx.Tx, number string) (string, error) {
	n := plan.NormChange(number)
	id, err := gatesql.New(tx).RequestOfChange(ctx, n)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if id != nil {
		return *id, nil
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return "", err
	}
	rid, _, err := deploy.MatchRequest(ctx, tx, []string{n, number}, st.ChangeField)
	return rid, err
}

func rank(st string) int {
	switch st {
	case "fail":
		return 2
	case "warn":
		return 1
	}
	return 0
}

// Reason costruisce l'esito di una regola. Una regola impostata a «avvisa» declassa il fallimento a
// avviso; senza etichetta propria usa quella del tipo di regola.
func (g *GateCtx) Reason(r GateRule, status, msg, link string) GateReason {
	if status == "fail" && r.Level == "warn" {
		status = "warn"
	}
	label := r.Label
	if label == "" {
		label = RuleLabel(r.Kind)
	}
	return GateReason{Rule: r.ID, Kind: r.Kind, Label: label, Status: status, Message: msg, URL: link}
}

// RuleLabel è il nome leggibile del tipo di regola.
func RuleLabel(kind string) string {
	switch kind {
	case RuleRequirements:
		return "Requisiti di progetto"
	case RuleVulnerabilities:
		return "Vulnerabilità"
	case RuleChangeApproved:
		return "Change autorizzato"
	case RuleWindow:
		return "Finestra di rilascio"
	case RuleChecks:
		return "Controlli della pipeline"
	case RuleTests:
		return "Test del change"
	case RuleCodeQuality:
		return "Qualità del codice"
	case RuleAcceptance:
		return "UAT firmato"
	case RuleCodeFindings:
		return "Rilievi del codice"
	case RuleSectest:
		return "Test di sicurezza fatto"
	case RuleCondition:
		return "Condizione"
	}
	return kind
}

// Evaluate valuta il gate. policy != nil sostituisce quella salvata (anteprima di una bozza).
// Non scrive nulla: la registrazione è di Decide.
func (s *Service) Evaluate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput, draft *GatePolicy) (*GateOutcome, error) {
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	g, err := s.resolve(ctx, tx, actor, in, policies)
	if err != nil {
		return nil, err
	}
	if draft != nil {
		d := *draft
		g.policy = &d
	}
	return s.evaluate(ctx, tx, actor, g)
}

func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, actor engine.Actor, g *GateCtx) (*GateOutcome, error) {
	out := &GateOutcome{Environment: g.env, Application: g.app, Request: g.req, Version: g.in.Version, Reasons: []GateReason{},
		CheckedAt: g.now.Truncate(time.Second), URL: s.elementLinkOf("application", g.app.Key, "gate"), Mode: "none", Result: "pass", RawResult: "pass"}
	if g.in.Service != "" {
		out.Service = g.in.Service
	}
	if g.policy == nil {
		out.Reasons = append(out.Reasons, GateReason{Kind: "policy", Label: "Regole dell'ambiente", Status: "pass",
			Message: fmt.Sprintf("Nessuna regola configurata per l'ambiente %s: il gate lascia passare.", g.env), URL: s.Link("/settings/gate")})
		out.Summary = out.Reasons[0].Message
		return out, nil
	}
	out.Mode = g.policy.Mode
	if g.policy.Mode == "off" {
		out.Reasons = append(out.Reasons, GateReason{Kind: "policy", Label: "Regole dell'ambiente", Status: "pass",
			Message: fmt.Sprintf("Il gate è spento per l'ambiente %s.", g.env), URL: s.Link("/settings/gate")})
		out.Summary = out.Reasons[0].Message
		return out, nil
	}
	sys := engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}
	for _, r := range g.policy.Rules {
		if !r.Enabled {
			continue
		}
		rs, err := s.runRule(ctx, tx, sys, g, r)
		if err != nil {
			return nil, err
		}
		out.Reasons = append(out.Reasons, rs...)
	}
	raw := 0
	for _, r := range out.Reasons {
		raw = max(raw, rank(r.Status))
	}
	out.RawResult = []string{"pass", "warn", "fail"}[raw]
	out.Result = out.RawResult
	if out.Result == "fail" && g.policy.Mode == "warn" {
		out.Result = "warn"
	}
	if out.Result == "fail" {
		if err := s.applyOverride(ctx, tx, g, out); err != nil {
			return nil, err
		}
	}
	out.Summary = summarize(out, g.policy.Mode)
	return out, nil
}

// runRule valuta una regola abilitata secondo il suo tipo.
func (s *Service) runRule(ctx context.Context, tx pgx.Tx, sys engine.Actor, g *GateCtx, r GateRule) ([]GateReason, error) {
	switch r.Kind {
	case RuleRequirements:
		return s.ruleRequirements(ctx, tx, sys, g, r)
	case RuleVulnerabilities:
		return s.ruleVulnerabilities(ctx, tx, g, r)
	case RuleChangeApproved:
		return s.ruleChange(ctx, tx, g, r)
	case RuleWindow:
		return s.ruleWindow(ctx, tx, g, r)
	case RuleChecks:
		return s.ruleChecks(ctx, tx, g, r)
	case RuleTests:
		return s.RuleTests(ctx, tx, g, r)
	case RuleCodeQuality:
		return s.ruleQuality(ctx, tx, g, r)
	case RuleAcceptance:
		return s.ruleAcceptance(ctx, tx, g, r)
	case RuleCodeFindings:
		return s.ruleCodeFindings(ctx, tx, g, r)
	case RuleSectest:
		return s.ruleSectest(ctx, tx, g, r)
	case RuleCondition:
		return s.ruleCondition(ctx, tx, g, r)
	}
	return nil, nil
}

// applyOverride sigilla l'esito e, se c'è un override attivo, lo fa passare marcando i motivi superati.
func (s *Service) applyOverride(ctx context.Context, tx pgx.Tx, g *GateCtx, out *GateOutcome) error {
	if err := g.seal(ctx, tx, out); err != nil {
		return err
	}
	ov, err := s.activeOverride(ctx, tx, g)
	if err != nil {
		return err
	}
	if ov != nil {
		out.Result, out.Overridden, out.Override = "pass", true, ov
		for i := range out.Reasons {
			if out.Reasons[i].Status == "fail" {
				out.Reasons[i].Overridden = true
			}
		}
	}
	return nil
}

func summarize(o *GateOutcome, mode string) string {
	bad := 0
	for _, r := range o.Reasons {
		if r.Status != "pass" {
			bad++
		}
	}
	switch {
	case o.Overridden:
		return fmt.Sprintf("Superato con un override approvato (%s).", unmetRules(bad))
	case o.Result == "pass":
		return fmt.Sprintf("Tutte le regole dell'ambiente %s sono soddisfatte.", o.Environment)
	case o.Result == "warn" && mode == "warn" && o.RawResult == "fail":
		return fmt.Sprintf("%s: il gate è in modalità avviso e non blocca.", capFirst(unmetRules(bad)))
	case o.Result == "warn":
		if bad == 1 {
			return "1 regola con un avviso: il rilascio può procedere."
		}
		return fmt.Sprintf("%d regole con un avviso: il rilascio può procedere.", bad)
	}
	// Chi legge deve distinguere ciò che ferma il rilascio da ciò che avvisa soltanto.
	fail := 0
	for _, r := range o.Reasons {
		if r.Status == "fail" {
			fail++
		}
	}
	if warn := bad - fail; warn > 0 && fail > 0 {
		return fmt.Sprintf("Il rilascio è bloccato: %s, %s.", blockingRules(fail), warningRules(warn))
	}
	return fmt.Sprintf("Il rilascio è bloccato: %s.", unmetRules(bad))
}

func blockingRules(n int) string {
	if n == 1 {
		return "1 regola lo blocca"
	}
	return fmt.Sprintf("%d regole lo bloccano", n)
}

func warningRules(n int) string {
	if n == 1 {
		return "1 avvisa soltanto"
	}
	return fmt.Sprintf("%d avvisano soltanto", n)
}

// unmetRules scrive «1 regola non soddisfatta» o «N regole non soddisfatte».
func unmetRules(n int) string {
	if n == 1 {
		return "1 regola non soddisfatta"
	}
	return fmt.Sprintf("%d regole non soddisfatte", n)
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
