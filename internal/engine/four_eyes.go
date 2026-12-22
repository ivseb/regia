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

	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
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
	perms, err := auth.PermissionsOf(ctx, tx, memberID)
	return Actor{MemberID: memberID, Permissions: perms}, err
}

// approvers elenca i membri che possono approvare la proposta: chi configura lo stesso oggetto,
// tranne chi l'ha preparata (l'amministratore compreso: ha un'altra strada).
func (f *FourEyes) approvers(ctx context.Context, tx pgx.Tx, h *Sensitive, key, proposer string) ([]string, error) {
	perms := []string{}
	if p := areaPerm[h.Area]; p != "" {
		perms = append(perms, p)
	}
	perms = append(perms, h.Perms...)
	cands, err := controlsql.New(tx).ConfigApprovers(ctx, controlsql.ConfigApproversParams{
		Perms: impliedBy(perms...), Area: h.Area, ObjectKind: h.ObjectKind, Key: key})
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
	kinds, err := controlsql.New(tx).SensitiveKinds(ctx)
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
	if err := controlsql.New(tx).SaveSensitiveKinds(ctx, controlsql.SaveSensitiveKindsParams{Kinds: clean, UpdatedBy: uuidOrNil(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "config.sensitive.update", EntityType: "config_sensitive",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		sensitiveKindsAudit{Kinds: clean}); err != nil {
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
		return f.applySkippingReview(ctx, tx, actor, h, kind, key, raw)
	}
	// Una proposta in attesa sullo stesso oggetto: la nuova riparte dal suo contenuto.
	if raw, err = rebaseOnPending(ctx, tx, h, kind, key, raw); err != nil {
		return nil, err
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
	return f.createProposal(ctx, tx, actor, h, kind, key, raw)
}

// applySkippingReview applica subito la modifica di chi amministra, senza seconda approvazione: se agisce
// d'ufficio chiede la motivazione e mette la voce in revisione, poi scrive «config.change.skipped».
func (f *FourEyes) applySkippingReview(ctx context.Context, tx pgx.Tx, actor Actor, h *Sensitive, kind, key string, raw json.RawMessage) (*Submission, error) {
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "config.change.skipped", EntityType: "config_change",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		fourEyesSkippedAudit{SensitiveKind: kind, Area: h.Area, Kind: h.ObjectKind, Key: key, FourEyes: "skipped", Reason: ByAdminReasonOf(ctx)}); err != nil {
		return nil, err
	}
	return &Submission{Applied: true, Value: v}, nil
}

// rebaseOnPending riparte dal contenuto della proposta ancora in attesa sullo stesso oggetto, se il gestore sa farlo.
func rebaseOnPending(ctx context.Context, tx pgx.Tx, h *Sensitive, kind, key string, raw json.RawMessage) (json.RawMessage, error) {
	if h.Rebase == nil {
		return raw, nil
	}
	pending, err := controlsql.New(tx).PendingProposalPayload(ctx, controlsql.PendingProposalPayloadParams{SensitiveKind: kind, Key: key})
	switch {
	case err == nil:
		return h.Rebase(ctx, tx, key, pending, raw)
	case !errors.Is(err, pgx.ErrNoRows):
		return raw, err
	}
	return raw, nil
}

// proposalTitleOf sceglie il titolo della proposta: quello del gestore, altrimenti la chiave, altrimenti il tipo; al più 300 caratteri.
func proposalTitleOf(ctx context.Context, tx pgx.Tx, h *Sensitive, kind, key string, raw json.RawMessage) string {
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
	return title
}

// createProposal scrive la proposta al posto di quella ancora in attesa sullo stesso oggetto, con l'audit, e avvisa chi approva.
func (f *FourEyes) createProposal(ctx context.Context, tx pgx.Tx, actor Actor, h *Sensitive, kind, key string, raw json.RawMessage) (*Submission, error) {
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
	title := proposalTitleOf(ctx, tx, h, kind, key, raw)
	// Una proposta nuova prende il posto di quella ancora in attesa sullo stesso oggetto (con Rebase
	// ne porta con sé il contenuto).
	q := controlsql.New(tx)
	old, err := q.SupersedePendingProposals(ctx, controlsql.SupersedePendingProposalsParams{SensitiveKind: kind, Key: key})
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := q.InsertProposal(ctx, controlsql.InsertProposalParams{
		ID: id, SensitiveKind: kind, Area: h.Area, Kind: h.ObjectKind, Key: key, Title: title,
		Payload: raw, Base: base, Before: before, Changes: chRaw, ProposedBy: uuidOrNil(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "config.proposal.create", EntityType: "config_proposal", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		proposalCreatedAudit{SensitiveKind: kind, Area: h.Area, Kind: h.ObjectKind, Key: key, Title: title, Superseded: old}); err != nil {
		return nil, err
	}
	to, err := f.approvers(ctx, tx, h, key, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindConfigChange, to, proposalProposedNotice{
		Event: "proposed", ProposalID: id, SensitiveKind: kind, Title: title, By: nameOf(ctx, tx, actor.MemberID)}); err != nil {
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
	n, _ := controlsql.New(tx).MemberNameByID(ctx, memberID)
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

type proposalRow struct {
	Proposal
	payload json.RawMessage
	base    string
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
	rows, err := controlsql.New(tx).ListProposals(ctx, controlsql.ListProposalsParams{Status: status, Kind: flt.Kind, Key: flt.Key})
	if err != nil {
		return nil, err
	}
	all := make([]proposalRow, len(rows))
	for i, r := range rows {
		all[i] = proposalFromRow(controlsql.ProposalByIDRow(r))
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
	q := controlsql.New(tx)
	var row controlsql.ProposalByIDRow
	var err error
	if lock {
		var locked controlsql.ProposalByIDForUpdateRow
		locked, err = q.ProposalByIDForUpdate(ctx, id)
		row = controlsql.ProposalByIDRow(locked)
	} else {
		row, err = q.ProposalByID(ctx, id)
	}
	x := proposalFromRow(row)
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
	if err := controlsql.New(tx).DecideProposal(ctx, controlsql.DecideProposalParams{
		ID: x.ID, Status: status, DecidedBy: uuidOrNil(actor.MemberID), Note: sqlval.OptionalString(note)}); err != nil {
		return err
	}
	// Avviso a chi ha proposto (se non è lui a decidere, come il ritiro).
	if x.ProposedByID != nil && *x.ProposedByID != actor.MemberID {
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindConfigChange, []string{*x.ProposedByID}, proposalDecidedNotice{
			Event: event, ProposalID: x.ID, SensitiveKind: x.SensitiveKind, Title: x.Title, By: nameOf(ctx, tx, actor.MemberID), Note: note}); err != nil {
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
