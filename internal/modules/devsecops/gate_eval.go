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

func (s *Service) link(path string) string {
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
	return s.link(p)
}

type gateCtx struct {
	overrideScope string
	evidence      []string
	in            GateInput
	appID         string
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
	var g GateRef
	var code *string
	var typeKey string
	err := tx.QueryRow(ctx, `select e.id::text, e.ref, a.code, e.title, t.key
		from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = $1`, id).Scan(&g.ID, &g.Key, &code, &g.Title, &typeKey)
	if err != nil {
		return g, err
	}
	if code != nil {
		g.Code = *code
	}
	// Applicazione e richiesta si aprono sul gate; un change sulla sua scheda (la finestra e l'autorizzazione stanno lì).
	tab := "gate"
	if typeKey == "change" {
		tab = "details"
	}
	g.URL = s.elementLinkOf(typeKey, g.Key, tab)
	return g, nil
}

// resolve risolve applicazione, richiesta e servizi della domanda.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput, policies []GatePolicy) (*gateCtx, error) {
	g := &gateCtx{in: in, now: s.now(), svcName: map[string]string{}}
	if in.At != nil {
		g.now = in.At.UTC()
	}
	g.in.Environment = normEnv(in.Environment)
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
	g.in.Service, g.in.Version, g.in.Commit = clip(in.Service, 200), clip(in.Version, 200), clip(in.Commit, 80)
	g.in.Application, g.in.Change, g.in.Request = clip(in.Application, 200), clip(in.Change, 120), clip(in.Request, 120)
	var svcApp string
	if g.in.Service != "" {
		var sid string
		var app *string
		err := tx.QueryRow(ctx, "select id::text, application_element_id::text from services where lower(name) = lower($1)", g.in.Service).Scan(&sid, &app)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("service", "servizio sconosciuto: %s", g.in.Service)
		}
		if err != nil {
			return nil, err
		}
		g.svcIDs, g.svcName[sid] = []string{sid}, g.in.Service
		if app != nil {
			svcApp = *app
		}
	}
	if g.in.Application != "" {
		id, err := appByRef(ctx, tx, g.in.Application)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return nil, engine.InvalidValue("application", "applicazione sconosciuta: %s", g.in.Application)
		}
		g.appID = id
		if svcApp != "" && svcApp != id {
			return nil, engine.InvalidParams("validation.devsecops.service_other_app", "service", map[string]any{"service": g.in.Service}, "il servizio %s è associato a un'altra applicazione", g.in.Service)
		}
	} else if svcApp != "" {
		g.appID = svcApp
	}
	if g.appID == "" {
		return nil, engine.Required("application", "indica l'applicazione (codice del catalogo o chiave), oppure un servizio già associato")
	}
	sys := engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}
	var err error
	if g.appEl, err = s.eng.Get(ctx, tx, sys, g.appID); err != nil {
		return nil, err
	}
	if g.app, err = s.elementRefByID(ctx, tx, g.appID); err != nil {
		return nil, err
	}
	// Servizi dell'applicazione sulla pipeline, se non indicato.
	if len(g.svcIDs) == 0 {
		rows, err := tx.Query(ctx, "select id::text, name from services where archived_at is null and application_element_id = $1 and first_seen_at is not null order by name", g.appID)
		if err != nil {
			return nil, err
		}
		var id, name string
		if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
			g.svcIDs = append(g.svcIDs, id)
			g.svcName[id] = name
			return nil
		}); err != nil {
			return nil, err
		}
	}
	// Richiesta: dalla chiave, dal numero di change o dal campo configurato.
	switch {
	case g.in.Request != "":
		id, err := requestByRef(ctx, tx, g.in.Request)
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
		n, err := plannedChange(ctx, tx, g.appID, g.svcIDs, g.in.Version, g.env)
		if err != nil {
			return nil, err
		}
		if n == "" && in.Prova {
			if n, err = deployedChange(ctx, tx, g.appID, g.svcIDs, g.in.Version, g.env); err != nil {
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
		if g.reqEl, err = s.eng.Get(ctx, tx, sys, g.reqID); err != nil {
			return nil, err
		}
	}
	g.policy = policyFor(policies, g.env)
	return g, nil
}

func requestByRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select e.id::text from elements e
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and (e.id::text = $1 or e.id = element_ref_id($1)) limit 1`, ref).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// requestOfChange trova la richiesta di un numero di change: un change già noto, la chiave di
// una richiesta o il campo configurato nelle impostazioni.
func (s *Service) requestOfChange(ctx context.Context, tx pgx.Tx, number string) (string, error) {
	n := normChange(number)
	var id *string
	err := tx.QueryRow(ctx, "select request_element_id::text from changes where number = $1 or $1 = any(aliases) limit 1", n).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if id != nil {
		return *id, nil
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return "", err
	}
	rid, _, err := matchRequest(ctx, tx, []string{n, number}, st.ChangeField)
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

func (g *gateCtx) reason(r GateRule, status, msg, link string) GateReason {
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
	policies, err := loadPolicies(ctx, tx)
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

func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, actor engine.Actor, g *gateCtx) (*GateOutcome, error) {
	out := &GateOutcome{Environment: g.env, Application: g.app, Request: g.req, Version: g.in.Version, Reasons: []GateReason{},
		CheckedAt: g.now.Truncate(time.Second), URL: s.elementLinkOf("application", g.app.Key, "gate"), Mode: "none", Result: "pass", RawResult: "pass"}
	if g.in.Service != "" {
		out.Service = g.in.Service
	}
	if g.policy == nil {
		out.Reasons = append(out.Reasons, GateReason{Kind: "policy", Label: "Regole dell'ambiente", Status: "pass",
			Message: fmt.Sprintf("Nessuna regola configurata per l'ambiente %s: il gate lascia passare.", g.env), URL: s.link("/settings/gate")})
		out.Summary = out.Reasons[0].Message
		return out, nil
	}
	out.Mode = g.policy.Mode
	if g.policy.Mode == "off" {
		out.Reasons = append(out.Reasons, GateReason{Kind: "policy", Label: "Regole dell'ambiente", Status: "pass",
			Message: fmt.Sprintf("Il gate è spento per l'ambiente %s.", g.env), URL: s.link("/settings/gate")})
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
			rs, err = s.ruleTests(ctx, tx, g, r)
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
		return fmt.Sprintf("Superato con un override approvato (%s).", regoleNonSoddisfatte(bad))
	case o.Result == "pass":
		return fmt.Sprintf("Tutte le regole dell'ambiente %s sono soddisfatte.", o.Environment)
	case o.Result == "warn" && mode == "warn" && o.RawResult == "fail":
		return fmt.Sprintf("%s: il gate è in modalità avviso e non blocca.", capFirst(regoleNonSoddisfatte(bad)))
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
		return fmt.Sprintf("Il rilascio è bloccato: %s, %s.", regoleCheBloccano(fail), regoleCheAvvisano(warn))
	}
	return fmt.Sprintf("Il rilascio è bloccato: %s.", regoleNonSoddisfatte(bad))
}

func regoleCheBloccano(n int) string {
	if n == 1 {
		return "1 regola lo blocca"
	}
	return fmt.Sprintf("%d regole lo bloccano", n)
}

func regoleCheAvvisano(n int) string {
	if n == 1 {
		return "1 avvisa soltanto"
	}
	return fmt.Sprintf("%d avvisano soltanto", n)
}

// regoleNonSoddisfatte scrive «1 regola non soddisfatta» o «N regole non soddisfatte».
func regoleNonSoddisfatte(n int) string {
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

func (s *Service) ruleRequirements(ctx context.Context, tx pgx.Tx, sys engine.Actor, g *gateCtx, r GateRule) ([]GateReason, error) {
	if s.req == nil {
		return []GateReason{g.reason(r, "pass", "Il modulo dei requisiti non è attivo.", "")}, nil
	}
	reqKey := ""
	if g.req != nil {
		reqKey = g.req.Key
	}
	res, err := s.req.GateCheck(ctx, tx, sys, g.appID, reqKey)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) && ve.Field == "request" {
			if out, err := s.unappliedReason(ctx, tx, g, r); out != nil || err != nil {
				return out, err
			}
			return []GateReason{g.reason(r, "pass", "L'applicazione non ha impatti in "+reqKey+": nessun requisito da verificare.", "")}, nil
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
		return []GateReason{g.reason(r, "pass", msg, "")}, nil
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
			out = append(out, g.reason(r, "fail", altriImpatti(len(open)-4), s.requisitiLink(ctx, tx, open[i].Request, open[i].Impact, open[i].Summary.Missing)))
			break
		}
		text := fmt.Sprintf("%s · %s, impatto «%s» · %s: %s", im.RequestTtl, im.Request, im.ImpactTtl, im.Impact, requirements.MissingMessage(im.Summary.Missing))
		out = append(out, g.reason(r, "fail", clip(text, 300)+ellipsis(text, 300), s.requisitiLink(ctx, tx, im.Request, im.Impact, im.Summary.Missing)))
	}
	if len(out) == 0 { // per sicurezza: i motivi del modulo dei requisiti così come sono
		for _, text := range res.Reasons {
			out = append(out, g.reason(r, "fail", clip(text, 260)+ellipsis(text, 260), ""))
		}
	}
	return out, nil
}

// unappliedReason: senza impatti il gate non ha celle da guardare, ma la richiesta può avere
// requisiti che non sono collegati a nulla. Non si passa a vuoto: il motivo li conta e segue il
// livello della regola (avvisa o blocca). Nil se non ce ne sono.
func (s *Service) unappliedReason(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	if g.req == nil {
		return nil, nil
	}
	n, err := s.req.UnappliedCount(ctx, tx, g.req.ID)
	if err != nil || n == 0 {
		return nil, err
	}
	msg := fmt.Sprintf("%s: %d requisiti senza applicazione, cioè non collegati a nessun impatto: il gate non li può verificare.", g.req.Key, n)
	if n == 1 {
		msg = fmt.Sprintf("%s: 1 requisito senza applicazione, cioè non collegato a nessun impatto: il gate non lo può verificare.", g.req.Key)
	}
	return []GateReason{g.reason(r, "fail", msg, s.elementLinkOf("business_request", g.req.Key, "requirements"))}, nil
}

func altriImpatti(n int) string {
	if n == 1 {
		return "… e un altro impatto con requisiti da completare."
	}
	return fmt.Sprintf("… e altri %d impatti con requisiti da completare.", n)
}

func (s *Service) ruleVulnerabilities(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	var p vulnParams
	if err := strictDecode(r.Params, &p); err != nil {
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
		return []GateReason{g.reason(r, "fail", "Per verificare le prove indica un singolo servizio e la versione da installare.", link)}, nil
	}
	if p.RequireDigest && g.in.Digest == "" {
		return []GateReason{g.reason(r, "fail", "Manca l’impronta SHA-256 dell’artefatto da installare.", link)}, nil
	}
	if len(g.svcIDs) == 0 {
		if p.RequireReport {
			return []GateReason{g.reason(r, "fail", "Nessun servizio dell'applicazione è sulla pipeline: non c'è una scansione delle vulnerabilità.", link)}, nil
		}
		return []GateReason{g.reason(r, "pass", "Nessun servizio sulla pipeline: nessuna vulnerabilità nota.", link)}, nil
	}
	versions := make([]string, len(g.svcIDs))
	if g.in.Version != "" && len(g.svcIDs) == 1 {
		versions[0] = g.in.Version
	} else {
		rows, err := tx.Query(ctx, `select distinct on (service_id) service_id::text, version from vuln_reports
			where service_id = any($1) order by service_id, scanned_at desc`, g.svcIDs)
		if err != nil {
			return nil, err
		}
		latest := map[string]string{}
		var sid, ver string
		if _, err := pgx.ForEachRow(rows, []any{&sid, &ver}, func() error { latest[sid] = ver; return nil }); err != nil {
			return nil, err
		}
		for i, id := range g.svcIDs {
			versions[i] = latest[id]
		}
	}
	// Le versioni senza nome non hanno report: cveCounts non le trova e il servizio risulta senza scansione.
	counts, err := cveCounts(ctx, tx, g.svcIDs, versions, g.now.Add(time.Minute), false, notDecided)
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
			out = append(out, g.reason(r, "fail", name+" · "+strings.Join(issues[id], ", "), link))
			continue
		}
		if p := pending[id]; len(p) > 0 {
			out = append(out, g.reason(r, "fail", fmt.Sprintf("%s: la correzione %s.", strings.TrimSpace(name), strings.Join(p, ", ")), link))
		}
		c := counts[id]
		if c == nil {
			if p.RequireReport {
				msg := "Nessun report delle vulnerabilità per " + strings.TrimSpace(name) + "."
				if versions[i] == "" {
					msg = "Nessun report delle vulnerabilità per " + g.svcName[id] + "."
				}
				out = append(out, g.reason(r, "fail", msg, link))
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
			out = append(out, g.reason(r, "fail", msg+".", link))
		} else {
			out = append(out, g.reason(r, "pass", fmt.Sprintf("%s: nessuna CVE %s oltre la soglia.", name, what), link))
		}
	}
	if len(out) == 0 {
		out = append(out, g.reason(r, "pass", "Nessuna scansione da valutare.", link))
	}
	return collapse(g, r, out), nil
}

// collapse riunisce i motivi positivi di più servizi in uno, per non riempire l'elenco.
func collapse(g *gateCtx, r GateRule, rs []GateReason) []GateReason {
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
		out = append(out, g.reason(r, "pass", fmt.Sprintf("%d servizi senza CVE oltre la soglia.", len(passes)), passes[0].URL))
	default:
		out = append(out, passes...)
	}
	return out
}

func (s *Service) ruleChange(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	var p changeParams
	if err := strictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	ca, err := ChangeAuthorization(ctx, tx, g.in.Change)
	if err != nil {
		return nil, err
	}
	if ca != nil && ca.Review != "" {
		return []GateReason{g.reason(r, "fail", "Perimetro del change modificato. Serve una nuova autorizzazione.", "")}, nil
	}
	if ca.Authorized() && ca.Revision > 0 {
		var allowed bool
		var svc string
		if len(g.svcIDs) == 1 {
			svc = g.svcIDs[0]
		}
		err := tx.QueryRow(ctx, `select
    (snapshot->'apps') ? $3
    and not exists (select from change_artifacts a where a.change_id=$1 and a.revision=$2 and a.svc::text=$4 and a.version=$5 and a.digest<>$7 and ($7<>'' or not $8))
    and not exists (select from jsonb_array_elements(snapshot->'targets') t where t->>'app'=$3 and t->>'svc'=$4 and t->>'version'=$5 and coalesce(t->>'digest','')<>'' and t->>'digest'<>$7 and ($7<>'' or not $8))
    and not exists(select from change_scope_bindings b where b.change_id=$1 and b.revision=$2 and b.app::text=$3
     and ($4='' or b.svc::text=$4) and (b.version<>$5 or $4=''))
    and (not exists(select from jsonb_array_elements(snapshot->'targets') t where t->>'app'=$3)
     or exists(select from jsonb_array_elements(snapshot->'targets') t where t->>'app'=$3
      and (t->>'svc' is null or t->>'svc'=$4) and t->>'version'=$5
      and (t->>'origin'<>'plan' or t->>'env'='' or lower(t->>'env')=$6)))
    from change_scope_revisions where change_id=$1 and revision=$2 and superseded_at is null and granted_at is not null`,
			ca.ID, ca.Revision, g.appID, svc, g.in.Version, g.env, g.in.Digest, g.in.Prova).Scan(&allowed)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if !allowed {
			return []GateReason{g.reason(r, "fail", "Applicazione, servizio, versione, impronta o ambiente fuori dal perimetro autorizzato del change.", "")}, nil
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
			return []GateReason{g.reason(r, "pass", fmt.Sprintf("Il change %s è approvato in ServiceNow.", sn.number), sn.url)}, nil
		}
		if sn != nil && sn.approval == "rejected" {
			return []GateReason{g.reason(r, "fail", fmt.Sprintf("Il change %s è stato rifiutato in ServiceNow.", sn.number), sn.url)}, nil
		}
	case SNApprovalRequire:
		if !snOK {
			return []GateReason{g.reason(r, "fail", sn.why(g.in.Change), sn.link())}, nil
		}
		if len(p.Phases) == 0 || g.req == nil {
			return []GateReason{g.reason(r, "pass", fmt.Sprintf("Il change %s è approvato in ServiceNow.", sn.number), sn.url)}, nil
		}
	}
	// Il change autorizzato in Regia (processo del change o modello standard) basta da solo:
	// correttivi ed emergenze non hanno una richiesta di demand e non devono passare con un override.
	if ca.Authorized() {
		day := ca.AuthorizedAt.Format("02/01/2006")
		msg := fmt.Sprintf("Il change %s è autorizzato (%s, il %s).", ca.Number, changeViaLabel(ca.Via), day)
		switch {
		case ca.Ref == "amministratore" && ca.Via == ChangeViaResponsabile:
			msg = fmt.Sprintf("Il change %s è autorizzato d’ufficio dall’amministratore (revisione %d, il %s).", ca.Number, ca.Revision, day)
		case ca.Ref != "" && ca.Via == ChangeViaStandard:
			// Il riferimento del modello standard è il suo codice: si legge.
			msg = fmt.Sprintf("Il change %s è autorizzato (%s: %s, il %s).", ca.Number, changeViaLabel(ca.Via), ca.Ref, day)
		case ca.AuthorizedBy != nil:
			// Il riferimento di una decisione è un identificativo interno: si dice chi ha approvato.
			var who string
			if err := tx.QueryRow(ctx, `select coalesce(display_name, '') from members where id = $1::uuid`, *ca.AuthorizedBy).Scan(&who); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			if who != "" {
				msg = fmt.Sprintf("Il change %s è autorizzato (%s, approvato da %s, il %s).", ca.Number, changeViaLabel(ca.Via), who, day)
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
			open, err := openCABConditions(ctx, tx, *ca.ElementID)
			if err != nil {
				return nil, err
			}
			if len(open) > 0 {
				out := []GateReason{g.reason(r, "pass", msg, link)}
				for _, c := range open {
					out = append(out, g.reason(r, "fail", fmt.Sprintf("Condizione del CAB aperta: %s.", c), link))
				}
				return out, nil
			}
		}
		return []GateReason{g.reason(r, "pass", msg, link)}, nil
	}
	if g.req == nil {
		if !p.RequireChange {
			return []GateReason{g.reason(r, "pass", "Nessuna richiesta di change collegata: la regola non si applica.", "")}, nil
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
		return []GateReason{g.reason(r, "fail", msg, sn.link())}, nil
	}
	state := g.reqEl.State
	for _, ph := range p.Phases {
		if strings.EqualFold(ph, state) {
			msg := fmt.Sprintf("La richiesta %s è in fase «%s».", g.req.Key, state)
			if snOK {
				msg += fmt.Sprintf(" Il change %s è approvato in ServiceNow.", sn.number)
			}
			return []GateReason{g.reason(r, "pass", msg, g.req.URL)}, nil
		}
	}
	if len(p.Phases) == 0 {
		if p.ServiceNow == "" {
			// Nessuna fase della richiesta vale: serve l'autorizzazione del change.
			msg := "Nessun change indicato: la richiesta da sola non basta, serve un change autorizzato."
			if ca != nil {
				msg = fmt.Sprintf("Il change %s non è ancora autorizzato.", ca.Number)
			}
			return []GateReason{g.reason(r, "fail", msg, g.req.URL)}, nil
		}
		return []GateReason{g.reason(r, "fail", sn.why(g.in.Change), sn.link())}, nil
	}
	msg := fmt.Sprintf("La richiesta %s è in fase «%s»: serve una tra %s.", g.req.Key, state, quoted(p.Phases))
	if ca != nil {
		msg += fmt.Sprintf(" In alternativa il change %s deve essere autorizzato.", ca.Number)
	}
	if p.ServiceNow == SNApprovalAccept {
		msg += " " + sn.why(g.in.Change)
	}
	return []GateReason{g.reason(r, "fail", msg, g.req.URL)}, nil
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

// changeNumbers sono i numeri di change del gate: quello indicato, con gli alias del change di
// Regia, e i change della richiesta.
func changeNumbers(ctx context.Context, tx pgx.Tx, g *gateCtx) ([]string, error) {
	var numbers []string
	if n := normChange(g.in.Change); n != "" {
		numbers = append(numbers, n)
	}
	rows, err := tx.Query(ctx, `select c.number, c.aliases from changes c
		where ($1 <> '' and (c.number = $1 or $1 = any(c.aliases))) or ($2 <> '' and c.request_element_id::text = $2)`, normChange(g.in.Change), g.reqID)
	if err != nil {
		return nil, err
	}
	var num string
	var als []string
	if _, err := pgx.ForEachRow(rows, []any{&num, &als}, func() error {
		if !slices.Contains(numbers, num) {
			numbers = append(numbers, num)
		}
		for _, a := range als {
			if !slices.Contains(numbers, a) {
				numbers = append(numbers, a)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return numbers, nil
}

// serviceNowChange trova la change di ServiceNow del gate: il numero indicato (con gli
// alias del change di Regia) oppure i change della richiesta. La più aggiornata vince.
func serviceNowChange(ctx context.Context, tx pgx.Tx, g *gateCtx) (*snChange, error) {
	numbers, err := changeNumbers(ctx, tx, g)
	if err != nil || len(numbers) == 0 {
		return nil, err
	}
	var sn snChange
	err = tx.QueryRow(ctx, `select x.number, x.state, x.approval, x.url from servicenow_changes x
		join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id and i.active
		where upper(x.number) = any($1) order by x.sys_updated_on desc limit 1`, numbers).Scan(&sn.number, &sn.state, &sn.approval, &sn.url)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sn, nil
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

var dayNames = []string{"", "lun", "mar", "mer", "gio", "ven", "sab", "dom"}

func (s *Service) ruleWindow(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	var p windowParams
	if err := strictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := g.now.In(loc)
	today := now.Format(time.DateOnly)
	// Il change del rilascio, se serve: la sua classe e la sua finestra.
	var ci *changeInfo
	if g.in.Change != "" && (p.UseChangeWindow || p.EmergencyIgnoresWindow || p.EmergencyIgnoresBlackout) {
		if ci, err = loadChangeInfo(ctx, tx, g.in.Change); err != nil {
			return nil, err
		}
	}
	// Blocchi della regola e blocchi condivisi dell'organizzazione.
	shared, err := sharedBlackouts(ctx, tx, g.env, today)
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
			if p.EmergencyIgnoresBlackout && ci.emergency() {
				extra = fmt.Sprintf(" Il blocco dei rilasci (%s) non vale per l'emergenza.", l)
				continue
			}
			return []GateReason{g.reason(r, "fail", fmt.Sprintf("Oggi c'è un blocco dei rilasci: %s (dal %s al %s).", l, dayIT(b.From), dayIT(b.To)), "")}, nil
		}
	}
	if ci.authorized() {
		url := ""
		if ci.Auth.ElementID != nil {
			if ref, err := s.elementRefByID(ctx, tx, *ci.Auth.ElementID); err == nil {
				url = ref.URL
			}
		}
		if p.EmergencyIgnoresWindow && ci.emergency() {
			return []GateReason{g.reason(r, "pass", fmt.Sprintf("Il change %s è un'emergenza autorizzata: la finestra di rilascio non si applica.", ci.Auth.Number)+extra, url)}, nil
		}
		if p.UseChangeWindow && ci.Sched.HasWindow() {
			win := windowSpanText(ci.Sched.Start.In(loc), ci.Sched.End.In(loc))
			at := g.now
			if !at.Before(*ci.Sched.Start) && at.Before(*ci.Sched.End) {
				return []GateReason{g.reason(r, "pass", fmt.Sprintf("Dentro la finestra autorizzata del change %s (%s).", ci.Auth.Number, win)+extra, url)}, nil
			}
			return []GateReason{g.reason(r, "fail", fmt.Sprintf("Fuori dalla finestra autorizzata del change %s (%s): sono le %s.", ci.Auth.Number, win, now.Format("15:04")), url)}, nil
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
func (s *Service) recurringReason(g *gateCtx, r GateRule, w WindowSpec, model string, now time.Time, extra string) GateReason {
	if loc, err := time.LoadLocation(w.Timezone); err == nil {
		now = now.In(loc)
	}
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	desc := windowText(windowParams{Days: w.Days, From: w.From, To: w.To, Timezone: w.Timezone})
	if len(w.Days) > 0 && !slices.Contains(w.Days, wd) {
		if model != "" {
			return g.reason(r, "fail", fmt.Sprintf("Fuori dalla finestra del modello standard %s (%s): oggi è %s.", model, desc, dayNames[wd]), "")
		}
		return g.reason(r, "fail", fmt.Sprintf("Fuori dalla finestra di rilascio (%s): oggi è %s.", desc, dayNames[wd]), "")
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
		return g.reason(r, "fail", fmt.Sprintf("Fuori dalla finestra del modello standard %s (%s): sono le %s.", model, desc, now.Format("15:04")), "")
	case !ok:
		return g.reason(r, "fail", fmt.Sprintf("Fuori dalla finestra di rilascio (%s): sono le %s.", desc, now.Format("15:04")), "")
	case model != "":
		return g.reason(r, "pass", fmt.Sprintf("Dentro la finestra del modello standard %s (%s).", model, desc)+extra, "")
	}
	return g.reason(r, "pass", fmt.Sprintf("Dentro la finestra di rilascio (%s).", desc)+extra, "")
}

func dayIT(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("02/01/2006")
}

func windowText(p windowParams) string {
	days := "tutti i giorni"
	if len(p.Days) > 0 && len(p.Days) < 7 {
		names := make([]string, len(p.Days))
		for i, d := range p.Days {
			names[i] = dayNames[d]
		}
		days = strings.Join(names, ", ")
		if len(p.Days) > 2 {
			contiguous := true
			for i := 1; i < len(p.Days); i++ {
				contiguous = contiguous && p.Days[i] == p.Days[i-1]+1
			}
			if contiguous {
				days = dayNames[p.Days[0]] + "–" + dayNames[p.Days[len(p.Days)-1]]
			}
		}
	}
	return fmt.Sprintf("%s %s–%s, %s", days, p.From, p.To, p.Timezone)
}

func (s *Service) ruleCondition(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	var p conditionParams
	if err := strictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	cond, err := engine.ParseCondition(p.When)
	if err != nil {
		return nil, err
	}
	el, link, what := g.appEl, g.app.URL, "l'applicazione "+g.app.Key
	if p.On == "request" {
		if g.reqEl == nil {
			return []GateReason{g.reason(r, "fail", "La condizione riguarda la richiesta, ma nessuna richiesta è collegata al rilascio.", "")}, nil
		}
		el, link, what = g.reqEl, g.req.URL, "la richiesta "+g.req.Key
	}
	facts, err := s.eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	label := r.Label
	if cond.Eval(facts) {
		if label == "" {
			label = "La condizione è vera per " + what
		}
		return []GateReason{g.reason(r, "pass", label+".", link)}, nil
	}
	// La condizione a parole, con i nomi dei dati, non le chiavi («production_critical_cves: 0»).
	when := p.When
	if names, err := s.eng.FactNames(ctx, tx, el.TypeKey); err == nil {
		when = cond.Phrase(names)
	}
	msg := fmt.Sprintf("La condizione «%s» non è vera per %s.", when, what)
	if label != "" {
		msg = fmt.Sprintf("%s: non soddisfatta per %s (serve che %s).", label, what, when)
	}
	return []GateReason{g.reason(r, "fail", msg, link)}, nil
}

func (s *Service) ruleChecks(ctx context.Context, tx pgx.Tx, g *gateCtx, r GateRule) ([]GateReason, error) {
	var p checksParams
	if err := strictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	// Nei motivi il nome del controllo («Segreti nel codice»), non la chiave della pipeline («secrets»).
	names, err := controlNames(ctx, tx, i18n.Lang(ctx))
	if err != nil {
		return nil, err
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	if len(g.svcIDs) == 0 {
		return []GateReason{g.reason(r, "fail", "Nessun servizio dell'applicazione è sulla pipeline: nessun esito dei controlli.", link)}, nil
	}
	out := []GateReason{}
	for _, id := range g.svcIDs {
		var raw []byte
		if p.RequireCommit && (len(g.svcIDs) != 1 || g.in.Commit == "") {
			return []GateReason{g.reason(r, "fail", "Indica il servizio e il commit da verificare.", link)}, nil
		}
		var commit, run string
		var at time.Time
		q := "select checks, commit,id::text,at from check_runs where service_id = $1 order by (pull_request is null) desc, at desc limit 1"
		args := []any{id}
		if g.in.Commit != "" {
			q = "select checks, commit,id::text,at from check_runs where service_id = $1 and commit = $2 order by at desc limit 1"
			args = append(args, g.in.Commit)
		}
		err := tx.QueryRow(ctx, q, args...).Scan(&raw, &commit, &run, &at)
		if errors.Is(err, pgx.ErrNoRows) {
			out = append(out, g.reason(r, "fail", "Nessun esito dei controlli per "+g.svcName[id]+commitText(g.in.Commit)+".", link))
			continue
		}
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(raw)
		g.evidence = append(g.evidence, run+"|"+at.UTC().Format(time.RFC3339Nano)+"|"+hex.EncodeToString(hash[:]))
		if at.After(g.now.Add(time.Minute)) || p.MaxAgeDays > 0 && at.Before(g.now.Add(-time.Duration(p.MaxAgeDays)*24*time.Hour)) {
			out = append(out, g.reason(r, "fail", "La data dei controlli è futura o supera il limite consentito.", link))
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
			out = append(out, g.reason(r, "fail", fmt.Sprintf("%s (%s): controlli non superati o non eseguiti: %s.", g.svcName[id], short(commit), strings.Join(names(missing), ", ")), link))
		} else {
			out = append(out, g.reason(r, "pass", fmt.Sprintf("%s (%s): superati %s.", g.svcName[id], short(commit), strings.Join(names(p.Names), ", ")), link))
		}
	}
	return collapse(g, r, out), nil
}

func commitText(c string) string {
	if c == "" {
		return ""
	}
	return " (commit " + short(c) + ")"
}

// ---------------------------------------------------------------------------
// Registrazione della decisione

// Decide valuta il gate e registra la decisione: esito, motivi, audit e storia dell'applicazione
// e della richiesta. Le chiamate identiche entro cinque minuti valgono una sola decisione.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, in GateInput) (*GateOutcome, error) {
	policies, err := loadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	g, err := s.resolve(ctx, tx, actor, in, policies)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/gate/"+g.appID); err != nil {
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
	h := sha256.Sum256([]byte(strings.Join([]string{g.appID, strings.Join(g.svcIDs, ","), g.in.Digest, g.overrideScope, g.env, g.in.Version, g.in.Commit, normChange(g.in.Change), reqID, out.Result, out.RawResult, string(reasons)}, "\x00")))
	digest := hex.EncodeToString(h[:])
	var existing string
	err = tx.QueryRow(ctx, `select id::text from gate_decisions where application_element_id = $1 and digest = $2 and created_at > now() - interval '5 minutes'
		order by created_at desc limit 1`, g.appID, digest).Scan(&existing)
	if err == nil {
		out.DecisionID = existing
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	id := db.NewID()
	var svc any
	if len(g.svcIDs) == 1 {
		svc = g.svcIDs[0]
	}
	var overrideID any
	if out.Override != nil {
		overrideID = out.Override.ID
	}
	if _, err := tx.Exec(ctx, `insert into gate_decisions (tenant_id, id, application_element_id, request_element_id, service_id, environment, version, commit,
		change_number, outcome, raw_outcome, mode, overridden, override_id, reasons, digest, actor_member_id,artifact_digest,override_scope)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,$17,$18)`,
		id, g.appID, sqlval.NullableTrim(reqID), svc, g.env, sqlval.NullableTrim(g.in.Version), sqlval.NullableTrim(g.in.Commit), sqlval.NullableTrim(normChange(g.in.Change)),
		out.Result, out.RawResult, out.Mode, out.Overridden, overrideID, reasons, digest, sqlval.NullableTrim(actor.MemberID), sqlval.NullableTrim(g.in.Digest), sqlval.NullableTrim(g.overrideScope)); err != nil {
		return nil, err
	}
	out.DecisionID = id
	payload := map[string]any{"environment": g.env, "result": out.Result, "raw_result": out.RawResult, "version": g.in.Version, "decision": id, "mode": out.Mode}
	if out.Overridden {
		payload["override"] = out.Override.ID
	}
	for _, el := range []string{g.appID, reqID} {
		if el == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, el, actor.MemberID, "gate", out.Result, payload, nil); err != nil {
			return nil, err
		}
	}
	auditPayload := map[string]any{"application": g.appID, "request": reqID, "environment": g.env, "version": g.in.Version, "commit": g.in.Commit,
		"change": g.in.Change, "result": out.Result, "raw_result": out.RawResult, "mode": out.Mode, "overridden": out.Overridden, "reasons": len(out.Reasons)}
	if err := auditEvent(ctx, tx, actor, "devsecops.gate", "gate_decision", id, auditPayload); err != nil {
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
