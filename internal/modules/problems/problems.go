// Package problems è «dal problema all'azione»: da una
// vulnerabilità, un blocco del gate, un requisito non soddisfatto o un'aderenza mancante, crea il
// lavoro giusto nel team dell'applicazione senza riscrivere i dati del problema, e tiene il
// collegamento tracciato (tabella problem_links, relazione «raised_from» nel grafo).
//
// Eccezione, deroga, override e pull request di adozione restano nei loro moduli: qui si
// leggono per mostrare, dalla stessa riga del problema, tutto ciò che è stato fatto.
package problems

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/problems/internal/problemsql"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Tipi di problema.
const (
	KindFinding     = "finding"
	KindGate        = "gate_decision"
	KindRequirement = "requirement"
	KindAdherence   = "adherence"

	// RelRaisedFrom: elemento di lavoro → applicazione o requisito da cui nasce.
	RelRaisedFrom = "raised_from"

	TaskType = "task"
)

// Kinds sono i tipi ammessi.
var Kinds = []string{KindFinding, KindGate, KindRequirement, KindAdherence}

// Actions sono le azioni che un collegamento può registrare.
var Actions = []string{"work_item", "exception", "override", "adoption_pr"}

// Subject è un problema di un tipo registrato da un altro modulo: applicazione e team a cui va il
// lavoro, elemento da collegare oltre all'applicazione, testi già nella lingua di chi agisce.
type Subject struct {
	App, Team, Element string
	Label              string
	Title, Body        string
	Reason             string
	Extra              map[string]string
}

// Resolver legge un problema del suo tipo dal riferimento.
type Resolver func(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Subject, error)

var resolvers = map[string]Resolver{}

// RegisterKind aggiunge un tipo di problema (per esempio «continuity» della continuità operativa).
// Va chiamata all'avvio, prima di servire le richieste.
func RegisterKind(kind string, fn Resolver) {
	resolvers[kind] = fn
	if !slices.Contains(Kinds, kind) {
		Kinds = append(Kinds, kind)
	}
}

// Service è il modulo.
type Service struct {
	eng *engine.Service
	Now func() time.Time
}

// New crea il servizio.
func New(eng *engine.Service) *Service { return &Service{eng: eng, Now: time.Now} }

// AppRef è l'applicazione del problema.
type AppRef struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// TeamRef è il team a cui va il lavoro.
type TeamRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	HasSpace bool   `json:"has_space"`
}

// Link è un collegamento del problema: lavoro creato, eccezione, deroga, override o pull request.
type Link struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	// Derived: letto da un altro modulo (eccezione, override, PR), non creato da qui.
	Derived bool       `json:"derived"`
	Ref     string     `json:"ref"`
	Label   string     `json:"label"`
	Status  string     `json:"status"`
	URL     string     `json:"url,omitempty"`
	At      *time.Time `json:"at"`
	By      *string    `json:"by"`
	// Element: per un elemento di lavoro, la sua chiave (apribile in /e/<chiave>).
	Element string `json:"element,omitempty"`
}

// Context è ciò che serve all'interfaccia per proporre le azioni su un problema.
type Context struct {
	Kind        string            `json:"kind"`
	Ref         string            `json:"ref"`
	Label       string            `json:"label"`
	Application *AppRef           `json:"application"`
	Team        *TeamRef          `json:"team"`
	Title       string            `json:"title"`
	Body        string            `json:"body"`
	Reason      string            `json:"reason"`
	Extra       map[string]string `json:"extra"`
	Links       []Link            `json:"links"`
	Can         map[string]bool   `json:"can"`
}

type subject struct {
	// custom: problema di un tipo registrato da un altro modulo (RegisterKind), con i suoi testi.
	custom *Subject
	label  string
	app    string // id dell'applicazione
	team   string // team proposto
	extra  map[string]string
	// elemento a cui collegare il lavoro oltre all'applicazione (il requisito)
	element string
}

func orDash(lang, s string) string {
	if strings.TrimSpace(s) == "" {
		return i18n.T(lang, "problems.not_given")
	}
	return s
}

// resolve legge il problema e propone titolo, descrizione e motivo.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, ref, control string) (*subject, error) {
	lang := i18n.Lang(ctx)
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, engine.Required("ref", "indica il problema")
	}
	sub := &subject{extra: map[string]string{}}
	var err error
	switch kind {
	case KindFinding:
		err = resolveFinding(ctx, tx, lang, ref, sub)
	case KindGate:
		err = resolveGate(ctx, tx, lang, ref, sub)
	case KindRequirement:
		err = s.resolveRequirement(ctx, tx, actor, ref, sub)
	case KindAdherence:
		err = s.resolveAdherence(ctx, tx, actor, ref, control, sub)
	default:
		err = resolveCustom(ctx, tx, actor, kind, ref, sub)
	}
	if err != nil {
		return nil, err
	}
	if sub.app != "" && sub.team == "" {
		// L'errore si ignora: senza squadra proprietaria la proposta resta vuota.
		if team, err := problemsql.New(tx).ApplicationOwnerTeam(ctx, sub.app); err == nil && team != nil {
			sub.team = *team
		}
	}
	return sub, nil
}

// resolveFinding compila il soggetto dalla vulnerabilità.
func resolveFinding(ctx context.Context, tx pgx.Tx, lang, ref string, sub *subject) error {
	f, err := problemsql.New(tx).FindingSubject(ctx, ref)
	app, team, cve, sev, pkg, ver, fixed, due := f.ApplicationElementID, f.TeamID, f.Cve, f.Severity, f.Package, f.InstalledVersion, f.FixedIn, f.DueAt
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("ref", "", "vulnerabilità inesistente")
	}
	if err != nil {
		return err
	}
	if app == nil {
		return engine.InvalidCode("validation.problems.no_application", "ref", "la vulnerabilità non ha un'applicazione")
	}
	sub.app = *app
	if team != nil {
		sub.team = *team
	}
	sub.label = strings.TrimSpace(cve + " · " + pkg)
	sub.extra["cve"], sub.extra["severity"] = cve, sev
	dueText := i18n.T(lang, "problems.none")
	if due != nil {
		dueText = due.Format(time.DateOnly)
	}
	sub.extra["due"] = dueText
	sub.extra["fixed_in"] = fixed
	sub.extra["package"], sub.extra["version"] = pkg, ver
	return nil
}

// resolveGate compila il soggetto dalla decisione del cancello.
func resolveGate(ctx context.Context, tx pgx.Tx, lang, ref string, sub *subject) error {
	g, err := problemsql.New(tx).GateSubject(ctx, ref)
	app, env, version, outcome := g.ApplicationElementID, g.Environment, g.Version, g.Outcome
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("ref", "", "decisione inesistente")
	}
	if err != nil {
		return err
	}
	sub.app = app
	sub.label = env + " · " + orDash(lang, version)
	msgs, err := gateMessages(ctx, tx, ref)
	if err != nil {
		return err
	}
	sub.extra["environment"], sub.extra["version"], sub.extra["outcome"] = env, version, outcome
	sub.extra["reasons"] = strings.Join(msgs, "; ")
	sub.extra["reasons_list"] = "- " + strings.Join(msgs, "\n- ")
	return nil
}

// resolveRequirement compila il soggetto dal requisito e dall'applicazione toccata dal suo impatto.
func (s *Service) resolveRequirement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, sub *subject) error {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	impact, err := problemsql.New(tx).RequirementImpact(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("ref", "", "requisito inesistente")
	}
	if err != nil {
		return err
	}
	sub.label = el.Key + " · " + el.Title
	sub.element = el.ID
	sub.extra["key"], sub.extra["title"] = el.Key, el.Title
	if impact != nil {
		ia, err := problemsql.New(tx).ImpactApplication(ctx, *impact)
		if err != nil {
			return err
		}
		sub.app = ia.ApplicationID
		if ia.TeamID != nil {
			sub.team = *ia.TeamID
		}
	}
	return nil
}

// resolveAdherence compila il soggetto dall'applicazione di cui si chiede l'adesione.
func (s *Service) resolveAdherence(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, control string, sub *subject) error {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	sub.app = el.ID
	sub.label = el.Title
	sub.extra["controls"] = strings.TrimSpace(control)
	return nil
}

// resolveCustom compila il soggetto con il risolutore registrato per un tipo di problema di un modulo.
func resolveCustom(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, ref string, sub *subject) error {
	fn, ok := resolvers[kind]
	if !ok {
		return engine.InvalidValue("kind", "tipo di problema non ammesso (%s)", strings.Join(Kinds, ", "))
	}
	c, err := fn(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	sub.custom, sub.label, sub.app, sub.team, sub.element = c, c.Label, c.App, c.Team, c.Element
	for k, v := range c.Extra {
		sub.extra[k] = v
	}
	return nil
}

func gateMessages(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	rows, err := problemsql.New(tx).GateMessages(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if r.Message != "" {
			out = append(out, r.Message)
		} else {
			out = append(out, r.Label)
		}
	}
	return out, nil
}

// compose riempie i testi proposti, nella lingua di chi agisce.
func compose(ctx context.Context, kind string, sub *subject, app *AppRef) (title, body, reason string) {
	lang := i18n.Lang(ctx)
	name := ""
	if app != nil {
		name = app.Title
	}
	x := sub.extra
	if c := sub.custom; c != nil {
		return c.Title, c.Body, c.Reason
	}
	switch kind {
	case KindFinding:
		p := i18n.P{"cve": x["cve"], "app": name, "severity": x["severity"], "package": x["package"], "version": x["version"], "fixed": orDash(lang, x["fixed_in"]), "due": x["due"]}
		return i18n.T(lang, "problems.finding.title", p), i18n.T(lang, "problems.finding.body", p), i18n.T(lang, "problems.finding.reason", p)
	case KindGate:
		p := i18n.P{"app": name, "environment": x["environment"], "version": orDash(lang, x["version"]), "reasons": x["reasons_list"]}
		r := i18n.P{"reasons": x["reasons"]}
		return i18n.T(lang, "problems.gate.title", p), i18n.T(lang, "problems.gate.body", p), i18n.T(lang, "problems.gate.reason", r)
	case KindRequirement:
		p := i18n.P{"key": x["key"], "title": x["title"]}
		return i18n.T(lang, "problems.requirement.title", p), i18n.T(lang, "problems.requirement.body", p), i18n.T(lang, "problems.requirement.reason", p)
	default:
		c := x["controls"]
		if c == "" {
			c = i18n.T(lang, "problems.not_given")
		}
		p := i18n.P{"app": name, "controls": c}
		return i18n.T(lang, "problems.adherence.title", p), i18n.T(lang, "problems.adherence.body", p), ""
	}
}

func (s *Service) appRef(ctx context.Context, tx pgx.Tx, id string) (*AppRef, error) {
	if id == "" {
		return nil, nil
	}
	a, err := problemsql.New(tx).AppRef(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &AppRef{ID: a.ID, Key: a.Key, Title: a.Title}, nil
}

func teamRef(ctx context.Context, tx pgx.Tx, id string) (*TeamRef, error) {
	if id == "" {
		return nil, nil
	}
	t, err := problemsql.New(tx).TeamRef(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &TeamRef{ID: t.ID, Name: t.Name, HasSpace: t.HasSpace}, nil
}

// Context propone le azioni su un problema e ne elenca i collegamenti.
func (s *Service) Context(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, ref, control string) (*Context, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	sub, err := s.resolve(ctx, tx, actor, kind, ref, control)
	if err != nil {
		return nil, err
	}
	app, err := s.appRef(ctx, tx, sub.app)
	if err != nil {
		return nil, err
	}
	team, err := teamRef(ctx, tx, sub.team)
	if err != nil {
		return nil, err
	}
	out := &Context{Kind: kind, Ref: strings.TrimSpace(ref), Label: sub.label, Application: app, Team: team, Extra: sub.extra,
		Can: map[string]bool{"work_item": actor.Has(rbac.ElementWrite)}}
	out.Title, out.Body, out.Reason = compose(ctx, kind, sub, app)
	if out.Links, err = s.Links(ctx, tx, kind, out.Ref, sub.app); err != nil {
		return nil, err
	}
	return out, nil
}

// WorkInput crea l'elemento di lavoro del problema.
type WorkInput struct {
	Kind       string `json:"kind"`
	Ref        string `json:"ref"`
	Control    string `json:"control"`
	Title      string `json:"title"`
	Body       string `json:"body_text"`
	TeamID     string `json:"team_id"`
	AssigneeID string `json:"assignee_id"`
	Due        string `json:"due"`
}

// CreateWork crea un task nello spazio del team, lo collega all'applicazione (e al requisito) con
// «raised_from» e registra il collegamento. Non tocca i dati del problema.
func (s *Service) CreateWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, in WorkInput) (*Link, error) {
	if !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	sub, err := s.resolve(ctx, tx, actor, in.Kind, in.Ref, in.Control)
	if err != nil {
		return nil, err
	}
	app, err := s.appRef(ctx, tx, sub.app)
	if err != nil {
		return nil, err
	}
	teamID := strings.TrimSpace(in.TeamID)
	if teamID == "" {
		teamID = sub.team
	}
	if teamID == "" {
		return nil, engine.Required("team_id", "scegli il team a cui va il lavoro")
	}
	spaceKey, err := ensureSpaceKey(ctx, tx, actor, teamID)
	if err != nil {
		return nil, err
	}
	task, err := s.createTask(ctx, tx, actor, in, sub, app, spaceKey)
	if err != nil {
		return nil, err
	}
	if err := s.ensureRelation(ctx, tx); err != nil {
		return nil, err
	}
	for _, target := range []string{sub.app, sub.element} {
		if target == "" || target == task.ID {
			continue
		}
		if err := relate(ctx, tx, actor, task.ID, target); err != nil {
			return nil, err
		}
	}
	id := db.NewID()
	if err := insertWorkLink(ctx, tx, actor, id, in.Kind, in.Ref, sub, task); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "problem.work_item", EntityType: "element", EntityID: task.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, problemAudit{Kind: in.Kind, Ref: in.Ref}); err != nil {
		return nil, err
	}
	now := s.Now()
	return &Link{ID: id, Action: "work_item", Ref: task.Key, Label: task.Title, Element: task.Key, Status: task.State, At: &now}, nil
}

// ensureSpaceKey restituisce la chiave dello spazio del team, creandolo se il team non ne ha ancora uno.
func ensureSpaceKey(ctx context.Context, tx pgx.Tx, actor engine.Actor, teamID string) (string, error) {
	spaceKey, err := problemsql.New(tx).TeamSpaceKey(ctx, teamID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
	}
	if err != nil {
		return "", err
	}
	if spaceKey == nil {
		// Un team senza spazio di lavoro lo riceve adesso (come alla creazione di un team nuovo).
		if _, err := work.EnsureTeamSpace(ctx, tx, actor, work.SpaceInput{TeamID: teamID}); err != nil {
			return "", err
		}
		key, err := problemsql.New(tx).TeamSpaceKeyAfterEnsure(ctx, teamID)
		if err != nil {
			return "", err
		}
		spaceKey = &key
	}
	return *spaceKey, nil
}

// createTask crea il task nello spazio del team, con titolo e testo proposti o scelti da chi chiede, e la scadenza se c'è.
func (s *Service) createTask(ctx context.Context, tx pgx.Tx, actor engine.Actor, in WorkInput, sub *subject, app *AppRef, spaceKey string) (*engine.Element, error) {
	title, body, _ := compose(ctx, in.Kind, sub, app)
	if t := strings.TrimSpace(in.Title); t != "" {
		title = t
	}
	if b := strings.TrimSpace(in.Body); b != "" {
		body = b
	}
	var due *time.Time
	if d := strings.TrimSpace(in.Due); d != "" {
		t, err := time.Parse(time.DateOnly, d)
		if err != nil {
			return nil, engine.DateInvalid("due", "data non valida (AAAA-MM-GG)")
		}
		due = &t
	}
	task, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: spaceKey, TypeKey: TaskType, Title: clip.TrimmedRunes(title, 500), BodyText: clip.TrimmedRunes(body, 20000), AssigneeID: strings.TrimSpace(in.AssigneeID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "assignee_id", "membro inesistente")
		}
		return nil, err
	}
	if due != nil {
		if err := problemsql.New(tx).SetDue(ctx, problemsql.SetDueParams{ID: task.ID, DueAt: due}); err != nil {
			return nil, err
		}
	}
	return task, nil
}

// LinkInput registra un collegamento già creato altrove (la pull request di adozione).
type LinkInput struct {
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Action string `json:"action"`
	Target string `json:"target_ref"`
	Label  string `json:"target_label"`
	Note   string `json:"note"`
}

// AddLink registra che un'azione svolta in un altro modulo (eccezione, override, PR) nasce da questo problema.
func (s *Service) AddLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, in LinkInput) (*Link, error) {
	if !actor.Has(rbac.ElementWrite) {
		return nil, engine.ErrForbidden
	}
	if !slices.Contains(Actions, in.Action) || in.Action == "work_item" {
		return nil, engine.InvalidValue("action", "azione non ammessa (%s)", strings.Join(Actions[1:], ", "))
	}
	if strings.TrimSpace(in.Target) == "" {
		return nil, engine.Required("target_ref", "indica che cosa è stato creato")
	}
	sub, err := s.resolve(ctx, tx, actor, in.Kind, in.Ref, "")
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := problemsql.New(tx).InsertLink(ctx, problemsql.InsertLinkParams{ID: id, SourceKind: in.Kind, SourceRef: strings.TrimSpace(in.Ref),
		SourceLabel: clip.TrimmedRunes(sub.label, 300), ApplicationID: optionalTrim(sub.app), Action: in.Action, TargetRef: clip.TrimmedRunes(in.Target, 500),
		TargetLabel: clip.TrimmedRunes(in.Label, 500), Note: clip.TrimmedRunes(in.Note, 2000), CreatedBy: optionalTrim(actor.MemberID)}); err != nil {
		return nil, err
	}
	now := s.Now()
	return &Link{ID: id, Action: in.Action, Ref: in.Target, Label: in.Label, URL: urlOf(in.Target), At: &now}, nil
}

func urlOf(ref string) string {
	if strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "http://") {
		return ref
	}
	return ""
}

func (s *Service) ensureRelation(ctx context.Context, tx pgx.Tx) error {
	return problemsql.New(tx).EnsureRelation(ctx, problemsql.EnsureRelationParams{ID: db.NewID(), Key: RelRaisedFrom})
}

func relate(ctx context.Context, tx pgx.Tx, actor engine.Actor, sourceID, targetID string) error {
	n, err := problemsql.New(tx).Relate(ctx, problemsql.RelateParams{ID: db.NewID(), Key: RelRaisedFrom, SourceID: sourceID, TargetID: targetID, CreatedBy: optionalTrim(actor.MemberID)})
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	if err := engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", RelRaisedFrom, relationTarget{Target: targetID}, nil); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, targetID, actor.MemberID, "relation", RelRaisedFrom+".inverse", relationSource{Source: sourceID}, nil)
}

// Links elenca ciò che è stato fatto a partire dal problema: il lavoro creato da qui e, letti dagli
// altri moduli, eccezioni, deroghe, override e pull request di adozione.
func (s *Service) Links(ctx context.Context, tx pgx.Tx, kind, ref, appID string) ([]Link, error) {
	out := []Link{}
	rows, err := problemsql.New(tx).RegisteredLinks(ctx, problemsql.RegisteredLinksParams{Kind: kind, Ref: ref})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		l := Link{ID: r.ID, Action: r.Action, Ref: r.TargetRef, Label: r.TargetLabel, Status: r.Status, At: &r.CreatedAt, By: r.DisplayName}
		if r.ElementKey != "" {
			l.Element, l.Ref = r.ElementKey, r.ElementKey
		}
		l.URL = urlOf(l.Ref)
		out = append(out, l)
	}
	derived, err := s.derived(ctx, tx, kind, ref, appID)
	if err != nil {
		return nil, err
	}
	// Un collegamento registrato e quello letto dal modulo possono descrivere la stessa cosa.
	for _, d := range derived {
		if !slices.ContainsFunc(out, func(l Link) bool { return l.Action == d.Action && l.Ref == d.Ref }) {
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b Link) int {
		switch {
		case a.At == nil || b.At == nil:
			return 0
		case a.At.Before(*b.At):
			return -1
		case a.At.After(*b.At):
			return 1
		}
		return 0
	})
	return out, nil
}

func (s *Service) derived(ctx context.Context, tx pgx.Tx, kind, ref, appID string) ([]Link, error) {
	q := problemsql.New(tx)
	var rows []derivedRow
	var err error
	switch kind {
	case KindFinding:
		rows, err = q.FindingDerivedLinks(ctx, ref)
	case KindGate:
		var r []problemsql.GateDerivedLinksRow
		r, err = q.GateDerivedLinks(ctx, ref)
		for _, x := range r {
			rows = append(rows, derivedRow(x))
		}
	case KindRequirement:
		var r []problemsql.RequirementDerivedLinksRow
		r, err = q.RequirementDerivedLinks(ctx, ref)
		for _, x := range r {
			rows = append(rows, derivedRow(x))
		}
	case KindAdherence:
		if appID == "" {
			return nil, nil
		}
		var r []problemsql.AdherenceDerivedLinksRow
		r, err = q.AdherenceDerivedLinks(ctx, appID)
		for _, x := range r {
			rows = append(rows, derivedRow(x))
		}
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Link
	for _, r := range rows {
		l := Link{Derived: true, ID: r.ID, Action: r.Action, Label: r.Label, Status: r.Status, URL: r.Url, At: &r.At, By: r.By, Ref: r.Ref}
		if kind == KindRequirement {
			l.Element = r.Ref
		}
		out = append(out, l)
	}
	return out, nil
}

// ElementLinks elenca i collegamenti dal lato del lavoro: da quali problemi nasce l'elemento.
type Origin struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"`
	Ref   string     `json:"ref"`
	Label string     `json:"label"`
	At    *time.Time `json:"at"`
	By    *string    `json:"by"`
	// Application: l'applicazione del problema (chiave e nome).
	Application *AppRef `json:"application"`
}

// Origins elenca i problemi da cui nasce un elemento di lavoro.
func (s *Service) Origins(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Origin, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := problemsql.New(tx).LinkOrigins(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := []Origin{}
	for _, r := range rows {
		o := Origin{ID: r.ID, Kind: r.SourceKind, Ref: r.SourceRef, Label: r.SourceLabel, At: &r.CreatedAt, By: r.DisplayName}
		if r.AppID != nil {
			o.Application = &AppRef{ID: *r.AppID, Key: r.AppKey, Title: *r.AppTitle}
		}
		out = append(out, o)
	}
	return out, nil
}
