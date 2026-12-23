package posture

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// askStep è un passo già controllato, pronto da scrivere.
type askStep struct {
	StepInput
	id    string
	ask   posturesql.AskByIDRow
	actor engine.Actor
	who   *string
	now   time.Time
	until *time.Time
}

// ActionStep fa avanzare una richiesta. Chi risponde dell'applicazione la prende in carico, dice che è fatta o chiede più
// tempo; la sicurezza risponde sul tempo, prende atto della risposta o ritira la richiesta. Che sia davvero corretta lo dice il
// controllo successivo.
func (s *Service) ActionStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in StepInput) error {
	q := posturesql.New(tx)
	a, err := q.AskByID(ctx, id)
	if err != nil {
		return notFound(err)
	}
	if err := core.AppReadable(ctx, tx, a.ApplicationID); err != nil {
		return err
	}
	if a.Closed {
		return engine.InvalidCode("validation.devsecops.action_closed", "step", "questa richiesta è già chiusa")
	}
	in.Note = core.Clip(in.Note, 2000)
	x := &askStep{StepInput: in, id: id, ask: a, actor: actor, who: sqlval.OptionalString(actor.MemberID), now: s.NowUTC()}
	switch in.Step {
	case "take", "done", "time":
		err = s.ownerStep(ctx, tx, x)
	case "grant", "refuse", "seen", "withdraw":
		err = s.securityStep(ctx, tx, x)
	default:
		return engine.InvalidValue("step", "passo sconosciuto")
	}
	if err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.security_ask_step", "application", a.ApplicationID,
		askAudit{Kind: a.Kind, Application: a.ApplicationID, Step: in.Step, Until: date(x.until)})
}

func (s *Service) ownerStep(ctx context.Context, tx pgx.Tx, x *askStep) error {
	if !(&Ask{Kind: x.ask.Kind}).fixable() {
		return engine.InvalidCode("validation.devsecops.action_question", "step", "è una domanda: si risponde a parole")
	}
	if _, err := answerable(ctx, tx, x.actor, x.ask); err != nil {
		return err
	}
	q := posturesql.New(tx)
	switch x.Step {
	case "take":
		return q.TakeAsk(ctx, posturesql.TakeAskParams{ID: x.id, MemberID: x.who, At: stamp(x.now), Said: x.Note})
	case "done":
		if err := q.FinishAsk(ctx, posturesql.FinishAskParams{ID: x.id, MemberID: x.who, At: stamp(x.now), Said: x.Note}); err != nil {
			return err
		}
		// Un controllo arrivato prima può già dire che non c'è più.
		_, err := s.confirm(ctx, tx, posturesql.AsksToConfirmParams{AskID: &x.id})
		return err
	}
	until, err := s.wantedDate(x)
	if err != nil {
		return err
	}
	x.until = &until
	if err := q.WantTime(ctx, posturesql.WantTimeParams{ID: x.id, WantedOn: until, Said: x.Note, MemberID: x.who, At: stamp(x.now)}); err != nil {
		return err
	}
	return s.tellAsk(ctx, tx, x.ask.ApplicationID, x.actor.MemberID, nil, x.ask.AskedBy, askNotice{Event: "action_time", Ask: x.ask.Kind, Until: until.Format("02/01/2006")})
}

func (s *Service) wantedDate(x *askStep) (time.Time, error) {
	until, err := time.Parse(time.DateOnly, x.Until)
	switch {
	case err != nil:
		return until, engine.Required("until", "indica entro quando sarà fatta (AAAA-MM-GG)")
	case !until.After(s.Today()) || (x.ask.DueOn != nil && !until.After(*x.ask.DueOn)):
		return until, engine.InvalidCode("validation.devsecops.action_until", "until", "scegli una data futura, dopo quella che c'è già")
	case x.Note == "":
		return until, engine.Required("note", "spiega perché serve più tempo")
	}
	return until, nil
}

func (s *Service) securityStep(ctx context.Context, tx pgx.Tx, x *askStep) error {
	if !secures(x.actor) {
		return engine.ErrForbidden
	}
	q := posturesql.New(tx)
	event := "action_closed"
	switch x.Step {
	case "grant", "refuse":
		if x.ask.WantedOn == nil {
			return engine.InvalidCode("validation.devsecops.action_no_time", "step", "nessuno ha chiesto più tempo")
		}
		event = "action_granted"
		if x.Step == "refuse" {
			event = "action_refused"
			if x.Note == "" {
				return engine.Required("note", "spiega perché la data resta quella")
			}
		}
		x.until = x.ask.WantedOn
		if err := q.SettleTime(ctx, posturesql.SettleTimeParams{ID: x.id, Granted: x.Step == "grant", Reply: x.Note}); err != nil {
			return err
		}
	case "seen", "withdraw":
		outcome := OutcomeWithdrawn
		if x.Step == "seen" {
			outcome = OutcomeSeen
			if !x.ask.Answered {
				return engine.InvalidCode("validation.devsecops.action_no_answer", "step", "non c'è ancora una risposta da leggere")
			}
		}
		if err := q.CloseAsk(ctx, posturesql.CloseAskParams{ID: x.id, MemberID: x.who, At: stamp(x.now), Outcome: outcome, Note: x.Note}); err != nil {
			return err
		}
	}
	contacts, err := vulns.ApplicationContacts(ctx, tx, x.ask.ApplicationID)
	if err != nil {
		return err
	}
	return s.tellAsk(ctx, tx, x.ask.ApplicationID, x.actor.MemberID, contacts, "", askNotice{Event: event, Ask: x.ask.Kind, Until: untilText(x)})
}

func untilText(x *askStep) string {
	if x.until == nil {
		return ""
	}
	return x.until.Format("02/01/2006")
}
