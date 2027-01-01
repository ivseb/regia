package sendback

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/sendback/internal/sendbacksql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// resume riporta la richiesta nella fase da cui era partita. La proposta di chiusura può non averla spostata.
func (s *Service) resume(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, ret *Return, comment string) error {
	if strings.EqualFold(req.State, ret.FromPhase) {
		return nil
	}
	return s.move(ctx, tx, a, req, ret.FromPhase, comment)
}

// decideVariation: il business chiede più soldi o più giorni. I soldi diventano una nuova versione del budget, che va alla sua
// catena di firme; intanto la richiesta prosegue e il progetto lavora con i soldi di prima. I giorni li mette nel piano chi guida
// il progetto, che riceve l'avviso. Senza un budget da rivedere i soldi si chiedono rimandando la richiesta in approvazione.
func (s *Service) decideVariation(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, ret *Return, in DecideInput) (*Variation, error) {
	if in.ExtraBudgetCents < 0 || in.ExtraDays < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "extra_budget_cents", "la variazione non può essere negativa")
	}
	if in.ExtraBudgetCents == 0 && in.ExtraDays == 0 {
		return nil, engine.Required("extra_budget_cents", "indica quanto budget o quanti giorni in più servono")
	}
	if pj, err := s.eng.Get(ctx, tx, engine.SystemReader, ret.ProjectID); err != nil {
		return nil, err
	} else if !open(pj) {
		return nil, errProjectClosed()
	}
	variation := &Variation{ExtraBudgetCents: in.ExtraBudgetCents, ExtraDays: in.ExtraDays, Note: in.Note}
	if in.ExtraBudgetCents > 0 {
		asked, err := s.askMoney(ctx, tx, a, req, ret, in)
		if err != nil {
			return nil, err
		}
		if !asked {
			if err := s.askAgainApproval(ctx, tx, a, req, in, variation); err != nil {
				return nil, err
			}
			return variation, s.tellDays(ctx, tx, a, ret.ProjectID, in)
		}
	}
	if err := s.resume(ctx, tx, a, req, ret, variationComment(in)); err != nil {
		return nil, err
	}
	return variation, s.tellDays(ctx, tx, a, ret.ProjectID, in)
}

// variationComment è il commento del passaggio, che si legge nella storia della richiesta: dice solo ciò che è stato chiesto.
func variationComment(in DecideInput) string {
	var asked []string
	if in.ExtraBudgetCents > 0 {
		asked = append(asked, notify.Amount(i18n.It, in.ExtraBudgetCents)+" in più")
	}
	switch {
	case in.ExtraDays == 1:
		asked = append(asked, "un giorno in più")
	case in.ExtraDays > 1:
		asked = append(asked, fmt.Sprintf("%d giorni in più", in.ExtraDays))
	}
	return strings.TrimSpace("Il business chiede " + strings.Join(asked, " e ") + ". " + in.Note)
}

// askMoney manda alla firma i soldi in più; falso se non c'è un budget da rivedere.
func (s *Service) askMoney(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, ret *Return, in DecideInput) (bool, error) {
	if s.money == nil {
		return false, nil
	}
	reason := in.Note
	if reason == "" {
		reason = ret.Reason
	}
	return s.money.AskMoney(ctx, tx, a, MoneyAsk{ReturnID: ret.ID, ProjectID: ret.ProjectID, RequestID: req.ID, Reason: reason, Cents: in.ExtraBudgetCents, Days: in.ExtraDays})
}

// askAgainApproval alza la stima e rimanda la richiesta in approvazione: il progetto non ha ancora un budget, e quello che
// verrà parte dalla stima.
func (s *Service) askAgainApproval(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, in DecideInput, v *Variation) error {
	before, err := sendbacksql.New(tx).RaiseEstimate(ctx, sendbacksql.RaiseEstimateParams{RequestID: req.ID, ExtraCents: in.ExtraBudgetCents})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil {
		v.EstimateBefore = &before
	}
	target := ""
	if t, err := engine.LoadType(ctx, tx, RequestType); err != nil {
		if !errors.Is(err, engine.ErrNotFound) {
			return err
		}
	} else if st, ok := engine.StateByMeaning(t.States, engine.MeaningApproval); ok {
		target = st.Name
	}
	if target == "" {
		return engine.InvalidCode("validation.sendback.approval_phase_missing", "phase", "il processo della richiesta non ha la fase «Approvazione»")
	}
	return s.move(ctx, tx, a, req, target, variationComment(in))
}

// tellDays avvisa chi guida il progetto che ha più giorni, e che il piano va aggiornato.
func (s *Service) tellDays(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string, in DecideInput) error {
	if in.ExtraDays == 0 {
		return nil
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return err
	}
	who, _, err := engine.RoleHolders(ctx, tx, projectID, roles)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: projectID, ActorID: a.MemberID, Members: who},
		daysNotice{Event: notify.DaysGrantedEvent, Days: in.ExtraDays, Note: in.Note})
	return err
}

// PlanDays sono giorni in più dati dal business che il piano non ha ancora.
type PlanDays struct {
	ReturnID  string     `json:"return_id"`
	Days      int        `json:"days"`
	Note      string     `json:"note"`
	DecidedAt *time.Time `json:"decided_at"`
}

func planDays(ctx context.Context, tx pgx.Tx, projectID string) ([]PlanDays, error) {
	rows, err := sendbacksql.New(tx).DaysToPlan(ctx, projectID)
	out := make([]PlanDays, len(rows))
	for i, r := range rows {
		out[i] = PlanDays{ReturnID: r.ID, Days: int(r.Days), Note: r.Note, DecidedAt: r.DecidedAt}
	}
	return out, err
}

// PlanUpdated: chi guida il progetto dice che il piano tiene conto dei giorni in più. Serve a chi non ha una baseline da rifare.
func (s *Service) PlanUpdated(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*ProjectState, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canReturn(ctx, tx, a, pj.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	n, err := sendbacksql.New(tx).PlanUpdated(ctx, sendbacksql.PlanUpdatedParams{ProjectID: pj.ID, MemberID: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	if n > 0 {
		if err := engine.AddActivity(ctx, tx, pj.ID, a.MemberID, "plan", "days_planned", struct{}{}, nil); err != nil {
			return nil, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.days_planned", EntityType: pj.TypeKey, EntityID: pj.ID, ActorAccountID: a.AccountID,
			ActorMemberID: a.MemberID, IP: a.IP}, struct{}{}); err != nil {
			return nil, err
		}
	}
	return s.State(ctx, tx, a, pj.ID)
}
