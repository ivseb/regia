package posture

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Che cosa può chiedere la sicurezza a chi risponde di un'applicazione.
const (
	AskExploited = "exploited" // correggere un problema già usato in attacchi
	AskRelease   = "release"   // spiegare una versione uscita senza il via libera
	AskWaiver    = "waiver"    // chiarire una deroga
	AskControl   = "control"   // collegare un controllo mancante
	AskReach     = "reach"     // correggere un'applicazione a cui si può arrivare da Internet
)

// askEvery: la stessa cosa non si sollecita più di una volta al giorno.
const askEvery = 24 * time.Hour

// Ask è una domanda della sicurezza con la sua risposta. Per una versione può essere solo una presa visione.
type Ask struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Application string     `json:"application_id"`
	Deployment  string     `json:"deployment_id,omitempty"`
	Exception   string     `json:"exception_id,omitempty"`
	Message     string     `json:"message"`
	AskedBy     string     `json:"asked_by"`
	AskedAt     *time.Time `json:"asked_at"`
	RemindedAt  *time.Time `json:"reminded_at"`
	Answer      string     `json:"answer"`
	AnsweredBy  string     `json:"answered_by"`
	AnsweredAt  *time.Time `json:"answered_at"`
	ClosedBy    string     `json:"closed_by"`
	ClosedAt    *time.Time `json:"closed_at"`
	CloseNote   string     `json:"close_note"`
}

// askKey trova la domanda di una cosa: l'applicazione, la versione o la deroga.
type askKey struct{ kind, id string }

// asks legge le domande delle applicazioni guardate, la più recente per ogni cosa.
func (b *builder) asks(ctx context.Context) (err error) {
	b.byKey, err = loadAsks(ctx, b.q, b.sc.ids, b.now)
	return err
}

func loadAsks(ctx context.Context, q *posturesql.Queries, ids []string, now time.Time) (map[askKey]*Ask, error) {
	rows, err := q.Asks(ctx, posturesql.AsksParams{Ids: ids, Since: stamp(now.AddDate(0, 0, -2*maxDays))})
	if err != nil {
		return nil, err
	}
	byKey := map[askKey]*Ask{}
	for _, r := range rows {
		a := &Ask{ID: r.ID, Kind: r.Kind, Application: r.ApplicationID, Deployment: r.DeploymentID, Exception: r.ExceptionID, Message: r.Message,
			AskedBy: r.AskedBy, AskedAt: moment(r.AskedAt), RemindedAt: moment(r.RemindedAt), Answer: r.Answer, AnsweredBy: r.AnsweredBy, AnsweredAt: moment(r.AnsweredAt),
			ClosedBy: r.ClosedBy, ClosedAt: moment(r.ClosedAt), CloseNote: r.CloseNote}
		k := askKey{a.Kind, a.target()}
		if byKey[k] == nil {
			byKey[k] = a
		}
	}
	return byKey, nil
}

func (a *Ask) target() string {
	switch a.Kind {
	case AskRelease:
		return a.Deployment
	case AskWaiver:
		return a.Exception
	}
	return a.Application
}

// AskInput è una domanda. Target è la versione installata, la deroga o l'applicazione, secondo il tipo.
type AskInput struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

// AskResult dice a quante persone è arrivata la domanda e se era un sollecito.
type AskResult struct {
	People   int  `json:"people"`
	Reminder bool `json:"reminder"`
}

// askSubject è ciò di cui parla una domanda, risolto.
type askSubject struct {
	app        string
	deployment *string
	exception  *string
	to         []string
}

// AskOwner manda una domanda a chi risponde dell'applicazione, o a chi ha chiesto la deroga. Se la stessa domanda è
// ancora senza risposta diventa un sollecito, al massimo uno al giorno.
func (s *Service) AskOwner(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AskInput) (*AskResult, error) {
	sub, err := s.askSubject(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	if len(sub.to) == 0 {
		return nil, engine.InvalidCode("validation.devsecops.ask_nobody", "application",
			"nessuno risponde di questa applicazione: assegnale un team con un referente, poi chiedi")
	}
	q, now, msg := posturesql.New(tx), s.NowUTC(), core.Clip(in.Message, 2000)
	open, err := q.OpenAsk(ctx, posturesql.OpenAskParams{Kind: in.Kind, ApplicationID: sub.app, DeploymentID: sub.deployment, ExceptionID: sub.exception})
	reminder := err == nil
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = q.InsertAsk(ctx, posturesql.InsertAskParams{ID: db.NewID(), Kind: in.Kind, ApplicationID: sub.app, DeploymentID: sub.deployment,
			ExceptionID: sub.exception, Message: msg, AskedBy: sqlval.OptionalString(actor.MemberID), At: stamp(now)})
	case err == nil && open.LastAt.Time.After(now.Add(-askEvery)):
		return nil, engine.InvalidCode("validation.devsecops.ask_recent", "target", "l'hai già chiesto oggi: si può sollecitare una volta al giorno")
	case err == nil:
		err = q.RemindAsk(ctx, posturesql.RemindAskParams{ID: open.ID, At: stamp(now), Message: msg})
	}
	if err != nil {
		return nil, err
	}
	if err := s.NotifyVuln(ctx, tx, sub.app, actor.MemberID, sub.to, nil, askNotice{Event: "security_ask", Ask: in.Kind}); err != nil {
		return nil, err
	}
	return &AskResult{People: len(sub.to), Reminder: reminder}, core.AuditDeployPayload(ctx, tx, actor, "devsecops.security_ask", "application", sub.app,
		askAudit{Kind: in.Kind, Application: sub.app, Reminder: reminder, Deployment: sqlval.Deref(sub.deployment), Exception: sqlval.Deref(sub.exception)})
}

// askSubject risolve la domanda e controlla che chi chiede possa farlo: la sicurezza ovunque, chi deve decidere una
// deroga su quella.
func (s *Service) askSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AskInput) (*askSubject, error) {
	if in.Kind != AskWaiver && !secures(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(in.Target) {
		return nil, engine.ErrNotFound
	}
	q, sub := posturesql.New(tx), &askSubject{app: in.Target}
	switch in.Kind {
	case AskExploited, AskControl, AskReach:
	case AskRelease:
		app, err := q.DeploymentApplication(ctx, in.Target)
		if err != nil {
			return nil, notFound(err)
		}
		sub.app, sub.deployment = app, &in.Target
	case AskWaiver:
		x, err := q.WaiverForDecision(ctx, in.Target)
		if err != nil {
			return nil, notFound(err)
		}
		sub.app, sub.exception = x.ApplicationID, &in.Target
		if x.RequestedBy != "" {
			sub.to = []string{x.RequestedBy}
		}
		mine, err := s.decidable(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		if _, ok, _ := mine.pick(x.StepIds); !ok && !secures(actor) {
			return nil, engine.ErrForbidden
		}
	default:
		return nil, engine.InvalidValue("kind", "domanda sconosciuta")
	}
	if err := core.AppReadable(ctx, tx, sub.app); err != nil {
		return nil, err
	}
	if len(sub.to) == 0 {
		var err error
		if sub.to, err = vulns.ApplicationContacts(ctx, tx, sub.app); err != nil {
			return nil, err
		}
	}
	return sub, nil
}

// Answer registra la risposta di chi risponde dell'applicazione, o di chi ha chiesto la deroga, e avvisa chi ha
// fatto la domanda.
func (s *Service) Answer(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, text string) error {
	q := posturesql.New(tx)
	a, err := q.AskByID(ctx, id)
	if err != nil {
		return notFound(err)
	}
	if err := core.AppReadable(ctx, tx, a.ApplicationID); err != nil {
		return err
	}
	if text = core.Clip(text, 2000); text == "" {
		return engine.Required("answer", "scrivi la risposta")
	}
	if a.Answered || a.Closed {
		return engine.InvalidCode("validation.devsecops.ask_closed", "answer", "a questa domanda è già stata data una risposta")
	}
	contacts, err := vulns.ApplicationContacts(ctx, tx, a.ApplicationID)
	if err != nil {
		return err
	}
	if a.Requester != actor.MemberID && !slices.Contains(contacts, actor.MemberID) {
		if !engine.ActsAsAdmin(actor) {
			return engine.ErrForbidden
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "security.answer", ElementID: a.ApplicationID, Members: contacts, NeedReason: true}); err != nil {
			return err
		}
	}
	if err := q.AnswerAsk(ctx, posturesql.AnswerAskParams{ID: id, Answer: text, MemberID: sqlval.OptionalString(actor.MemberID), At: stamp(s.NowUTC())}); err != nil {
		return err
	}
	if a.AskedBy != "" {
		if err := s.NotifyVuln(ctx, tx, a.ApplicationID, actor.MemberID, []string{a.AskedBy}, nil, askNotice{Event: "security_answer", Ask: a.Kind}); err != nil {
			return err
		}
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.security_answer", "application", a.ApplicationID, askAudit{Kind: a.Kind, Application: a.ApplicationID})
}

// SeenInstall dice che la sicurezza ha visto una versione uscita senza il via libera e non aspetta altro.
func (s *Service) SeenInstall(ctx context.Context, tx pgx.Tx, actor engine.Actor, deployment, note string) error {
	if !secures(actor) {
		return engine.ErrForbidden
	}
	q := posturesql.New(tx)
	app, err := q.DeploymentApplication(ctx, deployment)
	if err != nil {
		return notFound(err)
	}
	if app == "" {
		return engine.ErrNotFound
	}
	if err := core.AppReadable(ctx, tx, app); err != nil {
		return err
	}
	who, now, note := sqlval.OptionalString(actor.MemberID), s.NowUTC(), core.Clip(note, 2000)
	n, err := q.CloseReleaseAsks(ctx, posturesql.CloseReleaseAsksParams{DeploymentID: deployment, MemberID: who, At: stamp(now), Note: note})
	if err != nil {
		return err
	}
	if n == 0 {
		if err := q.InsertSeenRelease(ctx, posturesql.InsertSeenReleaseParams{ID: db.NewID(), ApplicationID: app, DeploymentID: deployment, MemberID: who, At: stamp(now), Note: note}); err != nil {
			return err
		}
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.unapproved_release_seen", "deployment", deployment, askAudit{Kind: AskRelease, Application: app, Deployment: deployment})
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	return err
}
