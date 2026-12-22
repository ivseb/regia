package engine

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Avvisi dell'organizzazione (docs/development/org-notices.md): regole del tipo «quando una
// richiesta di <processo> entra in <fase>, avvisa il gruppo <X>». Le configura il responsabile del
// processo (CanConfigure su processes/process/<chiave>) o l'amministratore.
//
// Non c'entra la tabella `notification_rules` della migrazione 0001: sono le scadenze delle
// notifiche regolamentari degli incidenti. Qui la tabella è `org_notification_rules`.

// Eventi che una regola può ascoltare.
const (
	OrgPhaseEnter     = "phase_enter"     // la richiesta entra in una fase
	OrgCreated        = "created"         // la richiesta nasce nel processo
	OrgApprovalOpened = "approval_opened" // si apre una richiesta di approvazione
)

// OrgEvents: gli eventi validi, nell'ordine in cui si mostrano.
var OrgEvents = []string{OrgPhaseEnter, OrgCreated, OrgApprovalOpened}

// Tipi di destinatario.
const (
	OrgToGroup  = "group"  // un gruppo (anche i sottogruppi, come sempre)
	OrgToMember = "member" // una persona
	OrgToRole   = "role"   // chi ha quel ruolo (stakeholder) sulla richiesta, persona o gruppo
	OrgToBody   = "body"   // i membri votanti di un organo di governo
)

const (
	orgMaxRecipients = 20
	orgMaxMessage    = 300
	auditOrgCreate   = "notification_rule.create"
	auditOrgUpdate   = "notification_rule.update"
	auditOrgDelete   = "notification_rule.delete"
	auditOrgEntity   = "notification_rule"
)

// OrgRecipient è un destinatario: id per gruppo, persona e organo, key per il ruolo. Name si
// compila solo in uscita, per mostrarlo.
type OrgRecipient struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
}

// OrgRule è una regola di avviso.
type OrgRule struct {
	ID          string         `json:"id"`
	ProcessKey  string         `json:"process"`
	ProcessName string         `json:"process_name"`
	Event       string         `json:"event"`
	Stage       string         `json:"stage"`
	When        string         `json:"when"`
	Recipients  []OrgRecipient `json:"recipients"`
	Email       bool           `json:"email"`
	Message     string         `json:"message"`
	Enabled     bool           `json:"enabled"`
	// CanEdit: l'attore può modificare e cancellare la regola (è responsabile del suo processo).
	CanEdit       bool      `json:"can_edit"`
	CreatedByName *string   `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	processID     string
}

// OrgRuleInput è ciò che si scrive creando o modificando una regola. In modifica il processo
// non cambia (si cancella e si ricrea su un altro).
type OrgRuleInput struct {
	Process    string         `json:"process"`
	Event      string         `json:"event"`
	Stage      string         `json:"stage"`
	When       string         `json:"when"`
	Recipients []OrgRecipient `json:"recipients"`
	Email      bool           `json:"email"`
	Message    string         `json:"message"`
	Enabled    *bool          `json:"enabled"`
}

// ---------------------------------------------------------------------------------------------
// Esecuzione: una query sola per transizione.

// orgRuleApplies valuta la condizione di una regola sui fatti dell'elemento, letti una sola volta.
func (s *Service) orgRuleApplies(ctx context.Context, tx pgx.Tx, el *Element, lf **LazyFacts, when string) (bool, error) {
	if when == "" {
		return true, nil
	}
	c, err := ParseCondition(when)
	if err != nil {
		return false, nil // la regola si è scritta con una condizione valida: una illeggibile non è mai vera
	}
	if *lf == nil {
		*lf = &LazyFacts{S: s, El: el}
	}
	f, err := (*lf).Get(ctx, tx)
	if err != nil {
		return false, err
	}
	return c.Eval(f), nil
}

// addOrgRecipients distribuisce i destinatari della regola nell'avviso, risolvendo i ruoli in persone e gruppi.
func addOrgRecipients(ctx context.Context, tx pgx.Tx, el *Element, n *notify.Notice, recipients []OrgRecipient) error {
	var roles []string
	for _, r := range recipients {
		switch r.Kind {
		case OrgToGroup:
			n.Groups = append(n.Groups, r.ID)
		case OrgToMember:
			n.Members = append(n.Members, r.ID)
		case OrgToBody:
			n.Bodies = append(n.Bodies, r.ID)
		case OrgToRole:
			roles = append(roles, r.Key)
		}
	}
	if len(roles) > 0 {
		ms, gs, err := roleHolders(ctx, tx, el.ID, roles)
		if err != nil {
			return err
		}
		n.Members, n.Groups = append(n.Members, ms...), append(n.Groups, gs...)
	}
	return nil
}

// NotifyOrgRules avvisa i destinatari delle regole del processo dell'elemento per l'evento. Si
// chiama dentro la transazione dell'evento. Una regola vale per fase (stage) o per qualunque fase
// (stage vuoto); `stage` è la fase d'arrivo (phase_enter), quella dell'approvazione
// (approval_opened) o vuoto (created).
//
// Le regole di un processo si leggono con una query sola (indice su tenant, processo, evento): senza
// regole il costo è quello, e un elemento senza processo non fa nemmeno quella. Se una persona
// rientra in più regole dello stesso evento riceve un solo avviso: quello della prima regola, e
// prima vengono le regole con l'email, così chi la vuole la trova.
func (s *Service) NotifyOrgRules(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, event, stage string) error {
	if el == nil || el.ProcessVersionID == nil {
		return nil
	}
	rules, err := elementsql.New(tx).ListDueOrgRules(ctx, elementsql.ListDueOrgRulesParams{VersionID: *el.ProcessVersionID, Event: event, Stage: stage})
	if err != nil || len(rules) == 0 {
		return err
	}
	var lf *LazyFacts
	done := map[string]bool{} // chi ha già l'avviso di questo evento
	for _, d := range rules {
		recipients, err := DecodeRecipients(d.Recipients)
		if err != nil {
			return err
		}
		if ok, err := s.orgRuleApplies(ctx, tx, el, &lf, d.WhenExpr); err != nil {
			return err
		} else if !ok {
			continue
		}
		n := notify.Notice{Kind: notify.KindOrg, ElementID: el.ID, ActorID: actor.MemberID, NoEmail: !d.Email}
		if err := addOrgRecipients(ctx, tx, el, &n, recipients); err != nil {
			return err
		}
		for id := range done {
			n.Exclude = append(n.Exclude, id)
		}
		got, err := notify.EmitPayload(ctx, tx, n, OrgNoticePayload{Event: event, Stage: stage, Process: d.Process, RuleID: d.ID, Message: d.Message})
		if err != nil {
			return err
		}
		for _, id := range got {
			done[id] = true
		}
	}
	return nil
}

// roleHolders: persone e gruppi che hanno uno dei ruoli (per chiave) sull'elemento.
func roleHolders(ctx context.Context, tx pgx.Tx, elementID string, roles []string) (members, groups []string, err error) {
	rows, err := elementsql.New(tx).ListRoleHolders(ctx, elementsql.ListRoleHoldersParams{ElementID: elementID, Roles: roles})
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		if r.MemberID != nil {
			members = append(members, *r.MemberID)
		}
		if r.GroupID != nil {
			groups = append(groups, *r.GroupID)
		}
	}
	return members, groups, nil
}

// ---------------------------------------------------------------------------------------------
// Lettura.

// OrgProcessOption è un processo su cui si può scrivere una regola, con le sue fasi.
type OrgProcessOption struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Type: la chiave del tipo di elemento del processo (per i dati della condizione).
	Type    string   `json:"type"`
	Phases  []string `json:"phases"`
	CanEdit bool     `json:"can_edit"`
}

// OrgChoice è una voce di una lista di scelta (ruolo o organo).
type OrgChoice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// OrgRuleList è la risposta dell'elenco.
type OrgRuleList struct {
	Items          []OrgRule          `json:"items"`
	Processes      []OrgProcessOption `json:"processes"`
	Roles          []OrgChoice        `json:"roles"`
	Bodies         []OrgChoice        `json:"bodies"`
	EmailAvailable bool               `json:"email_available"`
}

// orgRuleOf converte la riga letta in regola, con i destinatari decodificati.
func orgRuleOf(r elementsql.ListOrgRulesRow) (OrgRule, error) {
	recipients, err := DecodeRecipients(r.Recipients)
	return OrgRule{ID: r.ID, ProcessKey: r.ProcessKey, ProcessName: r.ProcessName, Event: r.Event, Stage: r.Stage, When: r.WhenExpr,
		Recipients: recipients, Email: r.Email, Message: r.Message, Enabled: r.Enabled, CreatedByName: r.CreatedByName,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, processID: r.ProcessID}, err
}

// ListOrgRules elenca le regole. Con un processo, le sue (serve poterlo configurare); senza,
// tutte, a chi è responsabile di almeno un processo (can_edit dice quali può cambiare).
func (s *Service) ListOrgRules(ctx context.Context, tx pgx.Tx, actor Actor, process string) (*OrgRuleList, error) {
	scope, err := RequireAnyConfigure(ctx, tx, actor, AreaProcesses)
	if err != nil {
		return nil, err
	}
	if process != "" {
		if err := RequireProcess(ctx, tx, actor, process); err != nil {
			return nil, err
		}
	}
	q := elementsql.New(tx)
	rows, err := q.ListOrgRules(ctx, sqlval.OptionalString(process))
	if err != nil {
		return nil, err
	}
	items := make([]OrgRule, 0, len(rows))
	for _, r := range rows {
		x, err := orgRuleOf(r)
		if err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	for i := range items {
		items[i].CanEdit = scope.Can(AreaProcesses, KindProcess, items[i].ProcessKey)
	}
	if err := nameOrgRecipients(ctx, tx, items); err != nil {
		return nil, err
	}
	out := &OrgRuleList{Items: items, EmailAvailable: notify.EmailEnabled()}
	if out.Processes, err = orgProcessOptions(ctx, tx, scope, process); err != nil {
		return nil, err
	}
	roles, err := ObjectRoles(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Roles = make([]OrgChoice, len(roles))
	for i, r := range roles {
		out.Roles[i] = OrgChoice(r)
	}
	bodies, err := q.ListActiveBodyChoices(ctx)
	if err != nil {
		return nil, err
	}
	out.Bodies = make([]OrgChoice, len(bodies))
	for i, b := range bodies {
		out.Bodies[i] = OrgChoice(b)
	}
	return out, nil
}

// orgProcessOptions: i processi (non archiviati) con le fasi della versione in vigore, o dell'ultima
// bozza se non ce n'è una pubblicata.
func orgProcessOptions(ctx context.Context, tx pgx.Tx, scope *ConfigScope, only string) ([]OrgProcessOption, error) {
	rows, err := elementsql.New(tx).ListOrgProcessOptions(ctx, only)
	if err != nil {
		return nil, err
	}
	list := make([]OrgProcessOption, len(rows))
	for i, r := range rows {
		list[i] = OrgProcessOption{Key: r.Key, Name: r.Name, Type: r.TypeKey, Phases: r.Phases}
	}
	for i := range list {
		list[i].CanEdit = scope.Can(AreaProcesses, KindProcess, list[i].Key)
	}
	return list, nil
}

// nameOrgRecipients scrive i nomi dei destinatari con una query per tipo (mai una per regola).
func nameOrgRecipients(ctx context.Context, tx pgx.Tx, rules []OrgRule) error {
	need := map[string][]string{}
	for _, r := range rules {
		for _, c := range r.Recipients {
			k := c.ID
			if c.Kind == OrgToRole {
				k = c.Key
			}
			need[c.Kind] = append(need[c.Kind], k)
		}
	}
	names := map[string]map[string]string{}
	for kind, ids := range need {
		m, err := OrgRecipientNames(ctx, tx, kind, ids)
		if err != nil {
			return err
		}
		names[kind] = m
	}
	for i := range rules {
		for j, c := range rules[i].Recipients {
			k := c.ID
			if c.Kind == OrgToRole {
				k = c.Key
			}
			rules[i].Recipients[j].Name = names[c.Kind][k]
		}
	}
	return nil
}

func getOrgRule(ctx context.Context, tx pgx.Tx, id string) (*OrgRule, error) {
	rows, err := elementsql.New(tx).GetOrgRule(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	r, err := orgRuleOf(elementsql.ListOrgRulesRow(rows[0]))
	if err != nil {
		return nil, err
	}
	list := []OrgRule{r}
	if err := nameOrgRecipients(ctx, tx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

// ---------------------------------------------------------------------------------------------
// Scrittura.

var ReUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// validateOrgRule controlla la regola e la rende pulita (testo senza spazi in testa e in coda,
// destinatari senza doppioni). processID è il processo a cui appartiene.
func validateOrgRule(ctx context.Context, tx pgx.Tx, processID string, in *OrgRuleInput) error {
	if !slices.Contains(OrgEvents, in.Event) {
		return InvalidParams("validation.org_notices.event", "event", nil, "evento non valido: %q", in.Event)
	}
	in.Stage = strings.TrimSpace(in.Stage)
	in.When = strings.TrimSpace(in.When)
	in.Message = strings.TrimSpace(in.Message)
	switch in.Event {
	case OrgCreated:
		in.Stage = ""
	case OrgPhaseEnter:
		if in.Stage == "" {
			return InvalidParams("validation.org_notices.stage_required", "stage", nil, "scegli la fase")
		}
	}
	if in.Stage != "" {
		ok, err := elementsql.New(tx).ProcessHasPhase(ctx, elementsql.ProcessHasPhaseParams{ProcessID: processID, Phase: in.Stage})
		if err != nil {
			return err
		}
		if !ok {
			return InvalidParams("validation.org_notices.stage_unknown", "stage", map[string]any{"stage": in.Stage}, "il processo non ha la fase %q", in.Stage)
		}
	}
	if in.When != "" {
		if _, err := ParseCondition(in.When); err != nil {
			return InvalidValue("when", "condizione non valida: %v", err)
		}
	}
	if utf8.RuneCountInString(in.Message) > orgMaxMessage {
		return TooLong("message", orgMaxMessage, "il testo è lungo al massimo %d caratteri", orgMaxMessage)
	}
	if len(in.Recipients) == 0 {
		return InvalidParams("validation.org_notices.no_recipients", "recipients", nil, "scegli almeno un destinatario")
	}
	if len(in.Recipients) > orgMaxRecipients {
		return InvalidParams("validation.org_notices.too_many", "recipients", map[string]any{"max": orgMaxRecipients}, "al massimo %d destinatari", orgMaxRecipients)
	}
	var clean []OrgRecipient
	seen := map[string]bool{}
	for _, r := range in.Recipients {
		c, arg, err := CheckOrgRecipient(ctx, tx, r)
		if err != nil {
			return err
		}
		if k := c.Kind + "|" + arg; !seen[k] {
			seen[k] = true
			clean = append(clean, c)
		}
	}
	in.Recipients = clean
	return nil
}

// CreateOrgRule crea una regola: serve poter configurare il processo.
func (s *Service) CreateOrgRule(ctx context.Context, tx pgx.Tx, actor Actor, in OrgRuleInput) (*OrgRule, error) {
	if err := RequireProcess(ctx, tx, actor, in.Process); err != nil {
		return nil, err
	}
	pid, _, err := ResolveProcess(ctx, tx, in.Process)
	if err != nil {
		return nil, err
	}
	if err := validateOrgRule(ctx, tx, pid, &in); err != nil {
		return nil, err
	}
	enabled := in.Enabled == nil || *in.Enabled
	recipients, err := json.Marshal(in.Recipients)
	if err != nil {
		return nil, err
	}
	id, err := elementsql.New(tx).InsertOrgRule(ctx, elementsql.InsertOrgRuleParams{ProcessID: pid, Event: in.Event, Stage: in.Stage,
		WhenExpr: in.When, Recipients: recipients, Email: in.Email, Message: in.Message, Enabled: enabled, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	r, err := getOrgRule(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := auditOrg(ctx, tx, actor, auditOrgCreate, r, nil, r.auditView()); err != nil {
		return nil, err
	}
	r.CanEdit = true
	return r, nil
}

// orgRuleFor carica la regola e controlla che l'attore configuri il suo processo. Chi non ha
// nessuna delega sui processi, o non è responsabile di quel processo, riceve «non consentito».
func orgRuleFor(ctx context.Context, tx pgx.Tx, actor Actor, id string) (*OrgRule, error) {
	if _, err := RequireAnyConfigure(ctx, tx, actor, AreaProcesses); err != nil {
		return nil, err
	}
	if !ReUUID.MatchString(id) {
		return nil, ErrNotFound
	}
	r, err := getOrgRule(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := RequireProcess(ctx, tx, actor, r.ProcessKey); err != nil {
		return nil, err
	}
	r.CanEdit = true
	return r, nil
}

// UpdateOrgRule sostituisce i campi della regola (il processo resta quello).
func (s *Service) UpdateOrgRule(ctx context.Context, tx pgx.Tx, actor Actor, id string, in OrgRuleInput) (*OrgRule, error) {
	before, err := orgRuleFor(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if err := validateOrgRule(ctx, tx, before.processID, &in); err != nil {
		return nil, err
	}
	enabled := before.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	recipients, err := json.Marshal(in.Recipients)
	if err != nil {
		return nil, err
	}
	if err := elementsql.New(tx).UpdateOrgRule(ctx, elementsql.UpdateOrgRuleParams{ID: id, Event: in.Event, Stage: in.Stage, WhenExpr: in.When,
		Recipients: recipients, Email: in.Email, Message: in.Message, Enabled: enabled, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	after, err := getOrgRule(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := auditOrg(ctx, tx, actor, auditOrgUpdate, after, before.auditView(), after.auditView()); err != nil {
		return nil, err
	}
	after.CanEdit = true
	return after, nil
}

// DeleteOrgRule cancella la regola.
func (s *Service) DeleteOrgRule(ctx context.Context, tx pgx.Tx, actor Actor, id string) error {
	before, err := orgRuleFor(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if err := elementsql.New(tx).DeleteOrgRule(ctx, id); err != nil {
		return err
	}
	return auditOrg(ctx, tx, actor, auditOrgDelete, before, before.auditView(), nil)
}

// auditOrg scrive l'evento con prima e dopo; `key` è la chiave del processo, così il riquadro
// «Ultime modifiche qui» della pagina del processo la trova.
func auditOrg(ctx context.Context, tx pgx.Tx, actor Actor, action string, r *OrgRule, before, after *OrgRuleView) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: auditOrgEntity, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		OrgRuleAudit{Key: r.ProcessKey, ProcessID: r.processID, Before: before, After: after})
}
