package projects

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// claimRow è un SAL accettato, per il calcolo dell'avanzamento.
type claimRow struct {
	Percent *float64
	Amount  *int64
}

// claimValues restituisce, SAL per SAL (in ordine di numero), l'avanzamento che quel SAL porta:
// la percentuale dichiarata, oppure gli importi accettati fin lì sul valore del contratto.
// Senza percentuale né contratto il SAL non dice nulla (nil).
func claimValues(claims []claimRow, contract *int64) []*float64 {
	out := make([]*float64, len(claims))
	var cum int64
	for i, c := range claims {
		if c.Amount != nil {
			cum += *c.Amount
		}
		switch {
		case c.Percent != nil:
			v := *c.Percent
			out[i] = &v
		case contract != nil && *contract > 0:
			v := math.Min(100, round1(float64(cum)*100/float64(*contract)))
			out[i] = &v
		}
	}
	return out
}

// claimProgress è l'avanzamento dai SAL accettati: il valore dell'ultimo che ne porta uno.
func claimProgress(claims []claimRow, contract *int64) *float64 {
	vals := claimValues(claims, contract)
	for i := len(vals) - 1; i >= 0; i-- {
		if vals[i] != nil {
			return vals[i]
		}
	}
	return nil
}

func progressFromClaims(data []byte, contract *int64) (*float64, error) {
	var claims []claimRow
	if err := json.Unmarshal(data, &claims); err != nil {
		return nil, err
	}
	return claimProgress(claims, contract), nil
}

func readClaimProgress(ctx context.Context, tx pgx.Tx, wpID string) (*float64, error) {
	row, err := suppliersql.New(tx).ClaimProgress(ctx, wpID)
	if err != nil {
		return nil, err
	}
	return progressFromClaims(row.Claims, row.ContractAmountCents)
}

// ClaimInput dichiara un SAL: percentuale complessiva raggiunta e/o importo del periodo.
// Accept (solo chi decide, canDecide): il PM inserisce e accetta insieme il SAL ricevuto fuori da Regia.
type ClaimInput struct {
	Percent     *float64 `json:"percent"`
	AmountCents *int64   `json:"amount_cents"`
	PeriodEnd   string   `json:"period_end"`
	Note        string   `json:"note"`
	Accept      bool     `json:"accept"`
}

// checkClaimAllowed controlla che chi dichiara possa farlo (e accettare, se lo chiede), che il work package sia affidato a un fornitore, che non ci sia già un SAL da accettare e che la percentuale non scenda; restituisce il periodo e lo stato dei SAL.
func (s *Service) checkClaimAllowed(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, projectID string, in ClaimInput) (*time.Time, suppliersql.ClaimStateRow, error) {
	var state0 suppliersql.ClaimStateRow
	_, declare, _, err := supplierRights(ctx, tx, actor, projectID, el.ID)
	if err != nil {
		return nil, state0, err
	}
	decide := false
	if in.Accept {
		if decide, err = canDecide(ctx, tx, actor, projectID); err != nil {
			return nil, state0, err
		}
	}
	mode, err := suppliersql.New(tx).DeliveryMode(ctx, el.ID)
	if err != nil {
		return nil, state0, err
	}
	if mode != ModeSupplier {
		return nil, state0, engine.InvalidCode("validation.projects.not_supplier", "delivery_mode", "i SAL valgono solo per i work package affidati a un fornitore")
	}
	if !declare || in.Accept && !decide {
		return nil, state0, engine.ErrForbidden
	}
	period, err := claimPeriod(in)
	if err != nil {
		return nil, state0, err
	}
	state, err := suppliersql.New(tx).ClaimState(ctx, el.ID)
	if err != nil {
		return nil, state0, err
	}
	last := state.LastPercent
	if state.Exists {
		return nil, state0, engine.InvalidCode("validation.projects.claim_pending", "status", "c'è già un SAL da accettare: aspetta la decisione del PM")
	}
	if in.Percent != nil && last != nil && *in.Percent < *last {
		return nil, state0, engine.InvalidParam("validation.projects.claim_backwards", "percent", "percent", *last,
			"la percentuale è complessiva e non può scendere sotto l'ultimo SAL accettato (%v%%)", *last)
	}
	return period, state, nil
}

// CreateClaim dichiara un nuovo SAL del work package.
func (s *Service) CreateClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ClaimInput) (*SupplierView, error) {
	el, projectID, err := s.supplierWP(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	period, state, err := s.checkClaimAllowed(ctx, tx, actor, el, projectID, in)
	if err != nil {
		return nil, err
	}
	next := int(state.NextNumber)
	var pct *float64
	if in.Percent != nil {
		v := math.Round(*in.Percent*100) / 100
		pct = &v
	}
	title := "SAL " + strconv.Itoa(next) + " · " + el.Title
	if len(title) > 500 {
		title = title[:500]
	}
	cl, err := s.eng.Create(ctx, tx, sysActor(actor), engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeProgressClaim, Title: title,
		BodyText: strings.TrimSpace(in.Note), ParentID: el.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := suppliersql.New(tx).AddClaim(ctx, suppliersql.AddClaimParams{ElementID: cl.ID, ProjectID: projectID, WorkPackageID: el.ID, Number: state.NextNumber,
		PeriodEnd: period, Percent: pct, AmountCents: in.AmountCents, Note: strings.TrimSpace(in.Note), SubmittedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, sysActor(actor), cl); err != nil {
		return nil, err
	}
	if err := shareContacts(ctx, tx, el.ID, cl.ID); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "supplier", "claim", struct {
		Claim   string   `json:"claim"`
		Number  int      `json:"number"`
		Percent *float64 `json:"percent"`
	}{cl.Key, next, pct}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.claim.create", EntityType: TypeProgressClaim, EntityID: cl.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		WorkPackageID string   `json:"work_package_id"`
		Number        int      `json:"number"`
		Percent       *float64 `json:"percent"`
		AmountCents   *int64   `json:"amount_cents"`
	}{el.ID, next, pct, in.AmountCents}); err != nil {
		return nil, err
	}
	if in.Accept {
		if err := s.decideClaim(ctx, tx, actor, cl.ID, "accepted", ""); err != nil {
			return nil, err
		}
	} else if err := s.notifyPM(ctx, tx, actor, projectID, cl.ID, "claim_submitted", &claimNotice{WorkPackage: el.Key, Number: next}); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, el.ID)
}

// claimPeriod controlla i valori dichiarati nel SAL e ne legge la data di fine periodo, se indicata.
func claimPeriod(in ClaimInput) (*time.Time, error) {
	if in.Percent == nil && in.AmountCents == nil {
		return nil, engine.InvalidCode("validation.projects.claim_empty", "percent", "indica la percentuale raggiunta o l'importo del SAL")
	}
	if in.Percent != nil && (math.IsNaN(*in.Percent) || *in.Percent < 0 || *in.Percent > 100) {
		return nil, engine.InvalidCode("validation.projects.percent", "percent", "la percentuale va da 0 a 100")
	}
	if in.AmountCents != nil && *in.AmountCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "amount_cents", "non può essere negativo")
	}
	if len(in.Note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	if in.PeriodEnd == "" {
		return nil, nil
	}
	d, err := calendar.Parse(in.PeriodEnd)
	if err != nil {
		return nil, engine.DateInvalid("period_end", "data non valida, formato AAAA-MM-GG")
	}
	return &d, nil
}

// DecideClaim accetta o respinge il SAL dichiarato (il PM o il PMO del progetto, canDecide).
func (s *Service) DecideClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, outcome, note string) (*SupplierView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeProgressClaim {
		return nil, engine.ErrNotFound
	}
	parents, err := suppliersql.New(tx).ClaimParents(ctx, el.ID)
	projectID, wpID := parents.ProjectID, parents.WorkPackageID
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if ok, err := canDecide(ctx, tx, actor, projectID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	if outcome != "accepted" && outcome != "rejected" {
		return nil, engine.InvalidValue("outcome", "esito non ammesso (accepted, rejected)")
	}
	if outcome == "rejected" && strings.TrimSpace(note) == "" {
		return nil, engine.InvalidCode("validation.projects.reason_required", "note", "spiega al fornitore perché il SAL è respinto")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	if err := s.decideClaim(ctx, tx, actor, el.ID, outcome, note); err != nil {
		return nil, err
	}
	return s.Supplier(ctx, tx, actor, wpID)
}

// decideClaim registra l'esito. Il SAL accettato entra nello storico dell'avanzamento del work
// package (ext_plan_progress) con il valore che porta.
func (s *Service) decideClaim(ctx context.Context, tx pgx.Tx, actor engine.Actor, claimID, outcome, note string) error {
	tag, err := suppliersql.New(tx).DecideClaim(ctx, suppliersql.DecideClaimParams{ElementID: claimID, Status: outcome, DecidedBy: sqlval.OptionalString(actor.MemberID), DecisionNote: strings.TrimSpace(note)})
	if err != nil {
		return err
	}
	if tag == 0 {
		return engine.InvalidCode("validation.projects.claim_status", "status", "si decide solo un SAL dichiarato e non ancora deciso")
	}
	claim, err := suppliersql.New(tx).ClaimNumber(ctx, claimID)
	if err != nil {
		return err
	}
	wpID, number := claim.WorkPackageID, int(claim.Number)
	state := "Accettato"
	if outcome == "rejected" {
		state = "Respinto"
	}
	if err := forceState(ctx, tx, claimID, TypeProgressClaim, state); err != nil {
		return err
	}
	if outcome == "accepted" {
		v, err := readClaimProgress(ctx, tx, wpID)
		if err != nil {
			return err
		}
		if v != nil {
			if err := suppliersql.New(tx).AddProgress(ctx, suppliersql.AddProgressParams{ElementID: wpID, Percent: *v, Note: "SAL " + strconv.Itoa(number), MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
				return err
			}
		}
	}
	if err := engine.AddActivity(ctx, tx, wpID, actor.MemberID, "supplier", "claim_"+outcome, struct {
		Number int    `json:"number"`
		Note   string `json:"note"`
	}{number, note}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.claim." + outcome, EntityType: TypeProgressClaim, EntityID: claimID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, decisionPayload{note})
}
