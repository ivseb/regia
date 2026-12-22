package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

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
