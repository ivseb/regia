package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// «Quattro occhi» sulle modifiche sensibili alla configurazione (docs/development/four-eyes.md).
//
// Chi ha la delega d'area o d'oggetto prepara la modifica come proposta; per metterla in vigore
// serve la firma di un secondo responsabile dello stesso oggetto o dell'amministratore (mai di
// chi l'ha preparata). L'amministratore pubblica direttamente e l'audit lo segna «senza seconda
// approvazione». Le altre modifiche si applicano subito, come prima.
//
// Come ci si aggancia: un modulo registra con Register ciò che è sensibile (una «voce»: kind),
// dicendo come si applica (Apply = la sua funzione di salvataggio di sempre), come si legge lo
// stato attuale (Current, da cui nasce l'impronta) e chi può approvare. La rotta chiama poi
// SubmitOrApply al posto della funzione di salvataggio.

// Errori che l'API traduce.
var (
	// ErrProposalClosed: la proposta non è più in attesa (409).
	ErrProposalClosed = errors.New("la proposta è già stata decisa o ritirata")
	// ErrProposalStale: l'oggetto è cambiato dopo la proposta; va rifatta (409).
	ErrProposalStale = errors.New("l'oggetto è cambiato dopo la proposta: va rifatta")
)

// SensitiveChange è una frase di «Cosa cambia»: un codice con i suoi parametri, tradotto
// dall'interfaccia (come le modifiche di «Chi approva»).
type SensitiveChange struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// Sensitive descrive una voce sensibile del registro.
type Sensitive struct {
	// Kind: identificativo stabile della voce («approval_policy», «gate_policy»...).
	Kind string
	// Area: area di configurazione (AreaProcesses...) oppure un modulo senza responsabili
	// (risk, grc): in quel caso chi approva ha uno dei permessi di Perms.
	Area string
	// ObjectKind: tipo di oggetto delegabile per CanConfigure (KindProcess...); vuoto = area intera.
	ObjectKind string
	// Perms: permessi che danno tutta l'area (oltre a tenant.admin e ai permessi d'area del motore).
	Perms []string
	// Default: sensibile se l'organizzazione non ha scelto un elenco suo.
	Default bool
	// Can sostituisce la regola predefinita («l'attore configura l'oggetto»).
	Can func(ctx context.Context, tx pgx.Tx, actor Actor, key string) (bool, error)
	// Applies: la voce è sensibile solo per certi contenuti (es. processi con approvazioni).
	Applies func(ctx context.Context, tx pgx.Tx, key string, payload json.RawMessage) (bool, error)
	// Title: nome dell'oggetto, da mostrare vicino al tipo di voce.
	Title func(ctx context.Context, tx pgx.Tx, key string, payload json.RawMessage) string
	// Current: lo stato attuale dell'oggetto. Se cambia dopo la proposta, la proposta è superata.
	Current func(ctx context.Context, tx pgx.Tx, key string) (any, error)
	// Changes: le frasi di «Cosa cambia» (facoltativo).
	Changes func(ctx context.Context, tx pgx.Tx, actor Actor, key string, payload json.RawMessage) ([]SensitiveChange, error)
	// Apply chiama la funzione di salvataggio di sempre con l'input della proposta. Restituisce
	// ciò che la rotta rispondeva prima.
	Apply func(ctx context.Context, tx pgx.Tx, actor Actor, key string, payload json.RawMessage) (any, error)
	// Rebase (facoltativo): con una proposta ancora in attesa sullo stesso oggetto, la nuova parte
	// dal contenuto di quella e ci aggiunge la sua modifica (due esclusioni di
	// perimetro di fila non si cancellano a vicenda). Riceve il payload in attesa e quello nuovo,
	// costruito sulla configurazione in vigore; restituisce il payload della nuova proposta.
	Rebase func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error)
}

// FourEyes è il registro delle voci sensibili e il punto unico che le decide.
type FourEyes struct {
	mu       sync.RWMutex
	handlers map[string]*Sensitive
	order    []string
}

// NewFourEyes crea un registro vuoto.
func NewFourEyes() *FourEyes { return &FourEyes{handlers: map[string]*Sensitive{}} }

// Register aggiunge (o sostituisce) una voce.
func (f *FourEyes) Register(h Sensitive) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.handlers[h.Kind]; !ok {
		f.order = append(f.order, h.Kind)
	}
	f.handlers[h.Kind] = &h
}

func (f *FourEyes) handler(kind string) (*Sensitive, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	h, ok := f.handlers[kind]
	if !ok {
		return nil, InvalidCode("validation.four_eyes.kind", "kind", "voce sensibile sconosciuta")
	}
	return h, nil
}

// Kinds elenca le voci registrate, nell'ordine di registrazione.
func (f *FourEyes) Kinds() []Sensitive {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]Sensitive, 0, len(f.order))
	for _, k := range f.order {
		out = append(out, *f.handlers[k])
	}
	return out
}

// ---------------------------------------------------------------------------
// Chi può

// canObject: l'attore configura quell'oggetto (amministratore compreso). Il controllo non
// guarda chi ha proposto.
func (f *FourEyes) canObject(ctx context.Context, tx pgx.Tx, h *Sensitive, a Actor, key string) (bool, error) {
	if a.Has(permTenantAdminKey) {
		return true, nil
	}
	if h.Can != nil {
		return h.Can(ctx, tx, a, key)
	}
	for _, p := range h.Perms {
		if a.Has(p) {
			return true, nil
		}
	}
	if _, ok := AreaKinds[h.Area]; ok {
		return CanConfigure(ctx, tx, a, h.Area, h.ObjectKind, key)
	}
	return false, nil
}

// impliedBy: i permessi che, per implicazione, danno p (e «*»).
func impliedBy(perms ...string) []string {
	out := []string{"*", permTenantAdminKey}
	for _, q := range rbac.Known {
		ex := rbac.Expand([]string{q})
		for _, p := range perms {
			if slices.Contains(ex, p) && !slices.Contains(out, q) {
				out = append(out, q)
			}
		}
	}
	return out
}

// memberActor costruisce l'attore di un membro con i suoi permessi globali, come al login.
func memberActor(ctx context.Context, tx pgx.Tx, memberID string) (Actor, error) {
	var perms []string
	err := tx.QueryRow(ctx, `select coalesce(array_agg(distinct p), '{}') from (
		select unnest(r.permissions) p from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null
		  and assignment_active(ra.valid_from, ra.expires_at)
		  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1::uuid)) x`, memberID).Scan(&perms)
	if err != nil {
		return Actor{}, err
	}
	rules, err := rbac.Governance(ctx, tx)
	return Actor{MemberID: memberID, Permissions: rules.Permissions(perms)}, err
}

// approvers elenca i membri che possono approvare la proposta: chi configura lo stesso oggetto,
// tranne chi l'ha preparata (l'amministratore compreso: ha un'altra strada).
func (f *FourEyes) approvers(ctx context.Context, tx pgx.Tx, h *Sensitive, key, proposer string) ([]string, error) {
	perms := []string{}
	if p := areaPerm[h.Area]; p != "" {
		perms = append(perms, p)
	}
	perms = append(perms, h.Perms...)
	rows, err := tx.Query(ctx, `
		select m.id::text from members m
		where m.status = 'active' and m.member_type not in ('requester', 'service')
		  and (exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		               where ra.space_id is null and ra.element_id is null and ra.unit_id is null and r.permissions && $1::text[]
		                 and assignment_active(ra.valid_from, ra.expires_at)
		                 and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
		    or exists (select 1 from config_owners o where o.area = $2
		               and (o.member_id = m.id or o.group_id in (select member_groups(m.id)))
		               and (o.kind = '' or (o.kind = $3 and o.key = $4))))`,
		impliedBy(perms...), h.Area, h.ObjectKind, key)
	if err != nil {
		return nil, err
	}
	cands, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range cands {
		if id == proposer {
			continue
		}
		a, err := memberActor(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if ok, err := f.canObject(ctx, tx, h, a, key); err != nil {
			return nil, err
		} else if ok {
			out = append(out, id)
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// L'elenco delle cose sensibili

// SensitiveItem è una voce con l'impostazione dell'organizzazione.
type SensitiveItem struct {
	Kind    string `json:"kind"`
	Area    string `json:"area"`
	Enabled bool   `json:"enabled"`
	Default bool   `json:"default"`
}

// SensitiveSettings: le voci e se l'organizzazione le ha personalizzate.
type SensitiveSettings struct {
	Items      []SensitiveItem `json:"items"`
	Customized bool            `json:"customized"`
}

func (f *FourEyes) enabled(ctx context.Context, tx pgx.Tx) (map[string]bool, bool, error) {
	var kinds []string
	err := tx.QueryRow(ctx, `select kinds from config_sensitive_settings`).Scan(&kinds)
	if errors.Is(err, pgx.ErrNoRows) {
		out := map[string]bool{}
		f.mu.RLock()
		for k, h := range f.handlers {
			out[k] = h.Default
		}
		f.mu.RUnlock()
		return out, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	out := map[string]bool{}
	for _, k := range kinds {
		out[k] = true
	}
	return out, true, nil
}

// Settings legge l'elenco (chiunque configuri qualcosa lo può vedere).
func (f *FourEyes) Settings(ctx context.Context, tx pgx.Tx) (*SensitiveSettings, error) {
	on, custom, err := f.enabled(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &SensitiveSettings{Items: []SensitiveItem{}, Customized: custom}
	for _, h := range f.Kinds() {
		out.Items = append(out.Items, SensitiveItem{Kind: h.Kind, Area: h.Area, Enabled: on[h.Kind], Default: h.Default})
	}
	return out, nil
}

// SaveSettings sostituisce l'elenco delle voci sensibili. Solo tenant.admin.
func (f *FourEyes) SaveSettings(ctx context.Context, tx pgx.Tx, actor Actor, kinds []string) (*SensitiveSettings, error) {
	if !actor.Has(permTenantAdminKey) {
		return nil, ErrForbidden
	}
	clean := []string{}
	for _, k := range kinds {
		if _, err := f.handler(k); err != nil {
			return nil, err
		}
		if !slices.Contains(clean, k) {
			clean = append(clean, k)
		}
	}
	var by any
	if IsUUID(actor.MemberID) {
		by = actor.MemberID
	}
	if _, err := tx.Exec(ctx, `insert into config_sensitive_settings (tenant_id, kinds, updated_by, updated_at) values (app_tenant(), $1, $2, now())
		on conflict (tenant_id) do update set kinds = excluded.kinds, updated_by = excluded.updated_by, updated_at = now()`, clean, by); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "config.sensitive.update", EntityType: "config_sensitive",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"kinds": clean}}); err != nil {
		return nil, err
	}
	return f.Settings(ctx, tx)
}

// IsSensitive dice se questa modifica passerebbe dai quattro occhi per chi non è amministratore.
func (f *FourEyes) IsSensitive(ctx context.Context, tx pgx.Tx, kind, key string, payload any) (bool, error) {
	h, err := f.handler(kind)
	if err != nil {
		return false, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	return f.sensitive(ctx, tx, h, key, raw)
}

func (f *FourEyes) sensitive(ctx context.Context, tx pgx.Tx, h *Sensitive, key string, raw json.RawMessage) (bool, error) {
	on, _, err := f.enabled(ctx, tx)
	if err != nil {
		return false, err
	}
	if !on[h.Kind] {
		return false, nil
	}
	if h.Applies != nil {
		return h.Applies(ctx, tx, key, raw)
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// Proporre o applicare

// Submission è l'esito di SubmitOrApply: o la modifica è già in vigore (Applied, con ciò che la
// funzione di salvataggio ha restituito in Value) o è stata creata una proposta (ProposalID).
type Submission struct {
	Applied    bool   `json:"applied"`
	ProposalID string `json:"proposal_id,omitempty"`
	Value      any    `json:"-"`
}

// SubmitOrApply è il punto unico: la rotta passa di qui al posto della funzione di salvataggio.
//   - modifica non sensibile: la applica subito (chiama Apply, che fa i suoi controlli);
//   - amministratore: la applica subito e scrive l'audit «config.change.skipped» con
//     four_eyes = "skipped" (senza seconda approvazione);
//   - altri: prova la modifica in una transazione annidata e la annulla (così gli errori di
//     validazione arrivano subito, senza scrivere due volte la logica), poi crea la proposta.
//
// payload è l'input della funzione di salvataggio (serializzato in JSON). key identifica
// l'oggetto («» se la voce riguarda un'area intera).
func (f *FourEyes) SubmitOrApply(ctx context.Context, tx pgx.Tx, actor Actor, kind, key string, payload any) (*Submission, error) {
	h, err := f.handler(kind)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	sens, err := f.sensitive(ctx, tx, h, key, raw)
	if err != nil {
		return nil, err
	}
	if !sens {
		v, err := h.Apply(ctx, tx, actor, key, raw)
		return &Submission{Applied: true, Value: v}, err
	}
	if actor.Has(permTenantAdminKey) {
		if ActsAsAdmin(actor) {
			rules, e := rbac.Governance(ctx, tx)
			if e != nil {
				return nil, e
			}
			if rules.ConfigReason && ByAdminReasonOf(ctx) == "" {
				return nil, ErrByAdminReason("")
			}
			if e = QueueAdminReview(ctx, tx, actor, "config.change.skipped · "+kind+" · "+key, "", ByAdminReasonOf(ctx)); e != nil {
				return nil, e
			}
		}
		v, err := h.Apply(ctx, tx, actor, key, raw)
		if err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "config.change.skipped", EntityType: "config_change",
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"sensitive_kind": kind, "area": h.Area, "kind": h.ObjectKind, "key": key, "four_eyes": "skipped", "reason": ByAdminReasonOf(ctx)}}); err != nil {
			return nil, err
		}
		return &Submission{Applied: true, Value: v}, nil
	}
	// Una proposta in attesa sullo stesso oggetto: la nuova riparte dal suo contenuto.
	if h.Rebase != nil {
		var pending json.RawMessage
		err := tx.QueryRow(ctx, `select payload from config_proposals where sensitive_kind = $1 and key = $2 and status = 'pending'
			order by proposed_at desc limit 1`, kind, key).Scan(&pending)
		switch {
		case err == nil:
			if raw, err = h.Rebase(ctx, tx, key, pending, raw); err != nil {
				return nil, err
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}
	// Prova: chi non può, o manda dati sbagliati, lo sa subito.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	_, applyErr := h.Apply(ctx, sp, actor, key, raw)
	_ = sp.Rollback(ctx)
	if applyErr != nil {
		return nil, applyErr
	}
	cur, err := h.Current(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	before, base, err := snapshotOf(cur)
	if err != nil {
		return nil, err
	}
	var changes []SensitiveChange
	if h.Changes != nil {
		if changes, err = h.Changes(ctx, tx, actor, key, raw); err != nil {
			return nil, err
		}
	}
	if changes == nil {
		changes = []SensitiveChange{}
	}
	chRaw, _ := json.Marshal(changes)
	title := key
	if h.Title != nil {
		if t := h.Title(ctx, tx, key, raw); t != "" {
			title = t
		}
	}
	if title == "" {
		title = kind
	}
	if len(title) > 300 {
		title = title[:300]
	}
	// Una proposta nuova prende il posto di quella ancora in attesa sullo stesso oggetto (con Rebase
	// ne porta con sé il contenuto).
	var old []string
	rows, err := tx.Query(ctx, `update config_proposals set status = 'superseded', decided_at = now(), decision_note = 'Sostituita da una proposta più recente'
		where sensitive_kind = $1 and key = $2 and status = 'pending' returning id::text`, kind, key)
	if err != nil {
		return nil, err
	}
	if old, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	var by any
	if IsUUID(actor.MemberID) {
		by = actor.MemberID
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into config_proposals (tenant_id, id, sensitive_kind, area, kind, key, title, payload, base, before, changes, proposed_by)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, kind, h.Area, h.ObjectKind, key, title, raw, base, before, chRaw, by); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "config.proposal.create", EntityType: "config_proposal", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"sensitive_kind": kind, "area": h.Area, "kind": h.ObjectKind, "key": key, "title": title, "superseded": old}}); err != nil {
		return nil, err
	}
	to, err := f.approvers(ctx, tx, h, key, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if _, err := notify.EmitDirect(ctx, tx, notify.KindConfigChange, to, map[string]any{
		"event": "proposed", "proposal_id": id, "sensitive_kind": kind, "title": title, "by": nameOf(ctx, tx, actor.MemberID)}); err != nil {
		return nil, err
	}
	return &Submission{ProposalID: id}, nil
}

// snapshotOf serializza lo stato attuale e ne ricava l'impronta.
func snapshotOf(cur any) (json.RawMessage, string, error) {
	raw, err := json.Marshal(cur)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}

func nameOf(ctx context.Context, tx pgx.Tx, memberID string) string {
	if !IsUUID(memberID) {
		return ""
	}
	var n string
	_ = tx.QueryRow(ctx, `select display_name from members where id = $1::uuid`, memberID).Scan(&n)
	return n
}

// ---------------------------------------------------------------------------
// Le proposte

// Proposal è una proposta, come la vede chi la legge.
type Proposal struct {
	ID            string          `json:"id"`
	SensitiveKind string          `json:"sensitive_kind"`
	Area          string          `json:"area"`
	Kind          string          `json:"kind"`
	Key           string          `json:"key"`
	Title         string          `json:"title"`
	Status        string          `json:"status"`
	ProposedBy    *string         `json:"proposed_by"`
	ProposedByID  *string         `json:"proposed_by_id"`
	ProposedAt    time.Time       `json:"proposed_at"`
	DecidedBy     *string         `json:"decided_by"`
	DecidedAt     *time.Time      `json:"decided_at"`
	DecisionNote  *string         `json:"decision_note"`
	Changes       json.RawMessage `json:"changes"`
	Before        json.RawMessage `json:"before,omitempty"`
	After         json.RawMessage `json:"after,omitempty"`
	// Per chi legge.
	CanApprove  bool `json:"can_approve"`
	CanWithdraw bool `json:"can_withdraw"`
	// Stale: l'oggetto è cambiato dopo la proposta (solo nel dettaglio).
	Stale bool `json:"stale,omitempty"`
}

const selectProposal = `select p.id::text, p.sensitive_kind, p.area, p.kind, p.key, p.title, p.status, pm.display_name, p.proposed_by::text,
	p.proposed_at, dm.display_name, p.decided_at, p.decision_note, p.changes, p.before, p.payload, p.base
	from config_proposals p
	left join members pm on pm.tenant_id = p.tenant_id and pm.id = p.proposed_by
	left join members dm on dm.tenant_id = p.tenant_id and dm.id = p.decided_by`

type proposalRow struct {
	Proposal
	payload json.RawMessage
	base    string
}

func scanProposal(r pgx.CollectableRow) (proposalRow, error) {
	var x proposalRow
	err := r.Scan(&x.ID, &x.SensitiveKind, &x.Area, &x.Kind, &x.Key, &x.Title, &x.Status, &x.ProposedBy, &x.ProposedByID,
		&x.ProposedAt, &x.DecidedBy, &x.DecidedAt, &x.DecisionNote, &x.Changes, &x.Before, &x.payload, &x.base)
	return x, err
}

// decorate calcola i permessi di chi legge. Una proposta di una voce non più registrata si vede
// solo all'amministratore.
func (f *FourEyes) decorate(ctx context.Context, tx pgx.Tx, actor Actor, x *proposalRow) (visible bool, err error) {
	mine := IsUUID(actor.MemberID) && x.ProposedByID != nil && *x.ProposedByID == actor.MemberID
	admin := actor.Has(permTenantAdminKey)
	x.CanWithdraw = (mine || ActsAsAdmin(actor)) && x.Status == "pending" // chi amministra la ritira d'ufficio (Withdraw)
	h, herr := f.handler(x.SensitiveKind)
	can := admin
	if herr == nil && !admin {
		if can, err = f.canObject(ctx, tx, h, actor, x.Key); err != nil {
			return false, err
		}
	}
	x.CanApprove = x.Status == "pending" && can && (admin || !mine)
	return mine || can, nil
}

// ProposalFilter restringe l'elenco.
type ProposalFilter struct {
	Status string // vuoto = in attesa
	Kind   string // voce sensibile
	Key    string
	Mine   bool // solo le mie
	ToDo   bool // solo quelle che posso approvare
	Limit  int
}

// Proposals elenca le proposte che l'attore può vedere (le sue e quelle del suo perimetro).
func (f *FourEyes) Proposals(ctx context.Context, tx pgx.Tx, actor Actor, flt ProposalFilter) ([]Proposal, error) {
	status := flt.Status
	if status == "" {
		status = "pending"
	}
	rows, err := tx.Query(ctx, selectProposal+`
		where ($1 = 'all' or p.status = $1) and ($2 = '' or p.sensitive_kind = $2) and ($3 = '' or p.key = $3)
		order by p.proposed_at desc limit 500`, status, flt.Kind, flt.Key)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, scanProposal)
	if err != nil {
		return nil, err
	}
	out := []Proposal{}
	for i := range all {
		vis, err := f.decorate(ctx, tx, actor, &all[i])
		if err != nil {
			return nil, err
		}
		mine := all[i].ProposedByID != nil && *all[i].ProposedByID == actor.MemberID
		if !vis || (flt.Mine && !mine) || (flt.ToDo && !all[i].CanApprove) {
			continue
		}
		out = append(out, all[i].Proposal)
		if flt.Limit > 0 && len(out) >= flt.Limit {
			break
		}
	}
	return out, nil
}

// ProposalByID legge una proposta con il prima e il dopo (per «Cosa cambia») e dice se è superata.
func (f *FourEyes) ProposalByID(ctx context.Context, tx pgx.Tx, actor Actor, id string) (*Proposal, error) {
	x, err := f.load(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	vis, err := f.decorate(ctx, tx, actor, x)
	if err != nil {
		return nil, err
	}
	if !vis {
		return nil, ErrNotFound
	}
	x.After = x.payload
	if x.Status == "pending" {
		if h, err := f.handler(x.SensitiveKind); err == nil {
			cur, err := h.Current(ctx, tx, x.Key)
			if err != nil {
				return nil, err
			}
			if _, base, err := snapshotOf(cur); err == nil && base != x.base {
				x.Stale = true
			}
		}
	}
	return &x.Proposal, nil
}

func (f *FourEyes) load(ctx context.Context, tx pgx.Tx, id string, lock bool) (*proposalRow, error) {
	if !IsUUID(id) {
		return nil, ErrNotFound
	}
	q := selectProposal + ` where p.id = $1::uuid`
	if lock {
		q += ` for update of p`
	}
	rows, err := tx.Query(ctx, q, id)
	if err != nil {
		return nil, err
	}
	x, err := pgx.CollectOneRow(rows, scanProposal)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// Decision è l'esito di Approve o Reject.
type Decision struct {
	Proposal *Proposal
	// Value: ciò che la funzione di salvataggio ha restituito (solo Approve).
	Value any
	// Stale: l'oggetto era cambiato dopo la proposta; la proposta è stata segnata «superata» e
	// la modifica non è stata applicata (l'API risponde 409 e la transazione va confermata).
	Stale bool
}

func (f *FourEyes) decideAudit(ctx context.Context, tx pgx.Tx, actor Actor, x *proposalRow, action, fe string, extra map[string]any) error {
	p := map[string]any{"sensitive_kind": x.SensitiveKind, "area": x.Area, "kind": x.Kind, "key": x.Key, "title": x.Title, "four_eyes": fe}
	for k, v := range extra {
		p[k] = v
	}
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "config_proposal", EntityID: x.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: p})
}

func (f *FourEyes) finish(ctx context.Context, tx pgx.Tx, actor Actor, x *proposalRow, status, note, event string) error {
	var by any
	if IsUUID(actor.MemberID) {
		by = actor.MemberID
	}
	var n any
	if note != "" {
		n = note
	}
	if _, err := tx.Exec(ctx, `update config_proposals set status = $2, decided_by = $3, decided_at = now(), decision_note = $4 where id = $1::uuid`, x.ID, status, by, n); err != nil {
		return err
	}
	// Avviso a chi ha proposto (se non è lui a decidere, come il ritiro).
	if x.ProposedByID != nil && *x.ProposedByID != actor.MemberID {
		if _, err := notify.EmitDirect(ctx, tx, notify.KindConfigChange, []string{*x.ProposedByID}, map[string]any{
			"event": event, "proposal_id": x.ID, "sensitive_kind": x.SensitiveKind, "title": x.Title, "by": nameOf(ctx, tx, actor.MemberID), "note": note}); err != nil {
			return err
		}
	}
	return nil
}

// Approve mette in vigore la proposta: richiama Apply della voce con l'input conservato e con
// l'attore che approva. Non può approvare chi l'ha preparata (salvo l'amministratore).
func (f *FourEyes) Approve(ctx context.Context, tx pgx.Tx, actor Actor, id string) (*Decision, error) {
	x, err := f.load(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if x.Status != "pending" {
		return nil, ErrProposalClosed
	}
	h, err := f.handler(x.SensitiveKind)
	if err != nil {
		return nil, err
	}
	if _, err := f.decorate(ctx, tx, actor, x); err != nil {
		return nil, err
	}
	if !x.CanApprove {
		return nil, ErrForbidden
	}
	cur, err := h.Current(ctx, tx, x.Key)
	if err != nil {
		return nil, err
	}
	if _, base, err := snapshotOf(cur); err != nil {
		return nil, err
	} else if base != x.base {
		if err := f.finish(ctx, tx, actor, x, "superseded", "L'oggetto è cambiato dopo la proposta", "superseded"); err != nil {
			return nil, err
		}
		if err := f.decideAudit(ctx, tx, actor, x, "config.proposal.superseded", "stale", nil); err != nil {
			return nil, err
		}
		p, err := f.ProposalByID(ctx, tx, actor, id)
		return &Decision{Proposal: p, Stale: true}, err
	}
	v, err := h.Apply(ctx, tx, actor, x.Key, x.payload)
	if err != nil {
		return nil, err
	}
	if err := f.finish(ctx, tx, actor, x, "approved", "", "approved"); err != nil {
		return nil, err
	}
	if err := f.decideAudit(ctx, tx, actor, x, "config.proposal.approve", "approved", map[string]any{"proposed_by": x.ProposedByID}); err != nil {
		return nil, err
	}
	p, err := f.ProposalByID(ctx, tx, actor, id)
	return &Decision{Proposal: p, Value: v}, err
}

// Reject respinge la proposta; la motivazione è obbligatoria.
func (f *FourEyes) Reject(ctx context.Context, tx pgx.Tx, actor Actor, id, note string) (*Proposal, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, Required("note", "scrivi perché la rifiuti")
	}
	if len(note) > 2000 {
		return nil, TooLong("note", 2000, "la motivazione è lunga al massimo 2000 caratteri")
	}
	x, err := f.load(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if x.Status != "pending" {
		return nil, ErrProposalClosed
	}
	if _, err := f.decorate(ctx, tx, actor, x); err != nil {
		return nil, err
	}
	if !x.CanApprove {
		return nil, ErrForbidden
	}
	if err := f.finish(ctx, tx, actor, x, "rejected", note, "rejected"); err != nil {
		return nil, err
	}
	if err := f.decideAudit(ctx, tx, actor, x, "config.proposal.reject", "rejected", nil); err != nil {
		return nil, err
	}
	return f.ProposalByID(ctx, tx, actor, id)
}

// Withdraw ritira la proposta: chi l'ha preparata, o d'ufficio chi amministra l'organizzazione.
func (f *FourEyes) Withdraw(ctx context.Context, tx pgx.Tx, actor Actor, id string) (*Proposal, error) {
	x, err := f.load(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if x.Status != "pending" {
		return nil, ErrProposalClosed
	}
	if x.ProposedByID == nil || *x.ProposedByID != actor.MemberID {
		// Chi amministra l'organizzazione ritira d'ufficio anche la proposta di un altro (ufficio.go).
		if !ActsAsAdmin(actor) {
			return nil, ErrForbidden
		}
		var by []string
		if x.ProposedByID != nil {
			by = []string{*x.ProposedByID}
		}
		if err := RecordByAdmin(ctx, tx, actor, ByAdmin{Action: "config.proposal.withdraw", InPlaceOf: "chi ha preparato la proposta",
			Members: by, Extra: map[string]any{"proposal_id": x.ID}}); err != nil {
			return nil, err
		}
	}
	if err := f.finish(ctx, tx, actor, x, "withdrawn", "", "withdrawn"); err != nil {
		return nil, err
	}
	if err := f.decideAudit(ctx, tx, actor, x, "config.proposal.withdraw", "withdrawn", nil); err != nil {
		return nil, err
	}
	return f.ProposalByID(ctx, tx, actor, id)
}

// Describe è una riga di testo per le notifiche e i log: «type: titolo».
func (p Proposal) Describe() string { return fmt.Sprintf("%s: %s", p.SensitiveKind, p.Title) }

// HashOf calcola l'impronta di un valore (per chi costruisce Current da solo).
func HashOf(v any) string {
	_, h, _ := snapshotOf(v)
	return h
}
