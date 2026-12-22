package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/sectest/internal/sectestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Ref è un elemento citato.
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Code  string `json:"code,omitempty"`
	Title string `json:"title"`
}

// Person è un membro con un ruolo sul test.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Brief è un test in un elenco.
type Brief struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	State         string  `json:"state"`
	StateCategory string  `json:"state_category"`
	Kind          string  `json:"kind"`
	Stage         string  `json:"stage"`
	ExternalRef   *string `json:"external_ref"`
	Provider      string  `json:"provider"`
	Applications  []Ref   `json:"applications"`
	Project       *Ref    `json:"project"`
	WindowFrom    *string `json:"window_from"`
	WindowTo      *string `json:"window_to"`
	Outcome       *string `json:"outcome"`
	ConcludedAt   *string `json:"concluded_at"`
	OpenFindings  int     `json:"open_findings"`
	Checklist     [2]int  `json:"checklist"` // fatte, totali
	Late          int     `json:"checklist_late"`
}

// View è il dettaglio del test.
type View struct {
	Brief
	Versions    map[string]string `json:"versions"` // chiave dell'applicazione → versione provata
	Scope       string            `json:"scope"`
	CostBand    string            `json:"cost_band"`
	ReportURL   *string           `json:"report_url"`
	Owners      []Person          `json:"owners"`
	Testers     []Person          `json:"testers"`
	Items       []ChecklistItem   `json:"checklist_items"`
	Findings    []FindingBrief    `json:"findings"`
	Facts       map[string]int    `json:"counts"`
	Verified    int               `json:"verified_requirements"`
	Can         Can               `json:"can"`
	CreatedByID string            `json:"created_by,omitempty"`
}

// Can sono le azioni permesse all'attore.
type Can struct {
	Edit      bool `json:"edit"`
	Findings  bool `json:"findings"`
	Verify    bool `json:"verify"`
	Configure bool `json:"configure"`
}

// FindingBrief è un rilievo del test.
type FindingBrief struct {
	ID           string   `json:"id"`
	Reference    string   `json:"reference"`
	Title        string   `json:"title"`
	Severity     string   `json:"severity"`
	Stage        string   `json:"stage"`
	Open         bool     `json:"open"`
	Application  string   `json:"application"`
	Requirements []string `json:"requirements"`
}

// CreateInput è un test da richiedere.
type CreateInput struct {
	Kind         string            `json:"kind"`
	Title        string            `json:"title"`
	Project      string            `json:"project"`
	Applications []string          `json:"applications"` // codice, chiave o id
	Versions     map[string]string `json:"versions"`     // applicazione (codice, chiave o id) → versione
	Scope        string            `json:"scope"`
	CostBand     string            `json:"cost_band"`
	Provider     string            `json:"provider"`
	ExternalRef  string            `json:"external_ref"`
	WindowFrom   string            `json:"window_from"`
	WindowTo     string            `json:"window_to"`
	Owner        string            `json:"owner"`  // membro; predefinito chi lo richiede
	Tester       string            `json:"tester"` // membro, facoltativo
}

// UpdateInput sono i campi modificabili. Un puntatore nullo non cambia il campo; una stringa vuota lo svuota
// (date, progetto, codice del fornitore, esito, link del rapporto).
type UpdateInput struct {
	Title        *string            `json:"title"`
	Kind         *string            `json:"kind"`
	Project      *string            `json:"project"`
	Applications *[]string          `json:"applications"`
	Versions     *map[string]string `json:"versions"`
	Scope        *string            `json:"scope"`
	CostBand     *string            `json:"cost_band"`
	Provider     *string            `json:"provider"`
	ExternalRef  *string            `json:"external_ref"`
	WindowFrom   *string            `json:"window_from"`
	WindowTo     *string            `json:"window_to"`
	Outcome      *string            `json:"outcome"`
	ConcludedAt  *string            `json:"concluded_at"`
	ReportURL    *string            `json:"report_url"`
	Owner        *string            `json:"owner"`
	Tester       *string            `json:"tester"`
}

// KindName è il nome del tipo di test nella lingua.
func KindName(lang, kind string) string {
	return i18n.T(lang, "sectest.kind."+kind, nil)
}

func parseDay(field, s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, engine.DateInvalid(field, "data non valida (AAAA-MM-GG)")
	}
	return &t, nil
}

func day(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

type appInfo struct{ id, key, code, title string }

// resolveApp trova un'applicazione del catalogo da codice, chiave o id.
func resolveApp(ctx context.Context, tx pgx.Tx, ref string) (appInfo, error) {
	ref = strings.TrimSpace(ref)
	r, err := sectestsql.New(tx).ResolveApplication(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return appInfo{}, engine.NotFound("applications", "application", "l'applicazione %q non è nel catalogo", ref)
	}
	return appInfo{id: r.ID, key: r.Ref, code: r.Code, title: r.Title}, err
}

// resolveApps risolve le applicazioni (almeno una, senza doppioni) e le versioni.
func resolveApps(ctx context.Context, tx pgx.Tx, refs []string, versions map[string]string) ([]string, map[string]string, error) {
	var ids []string
	byRef := map[string]string{}
	for _, r := range refs {
		if strings.TrimSpace(r) == "" {
			continue
		}
		a, err := resolveApp(ctx, tx, r)
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(ids, a.id) {
			ids = append(ids, a.id)
		}
		byRef[strings.ToLower(strings.TrimSpace(r))] = a.id
	}
	if len(ids) == 0 {
		return nil, nil, engine.InvalidCode("validation.sectest.applications_required", "applications", "scegli almeno un'applicazione da provare")
	}
	out := map[string]string{}
	for r, v := range versions {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		id := byRef[strings.ToLower(strings.TrimSpace(r))]
		if id == "" {
			a, err := resolveApp(ctx, tx, r)
			if err != nil {
				return nil, nil, err
			}
			id = a.id
		}
		if !slices.Contains(ids, id) {
			return nil, nil, engine.InvalidCode("validation.sectest.version_app", "versions", "la versione indicata riguarda un'applicazione che il test non prova")
		}
		if len(v) > 100 {
			return nil, nil, engine.TooLong("versions", 100, "versione troppo lunga")
		}
		out[id] = v
	}
	return ids, out, nil
}

func (in *CreateInput) clean() error {
	in.Kind = strings.TrimSpace(in.Kind)
	if !slices.Contains(Kinds, in.Kind) {
		return engine.InvalidCode("validation.sectest.kind", "kind", "il tipo di test è pentest, dast, code_review o audit")
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Scope = strings.TrimSpace(in.Scope)
	in.CostBand = strings.TrimSpace(in.CostBand)
	in.Provider = strings.TrimSpace(in.Provider)
	in.ExternalRef = strings.TrimSpace(in.ExternalRef)
	return checkTexts(in.Scope, in.CostBand, in.Provider, in.ExternalRef)
}

func checkTexts(scope, cost, provider, ext string) error {
	switch {
	case len(scope) > 10000:
		return engine.TooLong("scope", 10000, "perimetro troppo lungo")
	case len(cost) > 200:
		return engine.TooLong("cost_band", 200, "fascia troppo lunga")
	case len(provider) > 200:
		return engine.TooLong("provider", 200, "fornitore troppo lungo")
	case len(ext) > 60:
		return engine.TooLong("external_ref", 60, "codice del fornitore troppo lungo")
	}
	return nil
}

func checkWindow(from, to *time.Time) error {
	if from != nil && to != nil && from.After(*to) {
		return engine.InvalidCode("validation.sectest.window", "window_to", "la finestra finisce prima di cominciare")
	}
	return nil
}

func (s *Service) testElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, engine.NotFound("ref", "", "test di sicurezza %q inesistente", ref)
	}
	return el, nil
}

func duplicateRef(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && strings.Contains(pg.ConstraintName, "external_ref") {
		return engine.InvalidCode("validation.sectest.external_ref_duplicate", "external_ref", "un altro test ha già questo codice del fornitore")
	}
	return err
}

// defaultTitle compone il titolo predefinito: tipo, codici delle applicazioni e anno.
func (s *Service) defaultTitle(ctx context.Context, tx pgx.Tx, in CreateInput, apps []string, from *time.Time) (string, error) {
	var codes []string
	for _, id := range apps {
		c, err := sectestsql.New(tx).ApplicationCode(ctx, id)
		if err != nil {
			return "", err
		}
		codes = append(codes, c)
	}
	year := s.today().Year()
	if from != nil {
		year = from.Year()
	}
	return i18n.T(i18n.Lang(ctx), "sectest.title", i18n.P{"kind": KindName(i18n.Lang(ctx), in.Kind), "apps": strings.Join(codes, ", "), "year": strconv.Itoa(year)}), nil
}

// createAudit è il dato registrato alla richiesta di un test.
type createAudit struct {
	Kind         string   `json:"kind"`
	Applications []string `json:"applications"`
	Project      string   `json:"project"`
}

// updateActivity è l'attività mostrata sul test dopo una modifica.
type updateActivity struct {
	Kind string `json:"kind"`
}

// Create richiede un test di sicurezza: nasce in «Richiesto».
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CreateInput) (*View, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	if err := s.ensureType(ctx, tx, actor); err != nil {
		return nil, err
	}
	apps, versions, err := resolveApps(ctx, tx, in.Applications, in.Versions)
	if err != nil {
		return nil, err
	}
	from, err := parseDay("window_from", in.WindowFrom)
	if err != nil {
		return nil, err
	}
	to, err := parseDay("window_to", in.WindowTo)
	if err != nil {
		return nil, err
	}
	if err := checkWindow(from, to); err != nil {
		return nil, err
	}
	var projectID string
	if strings.TrimSpace(in.Project) != "" {
		p, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Project))
		if err != nil || p.TypeKey != ProjType {
			return nil, engine.NotFound("project", "", "il progetto %q non esiste", in.Project)
		}
		projectID = p.ID
	}
	title := in.Title
	if title == "" {
		if title, err = s.defaultTitle(ctx, tx, in, apps, from); err != nil {
			return nil, err
		}
	}
	vraw, _ := json.Marshal(versions)
	act := elevated(actor)
	el, err := s.eng.Create(ctx, tx, act, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: title, DeferStart: true})
	if err != nil {
		return nil, err
	}
	q := sectestsql.New(tx)
	if err := q.CreateTest(ctx, sectestsql.CreateTestParams{ElementID: el.ID, Kind: in.Kind, ProjectID: sqlval.OptionalString(projectID), ApplicationIds: apps,
		Versions: vraw, Scope: in.Scope, CostBand: in.CostBand, Provider: in.Provider, ExternalRef: sqlval.OptionalString(in.ExternalRef), WindowFrom: from,
		WindowTo: to, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, duplicateRef(err)
	}
	if to != nil {
		if err := q.SetElementDue(ctx, sectestsql.SetElementDueParams{ID: el.ID, DueAt: to}); err != nil {
			return nil, err
		}
	}
	if _, err := s.eng.StartProcess(ctx, tx, act, el); err != nil {
		return nil, err
	}
	if err := s.assignCreators(ctx, tx, actor, el.ID, projectID, in); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "sectest.create", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, createAudit{Kind: in.Kind, Applications: apps, Project: projectID}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// assignCreators dà al nuovo test il responsabile, l'esecutore e, se c'è un progetto, il suo PM.
func (s *Service) assignCreators(ctx context.Context, tx pgx.Tx, actor engine.Actor, testID, projectID string, in CreateInput) error {
	owner := cmpOr(in.Owner, actor.MemberID)
	if owner != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, testID, RoleOwner, owner, "", true); err != nil {
			return err
		}
	}
	if in.Tester != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, testID, RoleTest, in.Tester, "", true); err != nil {
			return err
		}
	}
	if projectID != "" {
		return sectestsql.New(tx).InheritProjectManagers(ctx, sectestsql.InheritProjectManagersParams{TestID: testID, ProjectID: projectID, Role: RolePM})
	}
	return nil
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

// testState è lo stato del test letto per modificarlo.
type testState struct {
	kind, stage, scope, cost, provider string
	ext                                *string
	versions                           []byte
	apps                               []string
	project                            *string
	from, to, concluded                *time.Time
	outcome, report                    *string
}

func stateOf(r sectestsql.TestForUpdateRow) testState {
	return testState{kind: r.Kind, stage: r.Stage, scope: r.Scope, cost: r.CostBand, provider: r.Provider, ext: r.ExternalRef, versions: r.Versions,
		apps: r.ApplicationIds, project: r.ProjectElementID, from: r.WindowFrom, to: r.WindowTo, outcome: r.Outcome, concluded: r.ConcludedAt, report: r.ReportUrl}
}

// Update modifica il test. Un test annullato non cambia; uno concluso cambia solo il link del rapporto.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in UpdateInput) (*View, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	q := sectestsql.New(tx)
	row, err := q.TestForUpdate(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ref", "", "test %q senza dati", ref)
	}
	if err != nil {
		return nil, err
	}
	cur := stateOf(row)
	if cur.stage == StageCancelled {
		return nil, engine.InvalidCode("validation.sectest.locked", "stage", "il test è annullato: riaprilo per modificarlo")
	}
	if cur.stage == StageConcluded {
		locked := in
		locked.ReportURL = nil
		if locked != (UpdateInput{}) {
			return nil, engine.InvalidCode("validation.sectest.concluded_locked", "stage", "il test è concluso: si può solo aggiornare il link del rapporto")
		}
	}
	if err := s.applyUpdate(ctx, tx, actor, &cur, in); err != nil {
		return nil, err
	}
	if in.Title != nil {
		if t := strings.TrimSpace(*in.Title); t != "" {
			if err := q.SetElementTitle(ctx, sectestsql.SetElementTitleParams{ID: el.ID, Title: t}); err != nil {
				return nil, err
			}
		}
	}
	if err := q.UpdateTest(ctx, sectestsql.UpdateTestParams{TestID: el.ID, Kind: cur.kind, Scope: cur.scope, CostBand: cur.cost, Provider: cur.provider,
		ExternalRef: cur.ext, Versions: cur.versions, ApplicationIds: cur.apps, ProjectID: cur.project, WindowFrom: cur.from, WindowTo: cur.to,
		Outcome: cur.outcome, ConcludedAt: cur.concluded, ReportUrl: cur.report}); err != nil {
		return nil, duplicateRef(err)
	}
	if err := q.SetElementDue(ctx, sectestsql.SetElementDueParams{ID: el.ID, DueAt: cur.to}); err != nil {
		return nil, err
	}
	if err := s.updateRoles(ctx, tx, actor, el.ID, in); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "security_test", "update", updateActivity{Kind: cur.kind}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.update", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// updateRoles cambia il responsabile e l'esecutore del test se la richiesta li indica.
func (s *Service) updateRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, testID string, in UpdateInput) error {
	if in.Owner != nil {
		if err := s.setRole(ctx, tx, actor, testID, RoleOwner, *in.Owner); err != nil {
			return err
		}
	}
	if in.Tester != nil {
		return s.setRole(ctx, tx, actor, testID, RoleTest, *in.Tester)
	}
	return nil
}

// applyUpdate controlla i campi della richiesta e li porta nello stato corrente del test.
func (s *Service) applyUpdate(ctx context.Context, tx pgx.Tx, actor engine.Actor, cur *testState, in UpdateInput) error {
	if in.Kind != nil {
		k := strings.TrimSpace(*in.Kind)
		if !slices.Contains(Kinds, k) {
			return engine.InvalidCode("validation.sectest.kind", "kind", "il tipo di test è pentest, dast, code_review o audit")
		}
		if k != cur.kind && cur.stage != StageRequested {
			return engine.InvalidCode("validation.sectest.kind_locked", "kind", "il tipo si cambia solo finché il test è richiesto")
		}
		cur.kind = k
	}
	str := func(dst *string, p *string) {
		if p != nil {
			*dst = strings.TrimSpace(*p)
		}
	}
	str(&cur.scope, in.Scope)
	str(&cur.cost, in.CostBand)
	str(&cur.provider, in.Provider)
	ext := ""
	if cur.ext != nil {
		ext = *cur.ext
	}
	str(&ext, in.ExternalRef)
	cur.ext = sqlval.OptionalString(ext)
	if err := checkTexts(cur.scope, cur.cost, cur.provider, ext); err != nil {
		return err
	}
	if err := s.applyAppsAndDates(ctx, tx, cur, in); err != nil {
		return err
	}
	return s.applyProjectOutcomeReport(ctx, tx, actor, cur, in)
}

// applyAppsAndDates cambia applicazioni, versioni e finestra del test.
func (s *Service) applyAppsAndDates(ctx context.Context, tx pgx.Tx, cur *testState, in UpdateInput) error {
	var err error
	if in.Applications != nil || in.Versions != nil {
		refs := cur.apps
		if in.Applications != nil {
			refs = *in.Applications
		}
		var old map[string]string
		_ = json.Unmarshal(cur.versions, &old)
		if in.Versions != nil {
			old = *in.Versions
		}
		ids, vers, err := resolveApps(ctx, tx, refs, old)
		if err != nil {
			return err
		}
		cur.apps = ids
		cur.versions, _ = json.Marshal(vers)
	}
	if in.WindowFrom != nil {
		if cur.from, err = parseDay("window_from", *in.WindowFrom); err != nil {
			return err
		}
	}
	if in.WindowTo != nil {
		if cur.to, err = parseDay("window_to", *in.WindowTo); err != nil {
			return err
		}
	}
	return checkWindow(cur.from, cur.to)
}

// applyProjectOutcomeReport cambia progetto, esito, data di conclusione e link del rapporto.
func (s *Service) applyProjectOutcomeReport(ctx context.Context, tx pgx.Tx, actor engine.Actor, cur *testState, in UpdateInput) error {
	var err error
	if in.Project != nil {
		cur.project = nil
		if p := strings.TrimSpace(*in.Project); p != "" {
			pe, err := s.eng.Get(ctx, tx, actor, p)
			if err != nil || pe.TypeKey != ProjType {
				return engine.NotFound("project", "", "il progetto %q non esiste", p)
			}
			cur.project = &pe.ID
		}
	}
	if in.Outcome != nil {
		o := strings.TrimSpace(*in.Outcome)
		if o != "" && !slices.Contains(outcomes, o) {
			return engine.InvalidCode("validation.sectest.outcome", "outcome", "l'esito è superato, superato_con_rilievi o non_superato")
		}
		cur.outcome = sqlval.OptionalString(o)
	}
	if in.ConcludedAt != nil {
		if cur.concluded, err = s.concludedAt(*in.ConcludedAt); err != nil {
			return err
		}
	}
	if in.ReportURL != nil {
		u := strings.TrimSpace(*in.ReportURL)
		if u != "" {
			if err := checkURL(u); err != nil {
				return err
			}
		}
		cur.report = sqlval.OptionalString(u)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Letture
