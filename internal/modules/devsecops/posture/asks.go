package posture

import (
	"context"
	"encoding/json"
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
	// Due: entro quando va fatta; Wanted: la data che chi risponde vorrebbe al suo posto. AAAA-MM-GG, vuote se non ci sono.
	Due     string     `json:"due"`
	Wanted  string     `json:"wanted"`
	TakenBy string     `json:"taken_by"`
	TakenAt *time.Time `json:"taken_at"`
	DoneBy  string     `json:"done_by"`
	DoneAt  *time.Time `json:"done_at"`
	// Said e Reply: l'ultima cosa detta da chi risponde e dalla sicurezza.
	Said  string `json:"said"`
	Reply string `json:"reply"`
	// FoundAt: quando un controllo l'ha trovata ancora lì dopo che era stata data per fatta, e dove.
	FoundAt    *time.Time `json:"found_at"`
	FoundWhere []string   `json:"found_where"`
	Outcome    string     `json:"outcome"`

	askedBy  string
	problems []askProblem
	about    string
}

// askProblem è un problema che si è chiesto di correggere.
type askProblem struct {
	CVE     string `json:"cve"`
	Package string `json:"package"`
	FixedIn string `json:"fixed_in"`
	Summary string `json:"summary"`
	Kev     bool   `json:"kev"`
}

// askKey trova la domanda di una cosa: l'applicazione, la versione o la deroga.
type askKey struct{ kind, id string }

// keyOf: correggere un'applicazione è la stessa richiesta, che sia nata da un attacco o da come si raggiunge.
func keyOf(kind, id string) askKey {
	if kind == AskExploited {
		kind = AskReach
	}
	return askKey{kind, id}
}

func sameKinds(kind string) []string {
	if kind == AskExploited || kind == AskReach {
		return []string{AskExploited, AskReach}
	}
	return []string{kind}
}

// asks legge le domande delle applicazioni guardate, la più recente per ogni cosa.
func (b *builder) asks(ctx context.Context) (err error) {
	b.byKey, err = loadAsks(ctx, b.q, b.sc.ids, b.now)
	return err
}

func loadAsks(ctx context.Context, q *posturesql.Queries, ids []string, now time.Time) (map[askKey]*Ask, error) {
	list, err := listAsks(ctx, q, ids, now)
	if err != nil {
		return nil, err
	}
	byKey := map[askKey]*Ask{}
	for _, a := range list {
		if k := keyOf(a.Kind, a.target()); byKey[k] == nil {
			byKey[k] = a
		}
	}
	return byKey, nil
}

// listAsks legge tutte le domande delle applicazioni indicate, dalla più recente.
func listAsks(ctx context.Context, q *posturesql.Queries, ids []string, now time.Time) ([]*Ask, error) {
	rows, err := q.Asks(ctx, posturesql.AsksParams{Ids: ids, Since: stamp(now.AddDate(0, 0, -2*maxDays))})
	if err != nil {
		return nil, err
	}
	out := make([]*Ask, len(rows))
	for i, r := range rows {
		a := &Ask{ID: r.ID, Kind: r.Kind, Application: r.ApplicationID, Deployment: r.DeploymentID, Exception: r.ExceptionID, Message: r.Message,
			AskedBy: r.AskedBy, AskedAt: moment(r.AskedAt), RemindedAt: moment(r.RemindedAt), Answer: r.Answer, AnsweredBy: r.AnsweredBy, AnsweredAt: moment(r.AnsweredAt),
			ClosedBy: r.ClosedBy, ClosedAt: moment(r.ClosedAt), CloseNote: r.CloseNote, Due: date(r.DueOn), Wanted: date(r.WantedOn),
			TakenBy: r.TakenBy, TakenAt: moment(r.TakenAt), DoneBy: r.DoneBy, DoneAt: moment(r.DoneAt), Said: r.Said, Reply: r.Reply,
			FoundAt: moment(r.FoundAt), FoundWhere: r.FoundWhere, Outcome: r.Outcome, askedBy: r.AskedByID, about: r.Version}
		if r.Waiver > 0 {
			a.about = waiverKey(r.Waiver)
		}
		if err := json.Unmarshal(r.Problems, &a.problems); err != nil {
			return nil, err
		}
		out[i] = a
	}
	return out, nil
}

func date(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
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
	reminder, err := s.sendAsk(ctx, tx, actor, in, sub)
	if err != nil {
		return nil, err
	}
	if err := s.NotifyVuln(ctx, tx, sub.app, actor.MemberID, sub.to, nil, askNotice{Event: "security_ask", Ask: in.Kind}); err != nil {
		return nil, err
	}
	return &AskResult{People: len(sub.to), Reminder: reminder}, core.AuditDeployPayload(ctx, tx, actor, "devsecops.security_ask", "application", sub.app,
		askAudit{Kind: in.Kind, Application: sub.app, Reminder: reminder, Deployment: sqlval.Deref(sub.deployment), Exception: sqlval.Deref(sub.exception)})
}

// sendAsk scrive la domanda, o sollecita quella aperta. Una che ha già avuto risposta si chiude: chiedere ancora è
// un'altra domanda.
func (s *Service) sendAsk(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AskInput, sub *askSubject) (reminder bool, err error) {
	q, now, msg := posturesql.New(tx), s.NowUTC(), core.Clip(in.Message, 2000)
	wanted, due, err := s.askedProblems(ctx, tx, actor, in.Kind, sub.app)
	if err != nil {
		return false, err
	}
	open, err := q.OpenAsk(ctx, posturesql.OpenAskParams{Kinds: sameKinds(in.Kind), ApplicationID: sub.app, DeploymentID: sub.deployment, ExceptionID: sub.exception})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if err == nil && !open.Answered {
		if open.LastAt.Time.After(now.Add(-askEvery)) {
			return false, engine.InvalidCode("validation.devsecops.ask_recent", "target", "l'hai già chiesto oggi: si può sollecitare una volta al giorno")
		}
		all, err := joinProblems(open.Problems, wanted)
		if err != nil {
			return false, err
		}
		return true, q.RemindAsk(ctx, posturesql.RemindAskParams{ID: open.ID, At: stamp(now), Message: msg, Problems: all, DueOn: due})
	}
	who := sqlval.OptionalString(actor.MemberID)
	if err == nil {
		if err := q.CloseAsk(ctx, posturesql.CloseAskParams{ID: open.ID, MemberID: who, At: stamp(now), Outcome: OutcomeSeen}); err != nil {
			return false, err
		}
	}
	all, err := joinProblems(nil, wanted)
	if err != nil {
		return false, err
	}
	return false, q.InsertAsk(ctx, posturesql.InsertAskParams{ID: db.NewID(), Kind: in.Kind, ApplicationID: sub.app, DeploymentID: sub.deployment,
		ExceptionID: sub.exception, Message: msg, AskedBy: who, At: stamp(now), Problems: all, DueOn: due})
}

// askedProblems dice che cosa si sta chiedendo di correggere, ed entro quando.
func (s *Service) askedProblems(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, app string) ([]askProblem, *time.Time, error) {
	if kind != AskExploited && kind != AskReach {
		return nil, nil, nil
	}
	apps, err := s.fetch(ctx, tx, posturesql.ApplicationsParams{Application: app}, actor)
	if err != nil {
		return nil, nil, err
	}
	g, err := loadGraph(ctx, posturesql.New(tx), apps)
	if err != nil {
		return nil, nil, err
	}
	a := g.apps[app]
	if a == nil {
		return nil, nil, nil
	}
	var out []askProblem
	var due *time.Time
	for _, p := range a.Problems {
		if kind == AskExploited && !p.Kev {
			continue
		}
		out = append(out, askProblem{CVE: p.CVE, Package: p.Package, FixedIn: p.FixedIn, Summary: core.Clip(p.Summary, 300), Kev: p.Kev})
		if p.DueAt != nil && (due == nil || p.DueAt.Before(*due)) {
			due = p.DueAt
		}
	}
	return out, due, nil
}

// joinProblems unisce i problemi già chiesti a quelli di adesso.
func joinProblems(before []byte, now []askProblem) ([]byte, error) {
	all := []askProblem{}
	if len(before) > 0 {
		if err := json.Unmarshal(before, &all); err != nil {
			return nil, err
		}
	}
	for _, p := range now {
		if !slices.ContainsFunc(all, func(x askProblem) bool { return x.CVE == p.CVE && x.Package == p.Package }) {
			all = append(all, p)
		}
	}
	return json.Marshal(all)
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
	if _, err := answerable(ctx, tx, actor, a); err != nil {
		return err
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

// answerable controlla che chi agisce risponda dell'applicazione, o abbia chiesto la deroga di cui si parla; chi amministra
// lo fa d'ufficio. Restituisce a chi tocca.
func answerable(ctx context.Context, tx pgx.Tx, actor engine.Actor, a posturesql.AskByIDRow) ([]string, error) {
	contacts, err := vulns.ApplicationContacts(ctx, tx, a.ApplicationID)
	if err != nil {
		return nil, err
	}
	if (a.Requester != "" && a.Requester == actor.MemberID) || slices.Contains(contacts, actor.MemberID) {
		return contacts, nil
	}
	if !engine.ActsAsAdmin(actor) {
		return nil, engine.ErrForbidden
	}
	return contacts, engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "security.answer", ElementID: a.ApplicationID, Members: contacts, NeedReason: true})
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
