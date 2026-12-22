package devsecops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/requirements"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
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
	Status     string `json:"status"` // pass | warn | fail
	Message    string `json:"message"`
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

// resolve risolve applicazione, richiesta e servizi della domanda.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput, policies []GatePolicy) (*GateCtx, error) {
	g := &GateCtx{in: in, now: s.NowUTC(), svcName: map[string]string{}}
	if in.At != nil {
		g.now = in.At.UTC()
	}
	g.in.Environment = NormEnv(in.Environment)
	g.in.Digest = strings.ToLower(strings.TrimSpace(in.Digest))
	if g.in.Digest != "" {
		b, e := hex.DecodeString(strings.TrimPrefix(g.in.Digest, "sha256:"))
		if e != nil || len(b) != 32 || !strings.HasPrefix(g.in.Digest, "sha256:") {
			return nil, engine.InvalidValue("digest", "indica sha256 seguito da due punti e 64 cifre esadecimali")
		}
	}
	g.env = g.in.Environment
	if g.env == "" {
		return nil, engine.Required("environment", "indica l'ambiente di destinazione")
	}
	g.in.Service, g.in.Version, g.in.Commit = Clip(in.Service, 200), Clip(in.Version, 200), Clip(in.Commit, 80)
	g.in.Application, g.in.Change, g.in.Request = Clip(in.Application, 200), Clip(in.Change, 120), Clip(in.Request, 120)
	var svcApp string
	if g.in.Service != "" {
		svc, err := gatesql.New(tx).ServiceByName(ctx, g.in.Service)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("service", "servizio sconosciuto: %s", g.in.Service)
		}
		if err != nil {
			return nil, err
		}
		g.svcIDs, g.svcName[svc.ID] = []string{svc.ID}, g.in.Service
		svcApp = sqlval.Deref(svc.ApplicationElementID)
	}
	if g.in.Application != "" {
		id, err := AppByRef(ctx, tx, g.in.Application)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return nil, engine.InvalidValue("application", "applicazione sconosciuta: %s", g.in.Application)
		}
		g.AppID = id
		if svcApp != "" && svcApp != id {
			return nil, engine.InvalidParams("validation.devsecops.service_other_app", "service", map[string]any{"service": g.in.Service}, "il servizio %s è associato a un'altra applicazione", g.in.Service)
		}
	} else if svcApp != "" {
		g.AppID = svcApp
	}
	if g.AppID == "" {
		return nil, engine.Required("application", "indica l'applicazione (codice del catalogo o chiave), oppure un servizio già associato")
	}
	sys := engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}
	var err error
	if g.appEl, err = s.Eng.Get(ctx, tx, sys, g.AppID); err != nil {
		return nil, err
	}
	if g.app, err = s.elementRefByID(ctx, tx, g.AppID); err != nil {
		return nil, err
	}
	// Servizi dell'applicazione sulla pipeline, se non indicato.
	if len(g.svcIDs) == 0 {
		services, err := gatesql.New(tx).PipelineServices(ctx, g.AppID)
		if err != nil {
			return nil, err
		}
		for _, sv := range services {
			g.svcIDs = append(g.svcIDs, sv.ID)
			g.svcName[sv.ID] = sv.Name
		}
	}
	// Richiesta: dalla chiave, dal numero di change o dal campo configurato.
	switch {
	case g.in.Request != "":
		id, err := RequestByRef(ctx, tx, g.in.Request)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return nil, engine.InvalidValue("request", "richiesta sconosciuta: %s", g.in.Request)
		}
		g.reqID = id
	case g.in.Change != "":
		id, err := s.requestOfChange(ctx, tx, g.in.Change)
		if err != nil {
			return nil, err
		}
		g.reqID = id
	default:
		// La pipeline non dice il change: vale quello del rilascio pianificato (plans.go).
		n, err := PlannedChange(ctx, tx, g.AppID, g.svcIDs, g.in.Version, g.env)
		if err != nil {
			return nil, err
		}
		if n == "" && in.Prova {
			if n, err = deployedChange(ctx, tx, g.AppID, g.svcIDs, g.in.Version, g.env); err != nil {
				return nil, err
			}
		}
		if n != "" {
			g.in.Change = n
			if g.reqID, err = s.requestOfChange(ctx, tx, n); err != nil {
				return nil, err
			}
		}
	}
	if g.reqID != "" {
		ref, err := s.elementRefByID(ctx, tx, g.reqID)
		if err != nil {
			return nil, err
		}
		g.req = &ref
		if g.reqEl, err = s.Eng.Get(ctx, tx, sys, g.reqID); err != nil {
			return nil, err
		}
	}
	g.policy = policyFor(policies, g.env)
	return g, nil
}

func RequestByRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	id, err := gatesql.New(tx).RequestByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// requestOfChange trova la richiesta di un numero di change: un change già noto, la chiave di
// una richiesta o il campo configurato nelle impostazioni.
func (s *Service) requestOfChange(ctx context.Context, tx pgx.Tx, number string) (string, error) {
	n := NormChange(number)
	id, err := gatesql.New(tx).RequestOfChange(ctx, n)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if id != nil {
		return *id, nil
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return "", err
	}
	rid, _, err := MatchRequest(ctx, tx, []string{n, number}, st.ChangeField)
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
		var rs []GateReason
		var err error
		switch r.Kind {
		case RuleRequirements:
			rs, err = s.ruleRequirements(ctx, tx, sys, g, r)
		case RuleVulnerabilities:
			rs, err = s.ruleVulnerabilities(ctx, tx, g, r)
		case RuleChangeApproved:
			rs, err = s.ruleChange(ctx, tx, g, r)
		case RuleWindow:
			rs, err = s.ruleWindow(ctx, tx, g, r)
		case RuleChecks:
			rs, err = s.ruleChecks(ctx, tx, g, r)
		case RuleTests:
			rs, err = s.RuleTests(ctx, tx, g, r)
		case RuleCodeQuality:
			rs, err = s.ruleQuality(ctx, tx, g, r)
		case RuleAcceptance:
			rs, err = s.ruleAcceptance(ctx, tx, g, r)
		case RuleSectest:
			rs, err = s.ruleSectest(ctx, tx, g, r)
		case RuleCondition:
			rs, err = s.ruleCondition(ctx, tx, g, r)
		}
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
		if err := g.seal(ctx, tx, out); err != nil {
			return nil, err
		}
		ov, err := s.activeOverride(ctx, tx, g)
		if err != nil {
			return nil, err
		}
		if ov != nil {
			out.Result, out.Overridden, out.Override = "pass", true, ov
			for i := range out.Reasons {
				if out.Reasons[i].Status == "fail" {
					out.Reasons[i].Overridden = true
				}
			}
		}
	}
	out.Summary = summarize(out, g.policy.Mode)
	return out, nil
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

// cveDescr scrive «1 CVE critica o alta» o «N CVE critiche o alte» (secondo la gravità della
// regola: critical, high o medium), con il suffisso della correzione.
func cveDescr(n int, severity string, fixable bool) string {
	one := n == 1
	sev := map[bool]string{true: "critica o alta", false: "critiche o alte"}[one]
	switch severity {
	case "critical":
		sev = map[bool]string{true: "critica", false: "critiche"}[one]
	case "medium":
		sev = map[bool]string{true: "critica, alta o media", false: "critiche, alte o medie"}[one]
	}
	out := fmt.Sprintf("%d CVE %s", n, sev)
	if fixable {
		out += " con correzione disponibile"
	}
	return out
}

// ---------------------------------------------------------------------------
// Le regole

func (s *Service) ruleRequirements(ctx context.Context, tx pgx.Tx, sys engine.Actor, g *GateCtx, r GateRule) ([]GateReason, error) {
	if s.Req == nil {
		return []GateReason{g.Reason(r, "pass", "Il modulo dei requisiti non è attivo.", "")}, nil
	}
	reqKey := ""
	if g.req != nil {
		reqKey = g.req.Key
	}
	res, err := s.Req.GateCheck(ctx, tx, sys, g.AppID, reqKey)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) && ve.Field == "request" {
			if out, err := s.unappliedReason(ctx, tx, g, r); out != nil || err != nil {
				return out, err
			}
			return []GateReason{g.Reason(r, "pass", "L'applicazione non ha impatti in "+reqKey+": nessun requisito da verificare.", "")}, nil
		}
		return nil, err
	}
	if res.Allowed {
		msg := "Tutti i requisiti applicabili sono verificati o coperti da una deroga valida."
		if len(res.Impacts) == 0 {
			if out, err := s.unappliedReason(ctx, tx, g, r); out != nil || err != nil {
				return out, err
			}
			msg = "Nessun impatto in corso per l'applicazione: nessun requisito da verificare."
		}
		return []GateReason{g.Reason(r, "pass", msg, "")}, nil
	}
	// Nome e codice insieme: «Portale clienti B2B · DEM-3, impatto
	// «Frontend area riservata» · DEM-8: …», non solo «DEM-3 (DEM-8)».
	open := []requirements.GateImpact{}
	for _, im := range res.Impacts {
		if !im.Summary.Ready {
			open = append(open, im)
		}
	}
	out := []GateReason{}
	for i, im := range open {
		if i == 4 && len(open) > 5 {
			// Le schede dei requisiti stanno sugli impatti e sulla richiesta, non sull'applicazione.
			out = append(out, g.Reason(r, "fail", otherImpacts(len(open)-4), s.requirementsLink(ctx, tx, open[i].Request, open[i].Impact, open[i].Summary.Missing)))
			break
		}
		text := fmt.Sprintf("%s · %s, impatto «%s» · %s: %s", im.RequestTtl, im.Request, im.ImpactTtl, im.Impact, requirements.MissingMessage(im.Summary.Missing))
		out = append(out, g.Reason(r, "fail", Clip(text, 300)+ellipsis(text, 300), s.requirementsLink(ctx, tx, im.Request, im.Impact, im.Summary.Missing)))
	}
	if len(out) == 0 { // per sicurezza: i motivi del modulo dei requisiti così come sono
		for _, text := range res.Reasons {
			out = append(out, g.Reason(r, "fail", Clip(text, 260)+ellipsis(text, 260), ""))
		}
	}
	return out, nil
}

// unappliedReason: senza impatti il gate non ha celle da guardare, ma la richiesta può avere
// requisiti che non sono collegati a nulla. Non si passa a vuoto: il motivo li conta e segue il
// livello della regola (avvisa o blocca). Nil se non ce ne sono.
func (s *Service) unappliedReason(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	if g.req == nil {
		return nil, nil
	}
	n, err := s.Req.UnappliedCount(ctx, tx, g.req.ID)
	if err != nil || n == 0 {
		return nil, err
	}
	msg := fmt.Sprintf("%s: %d requisiti senza applicazione, cioè non collegati a nessun impatto: il gate non li può verificare.", g.req.Key, n)
	if n == 1 {
		msg = fmt.Sprintf("%s: 1 requisito senza applicazione, cioè non collegato a nessun impatto: il gate non lo può verificare.", g.req.Key)
	}
	return []GateReason{g.Reason(r, "fail", msg, s.elementLinkOf("business_request", g.req.Key, "requirements"))}, nil
}

func otherImpacts(n int) string {
	if n == 1 {
		return "… e un altro impatto con requisiti da completare."
	}
	return fmt.Sprintf("… e altri %d impatti con requisiti da completare.", n)
}

func (s *Service) ruleVulnerabilities(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p vulnParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	what := "critica o alta"
	switch p.Severity {
	case "critical":
		what = "critica"
	case "medium":
		what = "critica, alta o media"
	}
	if p.OnlyFixable {
		what += " con correzione disponibile"
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if (p.RequireDigest || p.MaxAgeDays > 0 || len(p.Sources) > 0) && (g.in.Version == "" || len(g.svcIDs) != 1) {
		return []GateReason{g.Reason(r, "fail", "Per verificare le prove indica un singolo servizio e la versione da installare.", link)}, nil
	}
	if p.RequireDigest && g.in.Digest == "" {
		return []GateReason{g.Reason(r, "fail", "Manca l’impronta SHA-256 dell’artefatto da installare.", link)}, nil
	}
	if len(g.svcIDs) == 0 {
		if p.RequireReport {
			return []GateReason{g.Reason(r, "fail", "Nessun servizio dell'applicazione è sulla pipeline: non c'è una scansione delle vulnerabilità.", link)}, nil
		}
		return []GateReason{g.Reason(r, "pass", "Nessun servizio sulla pipeline: nessuna vulnerabilità nota.", link)}, nil
	}
	versions := make([]string, len(g.svcIDs))
	if g.in.Version != "" && len(g.svcIDs) == 1 {
		versions[0] = g.in.Version
	} else {
		rows, err := gatesql.New(tx).LatestReportVersions(ctx, g.svcIDs)
		if err != nil {
			return nil, err
		}
		latest := map[string]string{}
		for _, r := range rows {
			latest[r.ServiceID] = r.Version
		}
		for i, id := range g.svcIDs {
			versions[i] = latest[id]
		}
	}
	// Le versioni senza nome non hanno report: cveCounts non le trova e il servizio risulta senza scansione.
	counts, err := CveCounts(ctx, tx, g.svcIDs, versions, g.now.Add(time.Minute), false, NotDecided)
	if err != nil {
		return nil, err
	}
	issues, err := g.reportIssues(ctx, tx, p, versions)
	if err != nil {
		return nil, err
	}
	// Correzioni di queste versioni gialle o rosse senza firma (o respinte): la versione aspetta.
	pending, err := pendingFixesFor(ctx, tx, g.svcIDs, versions)
	if err != nil {
		return nil, err
	}
	out := []GateReason{}
	for i, id := range g.svcIDs {
		name := g.svcName[id] + " " + versions[i]
		if len(issues[id]) > 0 {
			out = append(out, g.Reason(r, "fail", name+" · "+strings.Join(issues[id], ", "), link))
			continue
		}
		if p := pending[id]; len(p) > 0 {
			out = append(out, g.Reason(r, "fail", fmt.Sprintf("%s: la correzione %s.", strings.TrimSpace(name), strings.Join(p, ", ")), link))
		}
		c := counts[id]
		if c == nil {
			if p.RequireReport {
				msg := "Nessun report delle vulnerabilità per " + strings.TrimSpace(name) + "."
				if versions[i] == "" {
					msg = "Nessun report delle vulnerabilità per " + g.svcName[id] + "."
				}
				out = append(out, g.Reason(r, "fail", msg, link))
			}
			continue
		}
		n := c.Critical
		if p.Severity != "critical" {
			n += c.High
		}
		if p.Severity == "medium" {
			n += c.Medium
		}
		if p.OnlyFixable {
			n = c.FixableCritical
			if p.Severity != "critical" {
				n += c.FixableHigh
			}
			if p.Severity == "medium" {
				n += c.FixableMedium
			}
		}
		if n > p.Max {
			msg := fmt.Sprintf("%s: %s", name, cveDescr(n, p.Severity, p.OnlyFixable))
			if p.Max > 0 {
				msg += fmt.Sprintf(" (se ne tollerano %d)", p.Max)
			}
			out = append(out, g.Reason(r, "fail", msg+".", link))
		} else {
			out = append(out, g.Reason(r, "pass", fmt.Sprintf("%s: nessuna CVE %s oltre la soglia.", name, what), link))
		}
	}
	if len(out) == 0 {
		out = append(out, g.Reason(r, "pass", "Nessuna scansione da valutare.", link))
	}
	return collapse(g, r, out), nil
}

// collapse riunisce i motivi positivi di più servizi in uno, per non riempire l'elenco.
func collapse(g *GateCtx, r GateRule, rs []GateReason) []GateReason {
	passes, out := []GateReason{}, []GateReason{}
	for _, x := range rs {
		if x.Status == "pass" {
			passes = append(passes, x)
		} else {
			out = append(out, x)
		}
	}
	switch {
	case len(passes) == 0:
	case len(out) == 0 && len(passes) > 1:
		out = append(out, g.Reason(r, "pass", fmt.Sprintf("%d servizi senza CVE oltre la soglia.", len(passes)), passes[0].URL))
	default:
		out = append(out, passes...)
	}
	return out
}

func (s *Service) ruleChange(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p changeParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	ca, err := ChangeAuthorization(ctx, tx, g.in.Change)
	if err != nil {
		return nil, err
	}
	if ca != nil && ca.Review != "" {
		return []GateReason{g.Reason(r, "fail", "Perimetro del change modificato. Serve una nuova autorizzazione.", "")}, nil
	}
	if ca.Authorized() && ca.Revision > 0 {
		var svc string
		if len(g.svcIDs) == 1 {
			svc = g.svcIDs[0]
		}
		// La revisione viene dal database, non dalla richiesta.
		allowed, err := gatesql.New(tx).ChangeScopeAllowed(ctx, gatesql.ChangeScopeAllowedParams{ChangeID: ca.ID, Revision: int32(ca.Revision), AppID: g.AppID,
			ServiceID: svc, Version: g.in.Version, Env: g.env, Digest: g.in.Digest, Probe: g.in.Prova})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if !allowed {
			return []GateReason{g.Reason(r, "fail", "Applicazione, servizio, versione, impronta o ambiente fuori dal perimetro autorizzato del change.", "")}, nil
		}
	}
	var sn *snChange
	if p.ServiceNow != "" {
		var err error
		if sn, err = serviceNowChange(ctx, tx, g); err != nil {
			return nil, err
		}
	}
	snOK := sn != nil && sn.approval == "approved" && sn.state != "4"
	switch p.ServiceNow {
	case SNApprovalAccept:
		if snOK {
			return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il change %s è approvato in ServiceNow.", sn.number), sn.url)}, nil
		}
		if sn != nil && sn.approval == "rejected" {
			return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Il change %s è stato rifiutato in ServiceNow.", sn.number), sn.url)}, nil
		}
	case SNApprovalRequire:
		if !snOK {
			return []GateReason{g.Reason(r, "fail", sn.why(g.in.Change), sn.link())}, nil
		}
		if len(p.Phases) == 0 || g.req == nil {
			return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il change %s è approvato in ServiceNow.", sn.number), sn.url)}, nil
		}
	}
	// Il change autorizzato in Regia (processo del change o modello standard) basta da solo:
	// correttivi ed emergenze non hanno una richiesta di demand e non devono passare con un override.
	if ca.Authorized() {
		day := ca.AuthorizedAt.Format("02/01/2006")
		msg := fmt.Sprintf("Il change %s è autorizzato (%s, il %s).", ca.Number, ChangeViaLabel(ca.Via), day)
		switch {
		case ca.Ref == "amministratore" && ca.Via == ChangeViaOwner:
			msg = fmt.Sprintf("Il change %s è autorizzato d’ufficio dall’amministratore (revisione %d, il %s).", ca.Number, ca.Revision, day)
		case ca.Ref != "" && ca.Via == ChangeViaStandard:
			// Il riferimento del modello standard è il suo codice: si legge.
			msg = fmt.Sprintf("Il change %s è autorizzato (%s: %s, il %s).", ca.Number, ChangeViaLabel(ca.Via), ca.Ref, day)
		case ca.AuthorizedBy != nil:
			// Il riferimento di una decisione è un identificativo interno: si dice chi ha approvato.
			who, err := gatesql.New(tx).MemberNameOrEmpty(ctx, *ca.AuthorizedBy)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			if who != "" {
				msg = fmt.Sprintf("Il change %s è autorizzato (%s, approvato da %s, il %s).", ca.Number, ChangeViaLabel(ca.Via), who, day)
			}
		}
		link := ""
		if ca.ElementID != nil {
			ref, err := s.elementRefByID(ctx, tx, *ca.ElementID)
			if err != nil {
				return nil, err
			}
			link = ref.URL
			// Le condizioni poste dal CAB restano da soddisfare: finché una è aperta il gate non passa.
			open, err := OpenCABConditions(ctx, tx, *ca.ElementID)
			if err != nil {
				return nil, err
			}
			if len(open) > 0 {
				out := []GateReason{g.Reason(r, "pass", msg, link)}
				for _, c := range open {
					out = append(out, g.Reason(r, "fail", fmt.Sprintf("Condizione del CAB aperta: %s.", c), link))
				}
				return out, nil
			}
		}
		return []GateReason{g.Reason(r, "pass", msg, link)}, nil
	}
	if g.req == nil {
		if !p.RequireChange {
			return []GateReason{g.Reason(r, "pass", "Nessuna richiesta di change collegata: la regola non si applica.", "")}, nil
		}
		msg := "Nessun change indicato: indica il numero di change o la richiesta del rilascio."
		switch {
		case ca != nil:
			msg = fmt.Sprintf("Il change %s non è ancora autorizzato.", ca.Number)
			if len(p.Phases) > 0 {
				msg += fmt.Sprintf(" In alternativa serve una richiesta collegata in fase %s.", quoted(p.Phases))
			}
		case g.in.Change != "":
			msg = fmt.Sprintf("Il change %s non è noto a Regia e non è collegato a nessuna richiesta.", g.in.Change)
		}
		if p.ServiceNow == SNApprovalAccept {
			msg += " " + sn.why(g.in.Change)
		}
		return []GateReason{g.Reason(r, "fail", msg, sn.link())}, nil
	}
	state := g.reqEl.State
	for _, ph := range p.Phases {
		if strings.EqualFold(ph, state) {
			msg := fmt.Sprintf("La richiesta %s è in fase «%s».", g.req.Key, state)
			if snOK {
				msg += fmt.Sprintf(" Il change %s è approvato in ServiceNow.", sn.number)
			}
			return []GateReason{g.Reason(r, "pass", msg, g.req.URL)}, nil
		}
	}
	if len(p.Phases) == 0 {
		if p.ServiceNow == "" {
			// Nessuna fase della richiesta vale: serve l'autorizzazione del change.
			msg := "Nessun change indicato: la richiesta da sola non basta, serve un change autorizzato."
			if ca != nil {
				msg = fmt.Sprintf("Il change %s non è ancora autorizzato.", ca.Number)
			}
			return []GateReason{g.Reason(r, "fail", msg, g.req.URL)}, nil
		}
		return []GateReason{g.Reason(r, "fail", sn.why(g.in.Change), sn.link())}, nil
	}
	msg := fmt.Sprintf("La richiesta %s è in fase «%s»: serve una tra %s.", g.req.Key, state, quoted(p.Phases))
	if ca != nil {
		msg += fmt.Sprintf(" In alternativa il change %s deve essere autorizzato.", ca.Number)
	}
	if p.ServiceNow == SNApprovalAccept {
		msg += " " + sn.why(g.in.Change)
	}
	return []GateReason{g.Reason(r, "fail", msg, g.req.URL)}, nil
}

// snChange è la change request di ServiceNow del rilascio (connettore in sola lettura).
type snChange struct{ number, state, approval, url string }

// why spiega perché la change di ServiceNow non basta (sn può essere nil).
func (sn *snChange) why(asked string) string {
	switch {
	case sn == nil && asked == "":
		return "Nessun numero di change: serve per controllare l'approvazione in ServiceNow."
	case sn == nil:
		return fmt.Sprintf("Il change %s non è tra quelli letti da ServiceNow: controlla il numero o la sincronizzazione del connettore.", asked)
	case sn.state == "4":
		return fmt.Sprintf("Il change %s è annullato in ServiceNow.", sn.number)
	case sn.approval == "rejected":
		return fmt.Sprintf("Il change %s è stato rifiutato in ServiceNow.", sn.number)
	case sn.approval == "":
		return fmt.Sprintf("Il change %s non ha ancora un'approvazione in ServiceNow.", sn.number)
	}
	return fmt.Sprintf("Il change %s non è approvato in ServiceNow (approvazione: «%s»).", sn.number, sn.approval)
}

func (sn *snChange) link() string {
	if sn == nil {
		return ""
	}
	return sn.url
}

// ChangeNumbers sono i numeri di change del gate: quello indicato, con gli alias del change di
// Regia, e i change della richiesta.
func ChangeNumbers(ctx context.Context, tx pgx.Tx, g *GateCtx) ([]string, error) {
	var numbers []string
	if n := NormChange(g.in.Change); n != "" {
		numbers = append(numbers, n)
	}
	rows, err := gatesql.New(tx).ChangeNumbers(ctx, gatesql.ChangeNumbersParams{Number: NormChange(g.in.Change), RequestID: g.reqID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !slices.Contains(numbers, r.Number) {
			numbers = append(numbers, r.Number)
		}
		for _, a := range r.Aliases {
			if !slices.Contains(numbers, a) {
				numbers = append(numbers, a)
			}
		}
	}
	return numbers, nil
}

// serviceNowChange trova la change di ServiceNow del gate: il numero indicato (con gli
// alias del change di Regia) oppure i change della richiesta. La più aggiornata vince.
func serviceNowChange(ctx context.Context, tx pgx.Tx, g *GateCtx) (*snChange, error) {
	numbers, err := ChangeNumbers(ctx, tx, g)
	if err != nil || len(numbers) == 0 {
		return nil, err
	}
	row, err := gatesql.New(tx).ServiceNowChange(ctx, numbers)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snChange{number: row.Number, state: row.State, approval: row.Approval, url: row.Url}, nil
}

// ellipsis aggiunge i puntini se clip ha tagliato il testo.
func ellipsis(s string, n int) string {
	if len(strings.TrimSpace(s)) > n {
		return "…"
	}
	return ""
}

func quoted(ss []string) string {
	q := make([]string, len(ss))
	for i, x := range ss {
		q[i] = "«" + x + "»"
	}
	return strings.Join(q, ", ")
}

var DayNames = []string{"", "lun", "mar", "mer", "gio", "ven", "sab", "dom"}

func (s *Service) ruleWindow(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p WindowParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := g.now.In(loc)
	today := now.Format(time.DateOnly)
	// Il change del rilascio, se serve: la sua classe e la sua finestra.
	var ci *ChangeInfo
	if g.in.Change != "" && (p.UseChangeWindow || p.EmergencyIgnoresWindow || p.EmergencyIgnoresBlackout) {
		if ci, err = LoadChangeInfo(ctx, tx, g.in.Change); err != nil {
			return nil, err
		}
	}
	// Blocchi della regola e blocchi condivisi dell'organizzazione.
	shared, err := SharedBlackouts(ctx, tx, g.env, today)
	if err != nil {
		return nil, err
	}
	extra := ""
	for _, b := range append(slices.Clone(p.Blackouts), shared...) {
		if today >= b.From && today <= b.To {
			l := b.Label
			if l == "" {
				l = "blocco dei rilasci"
			}
			if p.EmergencyIgnoresBlackout && ci.Emergency() {
				extra = fmt.Sprintf(" Il blocco dei rilasci (%s) non vale per l'emergenza.", l)
				continue
			}
			return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Oggi c'è un blocco dei rilasci: %s (dal %s al %s).", l, DayIT(b.From), DayIT(b.To)), "")}, nil
		}
	}
	if ci.Authorized() {
		url := ""
		if ci.Auth.ElementID != nil {
			if ref, err := s.elementRefByID(ctx, tx, *ci.Auth.ElementID); err == nil {
				url = ref.URL
			}
		}
		if p.EmergencyIgnoresWindow && ci.Emergency() {
			return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Il change %s è un'emergenza autorizzata: la finestra di rilascio non si applica.", ci.Auth.Number)+extra, url)}, nil
		}
		if p.UseChangeWindow && ci.Sched.HasWindow() {
			win := WindowSpanText(ci.Sched.Start.In(loc), ci.Sched.End.In(loc))
			at := g.now
			if !at.Before(*ci.Sched.Start) && at.Before(*ci.Sched.End) {
				return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Dentro la finestra autorizzata del change %s (%s).", ci.Auth.Number, win)+extra, url)}, nil
			}
			return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra autorizzata del change %s (%s): sono le %s.", ci.Auth.Number, win, now.Format("15:04")), url)}, nil
		}
		// Un change standard senza finestra propria segue quella del suo modello, se il modello ne ha una.
		if p.UseChangeWindow && ci.Sched.Class == ChangeClassStandard && ci.Sched.Model != "" && ModelWindow != nil {
			spec, err := ModelWindow(ctx, tx, ci.Sched.Model)
			if err != nil {
				return nil, err
			}
			if spec != nil {
				return []GateReason{s.recurringReason(g, r, *spec, ci.Sched.Model, now, extra)}, nil
			}
		}
	}
	return []GateReason{s.recurringReason(g, r, WindowSpec{Days: p.Days, From: p.From, To: p.To, Timezone: p.Timezone}, "", now, extra)}, nil
}

// recurringReason valuta una finestra ricorrente (giorni e ore) sull'istante dato, già nel fuso della finestra.
// Con model è la finestra di un modello standard.
func (s *Service) recurringReason(g *GateCtx, r GateRule, w WindowSpec, model string, now time.Time, extra string) GateReason {
	if loc, err := time.LoadLocation(w.Timezone); err == nil {
		now = now.In(loc)
	}
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	desc := windowText(WindowParams{Days: w.Days, From: w.From, To: w.To, Timezone: w.Timezone})
	if len(w.Days) > 0 && !slices.Contains(w.Days, wd) {
		if model != "" {
			return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra del modello standard %s (%s): oggi è %s.", model, desc, DayNames[wd]), "")
		}
		return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra di rilascio (%s): oggi è %s.", desc, DayNames[wd]), "")
	}
	from, _ := time.Parse("15:04", w.From)
	to, _ := time.Parse("15:04", w.To)
	cur := now.Hour()*60 + now.Minute()
	a, b := from.Hour()*60+from.Minute(), to.Hour()*60+to.Minute()
	ok := cur >= a && cur < b
	if a > b { // finestra a cavallo della mezzanotte
		ok = cur >= a || cur < b
	}
	if a == b { // dalle 00:00 alle 00:00: tutto il giorno
		ok = true
	}
	switch {
	case !ok && model != "":
		return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra del modello standard %s (%s): sono le %s.", model, desc, now.Format("15:04")), "")
	case !ok:
		return g.Reason(r, "fail", fmt.Sprintf("Fuori dalla finestra di rilascio (%s): sono le %s.", desc, now.Format("15:04")), "")
	case model != "":
		return g.Reason(r, "pass", fmt.Sprintf("Dentro la finestra del modello standard %s (%s).", model, desc)+extra, "")
	}
	return g.Reason(r, "pass", fmt.Sprintf("Dentro la finestra di rilascio (%s).", desc)+extra, "")
}

func DayIT(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("02/01/2006")
}

func windowText(p WindowParams) string {
	days := "tutti i giorni"
	if len(p.Days) > 0 && len(p.Days) < 7 {
		names := make([]string, len(p.Days))
		for i, d := range p.Days {
			names[i] = DayNames[d]
		}
		days = strings.Join(names, ", ")
		if len(p.Days) > 2 {
			contiguous := true
			for i := 1; i < len(p.Days); i++ {
				contiguous = contiguous && p.Days[i] == p.Days[i-1]+1
			}
			if contiguous {
				days = DayNames[p.Days[0]] + "–" + DayNames[p.Days[len(p.Days)-1]]
			}
		}
	}
	return fmt.Sprintf("%s %s–%s, %s", days, p.From, p.To, p.Timezone)
}

func (s *Service) ruleCondition(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p conditionParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	cond, err := engine.ParseCondition(p.When)
	if err != nil {
		return nil, err
	}
	el, link, what := g.appEl, g.app.URL, "l'applicazione "+g.app.Key
	if p.On == "request" {
		if g.reqEl == nil {
			return []GateReason{g.Reason(r, "fail", "La condizione riguarda la richiesta, ma nessuna richiesta è collegata al rilascio.", "")}, nil
		}
		el, link, what = g.reqEl, g.req.URL, "la richiesta "+g.req.Key
	}
	facts, err := s.Eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	label := r.Label
	if cond.Eval(facts) {
		if label == "" {
			label = "La condizione è vera per " + what
		}
		return []GateReason{g.Reason(r, "pass", label+".", link)}, nil
	}
	// La condizione a parole, con i nomi dei dati, non le chiavi («production_critical_cves: 0»).
	when := p.When
	if names, err := s.Eng.FactNames(ctx, tx, el.TypeKey); err == nil {
		when = cond.Phrase(names)
	}
	msg := fmt.Sprintf("La condizione «%s» non è vera per %s.", when, what)
	if label != "" {
		msg = fmt.Sprintf("%s: non soddisfatta per %s (serve che %s).", label, what, when)
	}
	return []GateReason{g.Reason(r, "fail", msg, link)}, nil
}

func (s *Service) ruleChecks(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p checksParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	// Nei motivi il nome del controllo («Segreti nel codice»), non la chiave della pipeline («secrets»).
	names, err := controlNames(ctx, tx, i18n.Lang(ctx))
	if err != nil {
		return nil, err
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if len(g.svcIDs) == 0 {
		return []GateReason{g.Reason(r, "fail", "Nessun servizio dell'applicazione è sulla pipeline: nessun esito dei controlli.", link)}, nil
	}
	out := []GateReason{}
	for _, id := range g.svcIDs {
		if p.RequireCommit && (len(g.svcIDs) != 1 || g.in.Commit == "") {
			return []GateReason{g.Reason(r, "fail", "Indica il servizio e il commit da verificare.", link)}, nil
		}
		run, err := latestCheckRun(ctx, tx, id, g.in.Commit)
		if errors.Is(err, pgx.ErrNoRows) {
			out = append(out, g.Reason(r, "fail", "Nessun esito dei controlli per "+g.svcName[id]+commitText(g.in.Commit)+".", link))
			continue
		}
		if err != nil {
			return nil, err
		}
		raw, commit, at := run.Checks, run.Commit, run.At
		hash := sha256.Sum256(raw)
		g.evidence = append(g.evidence, run.ID+"|"+at.UTC().Format(time.RFC3339Nano)+"|"+hex.EncodeToString(hash[:]))
		if at.After(g.now.Add(time.Minute)) || p.MaxAgeDays > 0 && at.Before(g.now.Add(-time.Duration(p.MaxAgeDays)*24*time.Hour)) {
			out = append(out, g.Reason(r, "fail", "La data dei controlli è futura o supera il limite consentito.", link))
			continue
		}
		var checks []contract.CheckResult
		_ = json.Unmarshal(raw, &checks)
		missing := []string{}
		for _, name := range p.Names {
			ok := false
			for _, c := range checks {
				if strings.EqualFold(c.Name, name) && c.Outcome == "passed" && c.Skip == nil && c.Mode != "off" {
					ok = true
				}
			}
			if !ok {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			out = append(out, g.Reason(r, "fail", fmt.Sprintf("%s (%s): controlli non superati o non eseguiti: %s.", g.svcName[id], Short(commit), strings.Join(names(missing), ", ")), link))
		} else {
			out = append(out, g.Reason(r, "pass", fmt.Sprintf("%s (%s): superati %s.", g.svcName[id], Short(commit), strings.Join(names(p.Names), ", ")), link))
		}
	}
	return collapse(g, r, out), nil
}

// latestCheckRun legge l'ultima esecuzione dei controlli del servizio; con un commit indicato, l'ultima di quel commit.
// Senza commit si preferisce l'esecuzione che non viene da una pull request.
func latestCheckRun(ctx context.Context, tx pgx.Tx, serviceID, commit string) (gatesql.LatestCheckRunRow, error) {
	q := gatesql.New(tx)
	if commit == "" {
		return q.LatestCheckRun(ctx, serviceID)
	}
	row, err := q.CheckRunByCommit(ctx, gatesql.CheckRunByCommitParams{ServiceID: serviceID, Commit: commit})
	return gatesql.LatestCheckRunRow(row), err
}

func commitText(c string) string {
	if c == "" {
		return ""
	}
	return " (commit " + Short(c) + ")"
}

// ---------------------------------------------------------------------------
// Registrazione della decisione

// GateDecisionActivity è il dato della storia dell'applicazione e della richiesta per una decisione del gate.
type GateDecisionActivity struct {
	Environment string `json:"environment"`
	Result      string `json:"result"`
	RawResult   string `json:"raw_result"`
	Version     string `json:"version"`
	Decision    string `json:"decision"`
	Mode        string `json:"mode"`
	Override    string `json:"override,omitempty"`
}

// Decide valuta il gate e registra la decisione: esito, motivi, audit e storia dell'applicazione
// e della richiesta. Le chiamate identiche entro cinque minuti valgono una sola decisione.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput) (*GateOutcome, error) {
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	g, err := s.resolve(ctx, tx, actor, in, policies)
	if err != nil {
		return nil, err
	}
	if err := Lock(ctx, tx, "dso/gate/"+g.AppID); err != nil {
		return nil, err
	}
	out, err := s.evaluate(ctx, tx, actor, g)
	if err != nil {
		return nil, err
	}
	reasons, _ := json.Marshal(out.Reasons)
	reqID := ""
	if g.req != nil {
		reqID = g.req.ID
	}
	h := sha256.Sum256([]byte(strings.Join([]string{g.AppID, strings.Join(g.svcIDs, ","), g.in.Digest, g.overrideScope, g.env, g.in.Version, g.in.Commit, NormChange(g.in.Change), reqID, out.Result, out.RawResult, string(reasons)}, "\x00")))
	digest := hex.EncodeToString(h[:])
	gq := gatesql.New(tx)
	existing, err := gq.RecentDecision(ctx, gatesql.RecentDecisionParams{ApplicationElementID: g.AppID, Digest: digest})
	if err == nil {
		out.DecisionID = existing
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	id := db.NewID()
	var overrideID *string
	if out.Override != nil {
		overrideID = &out.Override.ID
	}
	var svc *string
	if len(g.svcIDs) == 1 {
		svc = &g.svcIDs[0]
	}
	if err := gq.InsertDecision(ctx, gatesql.InsertDecisionParams{ID: id, ApplicationID: g.AppID, RequestID: sqlval.OptionalString(reqID), ServiceID: svc,
		Environment: g.env, Version: sqlval.OptionalString(g.in.Version), Commit: sqlval.OptionalString(g.in.Commit), ChangeNumber: sqlval.OptionalString(NormChange(g.in.Change)),
		Outcome: out.Result, RawOutcome: out.RawResult, Mode: out.Mode, Overridden: out.Overridden, OverrideID: overrideID, Reasons: reasons, Digest: digest,
		ActorMemberID: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), ArtifactDigest: sqlval.OptionalString(g.in.Digest), OverrideScope: sqlval.OptionalString(g.overrideScope)}); err != nil {
		return nil, err
	}
	out.DecisionID = id
	payload := GateDecisionActivity{Environment: g.env, Result: out.Result, RawResult: out.RawResult, Version: g.in.Version, Decision: id, Mode: out.Mode}
	if out.Overridden {
		payload.Override = out.Override.ID
	}
	for _, el := range []string{g.AppID, reqID} {
		if el == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, el, actor.MemberID, "gate", out.Result, payload, nil); err != nil {
			return nil, err
		}
	}
	auditPayload := GateDecisionAudit{Application: g.AppID, Request: reqID, Environment: g.env, Version: g.in.Version, Commit: g.in.Commit,
		Change: g.in.Change, Result: out.Result, RawResult: out.RawResult, Mode: out.Mode, Overridden: out.Overridden, Reasons: len(out.Reasons)}
	if err := gateAuditPayload(ctx, tx, actor, "devsecops.gate", "gate_decision", id, auditPayload); err != nil {
		return nil, err
	}
	// Una decisione superata davvero (non per override) è un'evidenza dei controlli mappati.
	if out.Result == "pass" && !out.Overridden && (out.Mode == "block" || out.Mode == "warn") {
		if err := s.gateEvidence(ctx, tx, actor, g, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// controlNames dà, per ogni chiave e alias dei controlli della pipeline, il nome leggibile: dalla politica
// salvata dell'organizzazione, altrimenti da quella di partenza. Un controllo che non c'è resta com'è.
func controlNames(ctx context.Context, tx pgx.Tx, lang string) (func([]string) []string, error) {
	def, _, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if def == nil {
		d := DefaultPolicyIn(lang)
		def = &d
	}
	byKey := map[string]string{}
	for _, c := range def.Controls {
		if c.Name == "" {
			continue
		}
		byKey[strings.ToLower(c.Key)] = c.Name
		for _, a := range c.Aliases {
			byKey[strings.ToLower(a)] = c.Name
		}
	}
	return func(in []string) []string {
		out := make([]string, len(in))
		for i, n := range in {
			if v, ok := byKey[strings.ToLower(n)]; ok {
				out[i] = v
			} else {
				out[i] = n
			}
		}
		return out
	}, nil
}
