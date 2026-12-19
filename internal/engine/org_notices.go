package engine

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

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
	rows, err := tx.Query(ctx, `
		select r.id::text, r.when_expr, r.recipients, r.email, r.message, pd.name
		from process_versions pv
		join org_notification_rules r on r.tenant_id = pv.tenant_id and r.process_id = pv.process_id
		join process_definitions pd on pd.tenant_id = r.tenant_id and pd.id = r.process_id
		where pv.id = $1 and r.enabled and r.event = $2 and (r.stage = '' or r.stage = $3)
		order by r.email desc, r.created_at, r.id`, *el.ProcessVersionID, event, stage)
	if err != nil {
		return err
	}
	type due struct {
		id, when, message, process string
		recipients                 []OrgRecipient
		email                      bool
	}
	rules, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var d due
		err := r.Scan(&d.id, &d.when, &d.recipients, &d.email, &d.message, &d.process)
		return d, err
	})
	if err != nil || len(rules) == 0 {
		return err
	}
	var lf *lazyFacts
	done := map[string]bool{} // chi ha già l'avviso di questo evento
	for _, d := range rules {
		if d.when != "" {
			c, err := ParseCondition(d.when)
			if err != nil {
				continue // la regola si è scritta con una condizione valida: una illeggibile non è mai vera
			}
			if lf == nil {
				lf = &lazyFacts{s: s, el: el}
			}
			f, err := lf.get(ctx, tx)
			if err != nil {
				return err
			}
			if !c.Eval(f) {
				continue
			}
		}
		n := notify.Notice{Kind: notify.KindOrg, ElementID: el.ID, ActorID: actor.MemberID, NoEmail: !d.email,
			Payload: map[string]any{"event": event, "stage": stage, "process": d.process, "rule_id": d.id, "message": d.message}}
		var roles []string
		for _, r := range d.recipients {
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
		for id := range done {
			n.Exclude = append(n.Exclude, id)
		}
		got, err := notify.Emit(ctx, tx, n)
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
	rows, err := tx.Query(ctx, `select sh.member_id::text, sh.group_id::text
		from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = $1 and r.key = any($2::text[]) and assignment_active(sh.valid_from, sh.expires_at)`, elementID, roles)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m, g *string
		if err := rows.Scan(&m, &g); err != nil {
			return nil, nil, err
		}
		if m != nil {
			members = append(members, *m)
		}
		if g != nil {
			groups = append(groups, *g)
		}
	}
	return members, groups, rows.Err()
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

const orgRuleSelect = `
	select r.id::text, pd.key, pd.name, r.event, r.stage, r.when_expr, r.recipients, r.email, r.message, r.enabled,
	       (select m.display_name from members m where m.id = r.created_by), r.created_at, r.updated_at, r.process_id::text
	from org_notification_rules r join process_definitions pd on pd.tenant_id = r.tenant_id and pd.id = r.process_id`

func scanOrgRule(r pgx.CollectableRow) (OrgRule, error) {
	var x OrgRule
	err := r.Scan(&x.ID, &x.ProcessKey, &x.ProcessName, &x.Event, &x.Stage, &x.When, &x.Recipients, &x.Email, &x.Message, &x.Enabled,
		&x.CreatedByName, &x.CreatedAt, &x.UpdatedAt, &x.processID)
	if x.Recipients == nil {
		x.Recipients = []OrgRecipient{}
	}
	return x, err
}

// ListOrgRules elenca le regole. Con un processo, le sue (serve poterlo configurare); senza,
// tutte, a chi è responsabile di almeno un processo (can_edit dice quali può cambiare).
func (s *Service) ListOrgRules(ctx context.Context, tx pgx.Tx, actor Actor, process string) (*OrgRuleList, error) {
	scope, err := RequireAnyConfigure(ctx, tx, actor, AreaProcesses)
	if err != nil {
		return nil, err
	}
	var rows pgx.Rows
	if process != "" {
		if err := requireProcess(ctx, tx, actor, process); err != nil {
			return nil, err
		}
		rows, err = tx.Query(ctx, orgRuleSelect+` where pd.id::text = $1 or pd.key = $1 order by pd.name, r.created_at, r.id`, process)
	} else {
		rows, err = tx.Query(ctx, orgRuleSelect+` order by pd.name, r.created_at, r.id`)
	}
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanOrgRule)
	if err != nil {
		return nil, err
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
	for _, q := range []struct {
		dst *[]OrgChoice
		sql string
	}{
		{&out.Roles, `select key, name from roles where 'object' = any(scopes) order by name`},
		{&out.Bodies, `select id::text, name from governance_bodies where not archived order by name`},
	} {
		rs, err := tx.Query(ctx, q.sql)
		if err != nil {
			return nil, err
		}
		if *q.dst, err = pgx.CollectRows(rs, func(r pgx.CollectableRow) (OrgChoice, error) {
			var c OrgChoice
			return c, r.Scan(&c.Key, &c.Name)
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// orgProcessOptions: i processi (non archiviati) con le fasi della versione in vigore, o dell'ultima
// bozza se non ce n'è una pubblicata.
func orgProcessOptions(ctx context.Context, tx pgx.Tx, scope *ConfigScope, only string) ([]OrgProcessOption, error) {
	rows, err := tx.Query(ctx, `
		select pd.key, pd.name, (select et.key from element_types et where et.tenant_id = pd.tenant_id and et.id = pd.type_id), coalesce((
			select array_agg(ph.value->>'name' order by ph.ord)
			from (select id from process_versions where process_id = pd.id order by (status = 'published') desc, number desc limit 1) v
			join process_versions pv on pv.id = v.id,
			jsonb_array_elements(coalesce(pv.definition->'phases', '[]'::jsonb)) with ordinality as ph(value, ord)
		), '{}')
		from process_definitions pd where not pd.archived and ($1 = '' or pd.key = $1 or pd.id::text = $1)
		order by pd.name`, only)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (OrgProcessOption, error) {
		var o OrgProcessOption
		return o, r.Scan(&o.Key, &o.Name, &o.Type, &o.Phases)
	})
	if err != nil {
		return nil, err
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
	queries := map[string]string{
		OrgToGroup:  `select id::text, name from groups where id::text = any($1)`,
		OrgToMember: `select id::text, display_name from members where id::text = any($1)`,
		OrgToBody:   `select id::text, name from governance_bodies where id::text = any($1)`,
		OrgToRole:   `select key, name from roles where 'object' = any(scopes) and key = any($1)`,
	}
	names := map[string]map[string]string{}
	for kind, ids := range need {
		rows, err := tx.Query(ctx, queries[kind], ids)
		if err != nil {
			return err
		}
		names[kind] = map[string]string{}
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return err
			}
			names[kind][id] = name
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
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
	rows, err := tx.Query(ctx, orgRuleSelect+` where r.id::text = $1`, id)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, scanOrgRule)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	if err := nameOrgRecipients(ctx, tx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

// auditView è la regola com'è nel registro: tutti i campi, senza i nomi (nel registro solo identificativi).
func (r *OrgRule) auditView() map[string]any {
	rec := make([]OrgRecipient, len(r.Recipients))
	for i, c := range r.Recipients {
		rec[i] = OrgRecipient{Kind: c.Kind, ID: c.ID, Key: c.Key}
	}
	return map[string]any{"event": r.Event, "stage": r.Stage, "when": r.When, "recipients": rec,
		"email": r.Email, "message": r.Message, "enabled": r.Enabled}
}

// ---------------------------------------------------------------------------------------------
// Scrittura.

var reUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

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
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from process_versions pv,
			jsonb_array_elements(coalesce(pv.definition->'phases', '[]'::jsonb)) ph
			where pv.process_id = $1 and ph->>'name' = $2)`, processID, in.Stage).Scan(&ok); err != nil {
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
		c := OrgRecipient{Kind: r.Kind}
		var q string
		var arg string
		switch r.Kind {
		case OrgToGroup:
			c.ID, q = strings.ToLower(strings.TrimSpace(r.ID)), `select exists (select 1 from groups where id = $1::uuid)`
		case OrgToMember:
			c.ID, q = strings.ToLower(strings.TrimSpace(r.ID)), `select exists (select 1 from members where id = $1::uuid and status = 'active')`
		case OrgToBody:
			c.ID, q = strings.ToLower(strings.TrimSpace(r.ID)), `select exists (select 1 from governance_bodies where id = $1::uuid and not archived)`
		case OrgToRole:
			c.Key, q = strings.TrimSpace(r.Key), `select exists (select 1 from roles where 'object' = any(scopes) and key = $1)`
		default:
			return InvalidParams("validation.org_notices.recipient_kind", "recipients", nil, "tipo di destinatario non valido: %q", r.Kind)
		}
		arg = c.ID
		if r.Kind == OrgToRole {
			arg = c.Key
		} else if !reUUID.MatchString(c.ID) {
			return InvalidParams("validation.org_notices.recipient_unknown", "recipients", map[string]any{"kind": r.Kind}, "destinatario inesistente")
		}
		var ok bool
		if err := tx.QueryRow(ctx, q, arg).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return InvalidParams("validation.org_notices.recipient_unknown", "recipients", map[string]any{"kind": r.Kind}, "destinatario inesistente")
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
	if err := requireProcess(ctx, tx, actor, in.Process); err != nil {
		return nil, err
	}
	pid, _, err := resolveProcess(ctx, tx, in.Process)
	if err != nil {
		return nil, err
	}
	if err := validateOrgRule(ctx, tx, pid, &in); err != nil {
		return nil, err
	}
	enabled := in.Enabled == nil || *in.Enabled
	var id string
	if err := tx.QueryRow(ctx, `insert into org_notification_rules (tenant_id, process_id, event, stage, when_expr, recipients, email, message, enabled, created_by, updated_by)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9::uuid, $9::uuid) returning id::text`,
		pid, in.Event, in.Stage, in.When, in.Recipients, in.Email, in.Message, enabled, sqlval.Nullable(actor.MemberID)).Scan(&id); err != nil {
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
	if !reUUID.MatchString(id) {
		return nil, ErrNotFound
	}
	r, err := getOrgRule(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := requireProcess(ctx, tx, actor, r.ProcessKey); err != nil {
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
	if _, err := tx.Exec(ctx, `update org_notification_rules set event = $2, stage = $3, when_expr = $4, recipients = $5, email = $6,
		message = $7, enabled = $8, updated_by = $9::uuid, updated_at = now() where id = $1`,
		id, in.Event, in.Stage, in.When, in.Recipients, in.Email, in.Message, enabled, sqlval.Nullable(actor.MemberID)); err != nil {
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
	if _, err := tx.Exec(ctx, `delete from org_notification_rules where id = $1`, id); err != nil {
		return err
	}
	return auditOrg(ctx, tx, actor, auditOrgDelete, before, before.auditView(), nil)
}

// auditOrg scrive l'evento con prima e dopo; `key` è la chiave del processo, così il riquadro
// «Ultime modifiche qui» della pagina del processo la trova.
func auditOrg(ctx context.Context, tx pgx.Tx, actor Actor, action string, r *OrgRule, before, after map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: auditOrgEntity, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"key": r.ProcessKey, "process_id": r.processID, "before": before, "after": after}})
}
