package numbers

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

const trancheNoteMax = 500

func writeTrancheSetting(ctx context.Context, tx pgx.Tx, memberID string, on bool) error {
	return suppliersql.New(tx).SetTrancheSetting(ctx, suppliersql.SetTrancheSettingParams{BudgetTranches: &on, UpdatedBy: sqlval.OptionalString(memberID)})
}

// EnsureTranches accende la scelta se nessuno l'ha mai impostata (un modello di avvio che la porta con sé): chi
// l'ha spenta dopo non se la ritrova accesa a ogni riapplicazione. Dice se l'ha accesa adesso.
func EnsureTranches(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	_, set, err := core.TrancheSetting(ctx, tx)
	if err != nil || set {
		return false, err
	}
	return true, writeTrancheSetting(ctx, tx, memberID, true)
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
	Project  core.Ref `json:"project"`
	Currency string   `json:"currency"`
	// Enabled: l'organizzazione ha scelto il budget a tranche. CanSee: chi guarda vede gli importi del progetto
	// (chi lo pianifica, chi legge la finanza, chi governa il budget); senza, il resto è vuoto.
	Enabled bool `json:"enabled"`
	// Calendar: i soldi si sbloccano a rate, nei periodi decisi dalla finanza, e non con importi scritti a mano.
	Calendar bool `json:"calendar"`
	CanSee   bool `json:"can_see"`
	// CanUnlock: chi guarda governa il budget e il progetto è aperto.
	CanUnlock     bool      `json:"can_unlock"`
	ApprovedCents *int64    `json:"approved_cents"`
	UnlockedCents int64     `json:"unlocked_cents"`
	AssignedCents int64     `json:"assigned_cents"`
	SpentCents    int64     `json:"spent_cents"`
	Tranches      []Tranche `json:"tranches"`
	// Check: ciò che chi sblocca legge prima di farlo; c'è solo per chi può sbloccare.
	Check *core.ReleaseCheck `json:"check,omitempty"`
}

// GetTranches restituisce il budget sbloccato del progetto con l'elenco delle tranche, dalla più recente.
func (s *Service) GetTranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string) (*Tranches, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	return s.tranches(ctx, tx, actor, proj)
}

func (s *Service) tranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element) (*Tranches, error) {
	out := &Tranches{Project: core.Ref{ID: proj.ID, Key: proj.Key, Title: proj.Title}, Tranches: []Tranche{}}
	var err error
	if out.Enabled, _, err = core.TrancheSetting(ctx, tx); err != nil {
		return out, err
	}
	governs := finance.CanGovern(actor)
	if out.CanSee = governs || finance.CanRead(actor); !out.CanSee {
		if out.CanSee, err = core.CanPlan(ctx, tx, actor, proj.ID); err != nil {
			return out, err
		}
	}
	if !out.Enabled || !out.CanSee {
		return out, nil
	}
	if out.Calendar, err = suppliersql.New(tx).ReleaseCalendar(ctx); err != nil {
		return nil, err
	}
	if out.Currency, err = finance.BaseCurrency(ctx, tx); err != nil {
		return nil, err
	}
	if out.ApprovedCents, err = plan.ApprovedOfProject(ctx, tx, proj.ID); err != nil {
		return nil, err
	}
	if _, out.UnlockedCents, err = plan.UnlockedOfProject(ctx, tx, proj.ID, out.ApprovedCents); err != nil {
		return nil, err
	}
	if out.AssignedCents, err = suppliersql.New(tx).Assigned(ctx, proj.ID); err != nil {
		return nil, err
	}
	if out.CanUnlock = governs && !projectClosed(proj) && !out.Calendar; out.CanUnlock {
		if out.Check, err = s.BeforeRelease(ctx, tx, proj); err != nil {
			return nil, err
		}
	}
	if out.SpentCents, err = suppliersql.New(tx).Spent(ctx, proj.ID); err != nil {
		return nil, err
	}
	rows, err := suppliersql.New(tx).Tranches(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Tranches = append(out.Tranches, Tranche{ID: r.TID, AmountCents: r.AmountCents, Note: r.Note, By: r.DisplayName, At: r.CreatedAt})
	}
	return out, nil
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
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	if !finance.CanGovern(actor) {
		return nil, engine.ErrForbidden
	}
	if on, _, err := core.TrancheSetting(ctx, tx); err != nil {
		return nil, err
	} else if !on {
		return nil, engine.InvalidCode(plan.CodeTrancheOff, "amount_cents",
			"l'organizzazione non usa il budget a tranche: il budget approvato è già tutto disponibile")
	}
	if calendar, err := suppliersql.New(tx).ReleaseCalendar(ctx); err != nil {
		return nil, err
	} else if calendar {
		return nil, engine.InvalidCode(plan.CodeTrancheCalendar, "amount_cents", "i soldi dei progetti si sbloccano a rate, nei periodi decisi dalla finanza: sblocca la prossima rata")
	}
	if projectClosed(proj) {
		return nil, engine.InvalidCode(plan.CodeTrancheClosed, "amount_cents", "il progetto è chiuso o annullato: non si sbloccano altre tranche")
	}
	note := strings.TrimSpace(in.Note)
	if in.AmountCents <= 0 {
		return nil, engine.InvalidCode(plan.CodeTrancheAmount, "amount_cents", "l'importo della tranche deve essere maggiore di zero")
	}
	if utf8.RuneCountInString(note) > trancheNoteMax {
		return nil, engine.InvalidParam(plan.CodeTrancheNote, "note", "max", trancheNoteMax, "la nota è troppo lunga (al massimo %d caratteri)", trancheNoteMax)
	}
	// Due sblocchi insieme sullo stesso progetto non devono superare, sommati, il budget approvato.
	if err := suppliersql.New(tx).LockTranches(ctx, "tranche/"+proj.ID); err != nil {
		return nil, err
	}
	approved, err := plan.ApprovedOfProject(ctx, tx, proj.ID)
	if err != nil {
		return nil, err
	}
	if approved == nil {
		return nil, engine.InvalidCode(plan.CodeTrancheNoBudget, "amount_cents", "il progetto non ha ancora un budget approvato: non c'è niente da sbloccare")
	}
	_, unlocked, err := plan.UnlockedOfProject(ctx, tx, proj.ID, approved)
	if err != nil {
		return nil, err
	}
	if unlocked+in.AmountCents > *approved {
		// Le chiavi dei parametri di traduzione dipendono dal messaggio del catalogo.
		m := finance.MoneyText
		return nil, engine.InvalidParams(plan.CodeTrancheOverApproved, "amount_cents", map[string]any{
			"approved": m(*approved), "unlocked": m(unlocked), "room": m(*approved - unlocked)},
			"le tranche non superano il budget approvato (%s): già sbloccati %s, restano da sbloccare %s",
			m(*approved), m(unlocked), m(*approved-unlocked))
	}
	id, err := suppliersql.New(tx).UnlockTranche(ctx, suppliersql.UnlockTrancheParams{ProjectID: proj.ID, AmountCents: in.AmountCents, Note: note, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.tranche", EntityType: "project", EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		TrancheID   string `json:"tranche_id"`
		AmountCents int64  `json:"amount_cents"`
		Note        string `json:"note"`
		Project     string `json:"project"`
	}{id, in.AmountCents, note, proj.Key}); err != nil {
		return nil, err
	}
	return s.tranches(ctx, tx, actor, proj)
}
