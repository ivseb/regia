package projects

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Budget a tranche, a mano.
//
// Di partenza il budget approvato di un progetto è tutto disponibile dall'attivazione: chi coordina lo divide in
// quote tra le parti. Con la scelta dell'organizzazione «budget a tranche» (project_settings.budget_tranches,
// spenta di partenza; il modello «Dal demand al progetto» la accende) chi governa il budget sblocca gli importi
// quando lo decide, senza legame con le fasi:
//   - il budget disponibile del progetto è la somma delle tranche sbloccate, mai oltre il budget approvato;
//   - le quote delle parti stanno dentro il disponibile: una quota che porta il totale oltre lo sbloccato è
//     rifiutata. Le quote assegnate prima restano come sono: il controllo vale su ciò che si alza;
//   - sblocca chi governa il budget (finance.CanGovern: chi gestisce budget e plafond, e chi amministra).
// Una tranche non si modifica né si toglie: resta scritto chi l'ha sbloccata, quando e perché.

// Codici degli errori delle tranche.
const (
	CodePartOverUnlocked    = "validation.projects.part_over_unlocked"
	CodeTrancheAmount       = "validation.projects.tranche_amount"
	CodeTrancheNote         = "validation.projects.tranche_note"
	CodeTrancheOff          = "validation.projects.tranche_off"
	CodeTrancheNoBudget     = "validation.projects.tranche_no_budget"
	CodeTrancheOverApproved = "validation.projects.tranche_over_approved"
	CodeTrancheClosed       = "validation.projects.tranche_closed"
)

const trancheNoteMax = 500

// TrancheSetting legge la scelta dell'organizzazione: on = accesa; set = qualcuno l'ha già impostata.
func TrancheSetting(ctx context.Context, tx pgx.Tx) (on, set bool, err error) {
	var v *bool
	if err := tx.QueryRow(ctx, "select budget_tranches from project_settings").Scan(&v); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, false, err
	}
	if v == nil {
		return false, false, nil
	}
	return *v, true, nil
}

func writeTrancheSetting(ctx context.Context, tx pgx.Tx, memberID string, on bool) error {
	_, err := tx.Exec(ctx, `insert into project_settings (tenant_id, budget_tranches, updated_by) values (app_tenant(), $1, $2)
		on conflict (tenant_id) do update set budget_tranches = excluded.budget_tranches, updated_by = excluded.updated_by, updated_at = now()`,
		on, sqlval.Nullable(memberID))
	return err
}

// EnsureTranches accende la scelta se nessuno l'ha mai impostata (un modello di avvio che la porta con sé): chi
// l'ha spenta dopo non se la ritrova accesa a ogni riapplicazione. Dice se l'ha accesa adesso.
func EnsureTranches(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	_, set, err := TrancheSetting(ctx, tx)
	if err != nil || set {
		return false, err
	}
	return true, writeTrancheSetting(ctx, tx, memberID, true)
}

// unlockedOfProject: la somma delle tranche sbloccate del progetto, mai oltre il budget approvato. on = la scelta
// è accesa; con la scelta spenta, o senza un budget approvato, non c'è niente di sbloccato da contare.
func unlockedOfProject(ctx context.Context, tx pgx.Tx, projectID string, approved *int64) (on bool, unlocked int64, err error) {
	if on, _, err = TrancheSetting(ctx, tx); err != nil || !on || approved == nil {
		return on, 0, err
	}
	if err := tx.QueryRow(ctx, `select coalesce(sum(amount_cents), 0)::bigint from project_budget_tranches where project_id = $1`,
		projectID).Scan(&unlocked); err != nil {
		return on, 0, err
	}
	return on, min(unlocked, *approved), nil
}

// unlockedFor è lo sbloccato da mostrare accanto al budget approvato: nil con la scelta spenta o senza budget.
func unlockedFor(ctx context.Context, tx pgx.Tx, projectID string, approved *int64) (*int64, error) {
	on, unlocked, err := unlockedOfProject(ctx, tx, projectID, approved)
	if err != nil || !on || approved == nil {
		return nil, err
	}
	return &unlocked, nil
}

// checkPartInUnlocked rifiuta la quota che porta il totale delle parti oltre il budget sbloccato. others è la somma
// delle quote delle altre parti. Abbassare una quota (o lasciarla com'è) passa sempre: ciò che era assegnato prima
// che la scelta fosse accesa non si tocca.
func checkPartInUnlocked(ctx context.Context, tx pgx.Tx, projectID, wpID string, approved *int64, others, quota int64) error {
	on, unlocked, err := unlockedOfProject(ctx, tx, projectID, approved)
	if err != nil || !on || approved == nil || others+quota <= unlocked {
		return err
	}
	var current *int64
	if err := tx.QueryRow(ctx, `select budget_cents from ext_work_package where element_id = $1`, wpID).Scan(&current); err != nil {
		return err
	}
	if current != nil && quota <= *current {
		return nil
	}
	m := finance.MoneyText
	return engine.InvalidParams(CodePartOverUnlocked, "budget_cents", map[string]any{
		"total": m(others + quota), "unlocked": m(unlocked), "approved": m(*approved), "room": m(max(unlocked-others, 0))},
		"con questa quota le parti arrivano a %s, ma del budget approvato (%s) sono sbloccati %s: questa parte può avere al massimo %s. Per andare oltre chiedi a chi governa il budget di sbloccare un'altra tranche",
		m(others+quota), m(*approved), m(unlocked), m(max(unlocked-others, 0)))
}

// Tranche è un importo sbloccato: quanto, perché, chi e quando.
type Tranche struct {
	ID          string    `json:"id"`
	AmountCents int64     `json:"amount_cents"`
	Note        string    `json:"note"`
	By          *string   `json:"by"`
	At          time.Time `json:"at"`
}

// Tranches è il budget sbloccato del progetto.
type Tranches struct {
	Project  Ref    `json:"project"`
	Currency string `json:"currency"`
	// Enabled: l'organizzazione ha scelto il budget a tranche. CanSee: chi guarda vede gli importi del progetto
	// (chi lo pianifica, chi legge la finanza, chi governa il budget); senza, il resto è vuoto.
	Enabled bool `json:"enabled"`
	CanSee  bool `json:"can_see"`
	// CanUnlock: chi guarda governa il budget e il progetto è aperto.
	CanUnlock     bool      `json:"can_unlock"`
	ApprovedCents *int64    `json:"approved_cents"`
	UnlockedCents int64     `json:"unlocked_cents"`
	AssignedCents int64     `json:"assigned_cents"`
	Tranches      []Tranche `json:"tranches"`
}

// GetTranches restituisce il budget sbloccato del progetto con l'elenco delle tranche, dalla più recente.
func (s *Service) GetTranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string) (*Tranches, error) {
	proj, err := s.project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	return s.tranches(ctx, tx, actor, proj)
}

func (s *Service) tranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element) (*Tranches, error) {
	out := &Tranches{Project: Ref{ID: proj.ID, Key: proj.Key, Title: proj.Title}, Tranches: []Tranche{}}
	var err error
	if out.Enabled, _, err = TrancheSetting(ctx, tx); err != nil || !out.Enabled {
		return out, err
	}
	governs := finance.CanGovern(actor)
	if out.CanSee = governs || finance.CanRead(actor); !out.CanSee {
		if out.CanSee, err = canPlan(ctx, tx, actor, proj.ID); err != nil || !out.CanSee {
			return out, err
		}
	}
	if out.Currency, err = finance.BaseCurrency(ctx, tx); err != nil {
		return nil, err
	}
	if out.ApprovedCents, err = approvedOfProject(ctx, tx, proj.ID); err != nil {
		return nil, err
	}
	if _, out.UnlockedCents, err = unlockedOfProject(ctx, tx, proj.ID, out.ApprovedCents); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `select coalesce(sum(w.budget_cents), 0)::bigint from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where w.project_id = $1 and coalesce(o.category, '') <> 'cancelled'`, proj.ID).Scan(&out.AssignedCents); err != nil {
		return nil, err
	}
	out.CanUnlock = governs && !projectClosed(proj)
	rows, err := tx.Query(ctx, `select t.id::text, t.amount_cents, t.note, m.display_name, t.created_at
		from project_budget_tranches t
		left join members m on m.tenant_id = t.tenant_id and m.id = t.created_by
		where t.project_id = $1 order by t.created_at desc, t.id`, proj.ID)
	if err != nil {
		return nil, err
	}
	out.Tranches, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Tranche])
	return out, err
}

// projectClosed: un progetto chiuso o annullato non chiede più niente, nemmeno altre tranche.
func projectClosed(proj *engine.Element) bool {
	return proj.StateCategory == "done" || proj.StateCategory == "cancelled"
}

// TrancheInput è la tranche da sbloccare: l'importo in centesimi e una nota (perché adesso).
type TrancheInput struct {
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
}

// UnlockTranche sblocca una tranche del budget approvato del progetto. Solo chi governa il budget; la somma delle
// tranche non supera il budget approvato.
func (s *Service) UnlockTranche(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string, in TrancheInput) (*Tranches, error) {
	proj, err := s.project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	if !finance.CanGovern(actor) {
		return nil, engine.ErrForbidden
	}
	if on, _, err := TrancheSetting(ctx, tx); err != nil {
		return nil, err
	} else if !on {
		return nil, engine.InvalidCode(CodeTrancheOff, "amount_cents",
			"l'organizzazione non usa il budget a tranche: il budget approvato è già tutto disponibile")
	}
	if projectClosed(proj) {
		return nil, engine.InvalidCode(CodeTrancheClosed, "amount_cents", "il progetto è chiuso o annullato: non si sbloccano altre tranche")
	}
	note := strings.TrimSpace(in.Note)
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode(CodeTrancheAmount, "amount_cents", "l'importo della tranche deve essere maggiore di zero")
	}
	if utf8.RuneCountInString(note) > trancheNoteMax {
		return nil, engine.InvalidParams(CodeTrancheNote, "note", map[string]any{"max": trancheNoteMax}, "la nota è troppo lunga (al massimo %d caratteri)", trancheNoteMax)
	}
	// Due sblocchi insieme sullo stesso progetto non devono superare, sommati, il budget approvato.
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1, 31))", "tranche/"+proj.ID); err != nil {
		return nil, err
	}
	approved, err := approvedOfProject(ctx, tx, proj.ID)
	if err != nil {
		return nil, err
	}
	if approved == nil {
		return nil, engine.InvalidCode(CodeTrancheNoBudget, "amount_cents", "il progetto non ha ancora un budget approvato: non c'è niente da sbloccare")
	}
	_, unlocked, err := unlockedOfProject(ctx, tx, proj.ID, approved)
	if err != nil {
		return nil, err
	}
	if unlocked+in.AmountCents > *approved {
		m := finance.MoneyText
		return nil, engine.InvalidParams(CodeTrancheOverApproved, "amount_cents", map[string]any{
			"approved": m(*approved), "unlocked": m(unlocked), "room": m(*approved - unlocked)},
			"le tranche non superano il budget approvato (%s): già sbloccati %s, restano da sbloccare %s",
			m(*approved), m(unlocked), m(*approved-unlocked))
	}
	var id string
	if err := tx.QueryRow(ctx, `insert into project_budget_tranches (tenant_id, project_id, amount_cents, note, created_by)
		values (app_tenant(), $1, $2, $3, $4) returning id::text`, proj.ID, in.AmountCents, note, sqlval.Nullable(actor.MemberID)).Scan(&id); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "projects.tranche", EntityType: "project", EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"tranche_id": id, "amount_cents": in.AmountCents, "note": note, "project": proj.Key}}); err != nil {
		return nil, err
	}
	return s.tranches(ctx, tx, actor, proj)
}
