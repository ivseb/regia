package testmgmt

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Un ciclo è un test set di origine «native» delle tabelle generiche (0120, 0126): ha
// applicazione, versione (colonna release), ambiente e numero di change, come i test set letti
// da ALM. I test set di origine «import» (migrazione da ALM) si vedono come cicli chiusi: gli esiti restano quelli di
// origine, ma si può dire di che tipo sono e che cosa si consegna, per farli firmare dal business.

// Stati del ciclo.
const (
	CycleOpen   = "open"
	CycleClosed = "closed"
	maxItems    = 2000

	originImport = "import"
)

// Counts sono i casi pianificati del ciclo per stato attuale.
type Counts struct {
	Planned      int `json:"planned"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	Blocked      int `json:"blocked"`
	NotCompleted int `json:"not_completed"`
	NoRun        int `json:"no_run"`
	NA           int `json:"na"`
}

// CycleBrief è un ciclo in un elenco.
type CycleBrief struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Origin       string  `json:"origin"`
	Status       string  `json:"status"`
	Application  *Ref    `json:"application"`
	Version      string  `json:"version"`
	Environment  string  `json:"environment"`
	ChangeNumber string  `json:"change_number"`
	StartsOn     *string `json:"starts_on"`
	EndsOn       *string `json:"ends_on"`
	Counts       Counts  `json:"counts"`
	Mine         int     `json:"mine"` // casi assegnati all'attore e non ancora eseguiti
	// Tipo del ciclo (sistema, accettazione…): nullo per i cicli importati e per quelli di prima.
	Kind    *string `json:"kind"`
	Project *Ref    `json:"project"`
	// AcceptanceStatus: none, requested, signed, rejected (solo i cicli di accettazione lo usano).
	AcceptanceStatus string `json:"acceptance_status"`
}

// CycleFilter filtra l'elenco dei cicli.
type CycleFilter struct {
	Application string
	Status      string // open, closed, "" = tutti
	Mine        bool
	Q           string
	Kind        string // tipo del ciclo; «none» = senza tipo
	Project     string // chiave o id del progetto
}

// briefOf compone la scheda del ciclo dalla riga della query.
func briefOf(r testsql.ListCyclesRow) CycleBrief {
	c := CycleBrief{ID: r.ID, Name: r.Name, Origin: r.Origin, Status: r.Status, Version: r.Release, Environment: r.Environment,
		ChangeNumber: r.ChangeNumber, Kind: r.CycleKind, AcceptanceStatus: r.AcceptanceStatus, StartsOn: day(r.StartsOn), EndsOn: day(r.EndsOn),
		Counts: Counts{Planned: int(r.Planned), Passed: int(r.Passed), Failed: int(r.Failed), Blocked: int(r.Blocked),
			NotCompleted: int(r.NotCompleted), NoRun: int(r.NoRun), NA: int(r.Na)}, Mine: int(r.Mine)}
	if r.ProjectID != nil && r.ProjectKey != nil {
		c.Project = &Ref{ID: *r.ProjectID, Key: *r.ProjectKey, Title: sqlval.Deref(r.ProjectTitle)}
	}
	if r.AppID != nil {
		c.Application = &Ref{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Title: sqlval.Deref(r.AppTitle)}
	}
	if c.Origin == originImport {
		c.Status = CycleClosed
	}
	return c
}

func day(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

// Cycles elenca i cicli nativi e importati, dai più recenti.
func (s *Service) Cycles(ctx context.Context, tx pgx.Tx, actor engine.Actor, f CycleFilter) ([]CycleBrief, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := testsql.New(tx).ListCycles(ctx, testsql.ListCyclesParams{MemberID: sqlval.OptionalString(actor.MemberID), Application: f.Application,
		Status: f.Status, Kind: f.Kind, Project: f.Project, Q: strings.TrimSpace(f.Q), Mine: f.Mine})
	if err != nil {
		return nil, err
	}
	out := make([]CycleBrief, len(rows))
	for i, r := range rows {
		out[i] = briefOf(r)
	}
	return out, nil
}

// CycleItem è un caso pianificato nel ciclo.
type CycleItem struct {
	CaseState      string  `json:"case_state,omitempty"`
	Revision       int     `json:"revision,omitempty"`
	TestedRevision int     `json:"tested_revision,omitempty"`
	Variant        string  `json:"variant"`
	ID             string  `json:"id"`
	CaseID         *string `json:"case_id"`
	CaseKey        string  `json:"case_key"`
	CaseTitle      string  `json:"case_title"`
	Kind           string  `json:"kind"`
	Steps          int     `json:"steps"`
	Status         string  `json:"status"`
	AssigneeID     *string `json:"assignee_id"`
	Assignee       string  `json:"assignee"`
	LastRunAt      *string `json:"last_run_at"`
	OpenRunID      *string `json:"open_run_id"` // esecuzione in corso
	LastRunID      *string `json:"last_run_id"`
	Defects        int     `json:"defects"`
	FolderPath     string  `json:"folder_path"`
	CaseVisible    bool    `json:"-"`
}

// DefectBrief è un difetto del ciclo.
type DefectBrief struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Summary  string  `json:"summary"`
	Status   string  `json:"status"`
	Open     bool    `json:"open"`
	Severity string  `json:"severity"`
	URL      string  `json:"url"`
	Element  *string `json:"element_key"`
}

// CycleView è il dettaglio del ciclo.
type CycleView struct {
	CycleBrief
	Description string        `json:"description"`
	Items       []CycleItem   `json:"items"`
	Defects     []DefectBrief `json:"defects"`
	Can         struct {
		Edit    bool `json:"edit"`
		Execute bool `json:"execute"`
		// Classify: di un ciclo importato si possono indicare tipo, criteri e consegna (il resto viene dallo strumento).
		Classify bool `json:"classify"`
	} `json:"can"`
	// AccessFrom: chi concede i ruoli dei test (gli amministratori, come per il riquadro di sola
	// lettura degli sprint), per chi apre il ciclo senza poterlo eseguire o modificare. Vuoto altrimenti.
	AccessFrom []string `json:"access_from"`
	// ChangeKnown: esiste un change con quel numero (o alias). Un refuso stacca i test dalla
	// certificazione e dal gate: l'interfaccia lo avvisa. Assente senza numero.
	ChangeKnown *bool `json:"change_known,omitempty"`
	// Exit: criteri di uscita con l'esito riga per riga (cicli nativi e importati con un tipo). ExitCriteria: quelli del ciclo (nulli = predefiniti del tipo).
	Exit         *ExitResult     `json:"exit,omitempty"`
	ExitCriteria *ExitCriteria   `json:"exit_criteria,omitempty"`
	Acceptance   *AcceptanceView `json:"acceptance,omitempty"`
	// SuggestedProject: l'unico progetto con un work package su questa applicazione, se il ciclo non ne ha uno.
	SuggestedProject *Ref `json:"suggested_project,omitempty"`
}

// changeKnown dice se il numero è quello di un change noto (dalla pipeline o messo a mano).
func changeKnown(ctx context.Context, tx pgx.Tx, number string) (*bool, error) {
	if number == "" {
		return nil, nil
	}
	ok, err := testsql.New(tx).ChangeKnown(ctx, number)
	if err != nil {
		return nil, err
	}
	return &ok, nil
}

func (s *Service) cycleRow(ctx context.Context, tx pgx.Tx, id string) (*CycleView, error) {
	rows, err := testsql.New(tx).ListCycles(ctx, testsql.ListCyclesParams{CycleID: id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.NotFound("cycle", "", "ciclo inesistente")
	}
	return &CycleView{CycleBrief: briefOf(rows[0]), Description: rows[0].Description}, nil
}

// Cycle restituisce il ciclo con i casi pianificati e i difetti.
func (s *Service) Cycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*CycleView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.ChangeKnown, err = changeKnown(ctx, tx, v.ChangeNumber); err != nil {
		return nil, err
	}
	v.Items, v.Defects = []CycleItem{}, []DefectBrief{}
	q := testsql.New(tx)
	rows, err := q.ListCycleItems(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	if v.Items, err = s.visibleCycleItems(ctx, tx, actor, rows); err != nil {
		return nil, err
	}
	drows, err := q.ListCycleDefects(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	for _, d := range drows {
		v.Defects = append(v.Defects, DefectBrief{ID: d.ID, Key: d.Key, Summary: d.Summary, Status: d.Status, Open: d.Open, Severity: d.Severity, URL: d.Url, Element: d.ElementKey})
	}
	native := v.Origin == "native"
	if native || v.Kind != nil {
		if err := s.fillAcceptance(ctx, tx, actor, v); err != nil {
			return nil, err
		}
	}
	v.Can.Edit = native && actor.Has(PermWrite)
	v.Can.Classify = !native && actor.Has(PermWrite)
	v.Can.Execute = native && v.Status == CycleOpen && actor.Has(PermExecute)
	v.AccessFrom = []string{}
	if native && (!actor.Has(PermWrite) || !actor.Has(PermExecute)) {
		if v.AccessFrom, err = grantersOf(ctx, tx, actor); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// withFolder è un caso pianificato con la cartella e la visibilità decisa dalla query.
type withFolder struct {
	it     CycleItem
	folder *string
	vis    bool
}

// visibleCycleItems tiene i casi che l'attore può leggere e completa il percorso della cartella.
func (s *Service) visibleCycleItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, rows []testsql.ListCycleItemsRow) ([]CycleItem, error) {
	all := make([]withFolder, len(rows))
	for i, r := range rows {
		all[i] = withFolder{it: CycleItem{ID: r.ID, CaseID: r.CaseID, CaseKey: r.CaseKey, CaseTitle: r.CaseTitle, Kind: r.Kind, Steps: int(r.Steps),
			Status: r.Status, AssigneeID: r.AssigneeID, Assignee: r.Assignee, OpenRunID: r.OpenRunID, LastRunID: r.LastRunID, Defects: int(r.Defects),
			Variant: r.Variant, CaseState: r.CaseState, Revision: int(r.Revision), TestedRevision: int(r.TestedRevision)}, folder: r.FolderID, vis: !r.Limited}
		if r.LastRunAt != nil {
			x := r.LastRunAt.Format(time.RFC3339)
			all[i].it.LastRunAt = &x
		}
	}
	items := []CycleItem{}
	paths := map[string]string{}
	for _, w := range all {
		if !w.vis && w.it.CaseID != nil {
			ok, err := s.eng.CanRead(ctx, tx, actor, *w.it.CaseID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		if w.folder != nil {
			p, ok := paths[*w.folder]
			if !ok {
				var err error
				if p, err = folderPath(ctx, tx, *w.folder); err != nil {
					return nil, err
				}
				paths[*w.folder] = p
			}
			w.it.FolderPath = p
		}
		items = append(items, w.it)
	}
	return items, nil
}

// grantersOf: chi può concedere i ruoli dei test (amministratori dell'organizzazione attivi,
// escluso chi chiede), al massimo tre, per dire a chi chiedere il ruolo.
func grantersOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]string, error) {
	out, err := testsql.New(tx).Granters(ctx, sqlval.OptionalString(actor.MemberID))
	if out == nil {
		out = []string{}
	}
	return out, err
}

// CycleInput crea o modifica un ciclo.
type CycleInput struct {
	Name         *string `json:"name"`
	Application  *string `json:"application"`
	Version      *string `json:"version"`
	Environment  *string `json:"environment"`
	ChangeNumber *string `json:"change_number"`
	StartsOn     *string `json:"starts_on"`
	EndsOn       *string `json:"ends_on"`
	Description  *string `json:"description"`
	Status       *string `json:"status"`
	// Kind: tipo del ciclo («» lo toglie). Project: chiave o id del progetto («» lo toglie).
	Kind    *string `json:"kind"`
	Project *string `json:"project"`
	// ExitCriteria: criteri di uscita del ciclo; i campi assenti seguono i predefiniti del tipo.
	ExitCriteria *ExitCriteria `json:"exit_criteria"`
}

func parseDay(field string, s *string) (*time.Time, bool, error) {
	if s == nil {
		return nil, false, nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, true, nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return nil, true, engine.DateInvalid(field, "data non valida (AAAA-MM-GG)")
	}
	return &t, true, nil
}

func trimMax(field string, s *string, max int) (string, error) {
	v := strings.TrimSpace(*s)
	if len(v) > max {
		return "", engine.TooLong(field, max, "testo troppo lungo")
	}
	return v, nil
}

// CreateCycle crea un ciclo (testing.write).
func (s *Service) CreateCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CycleInput) (*CycleView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, engine.Required("name", "il nome del ciclo è obbligatorio")
	}
	q := testsql.New(tx)
	id, err := q.InsertCycle(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return nil, err
	}
	if err := q.SetCycleKeys(ctx, id); err != nil {
		return nil, err
	}
	if err := s.applyCycle(ctx, tx, actor, id, in); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.cycle.create", EntityType: "test_cycle", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Name string `json:"name"`
	}{strings.TrimSpace(*in.Name)}); err != nil {
		return nil, err
	}
	return s.Cycle(ctx, tx, actor, id)
}

// fromTool dice se la modifica tocca ciò che in un ciclo importato viene dallo strumento di origine.
func (in CycleInput) fromTool() bool {
	return in.Name != nil || in.Environment != nil || in.StartsOn != nil || in.EndsOn != nil || in.Description != nil || in.Status != nil
}

// UpdateCycle modifica un ciclo; «status» lo apre o lo chiude. Di un ciclo importato si cambiano solo tipo, criteri di
// uscita e consegna (progetto, applicazione, versione, change).
func (s *Service) UpdateCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) (*CycleView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.Origin == originImport && in.fromTool() {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo è importato: nome, date ed esiti restano quelli dello strumento di origine")
	}
	// Il perimetro di una firma resta immutabile anche durante l'approvazione.
	q := testsql.New(tx)
	scope, err := q.CycleScope(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	if err := s.applyCycle(ctx, tx, actor, v.ID, in); err != nil {
		return nil, err
	}
	if scope.Locked {
		same, err := q.CycleScopeUnchanged(ctx, testsql.CycleScopeUnchangedParams{ID: v.ID, Application: scope.Application, Release: scope.Release,
			Environment: scope.Environment, ChangeNumber: scope.ChangeNumber})
		if err != nil {
			return nil, err
		}
		if !same {
			return nil, engine.InvalidCode("validation.testing.signed_scope", "version", "L’applicazione, la versione, l’ambiente e il change sono vincolati all’accettazione. Crea un nuovo ciclo per un’altra consegna.")
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.update", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Cycle(ctx, tx, actor, v.ID)
}

// applyCycleTexts salva nome, versione, ambiente e descrizione, solo quelli indicati.
func applyCycleTexts(ctx context.Context, q *testsql.Queries, id string, in CycleInput) error {
	setters := map[string]func(string) error{
		"name":    func(v string) error { return q.SetCycleName(ctx, testsql.SetCycleNameParams{ID: id, Name: v}) },
		"release": func(v string) error { return q.SetCycleRelease(ctx, testsql.SetCycleReleaseParams{ID: id, Release: v}) },
		"environment": func(v string) error {
			return q.SetCycleEnvironment(ctx, testsql.SetCycleEnvironmentParams{ID: id, Environment: v})
		},
		"description": func(v string) error {
			return q.SetCycleDescription(ctx, testsql.SetCycleDescriptionParams{ID: id, Description: v})
		},
	}
	for _, f := range []struct {
		field, col string
		v          *string
		max        int
	}{{"name", "name", in.Name, 300}, {"version", "release", in.Version, 200}, {"environment", "environment", in.Environment, 120}, {"description", "description", in.Description, 20000}} {
		if f.v == nil {
			continue
		}
		v, err := trimMax(f.field, f.v, f.max)
		if err != nil {
			return err
		}
		if f.field == "name" && v == "" {
			return engine.Required("name", "il nome del ciclo è obbligatorio")
		}
		if err := setters[f.col](v); err != nil {
			return err
		}
	}
	return nil
}

// applyCycleChange salva il numero di change in maiuscolo e lo propaga ai difetti del ciclo.
func applyCycleChange(ctx context.Context, q *testsql.Queries, id string, in CycleInput) error {
	if in.ChangeNumber != nil {
		n, err := trimMax("change_number", in.ChangeNumber, 120)
		if err != nil {
			return err
		}
		n = strings.ToUpper(n)
		if err := q.SetCycleChangeNumber(ctx, testsql.SetCycleChangeNumberParams{ID: id, ChangeNumber: n}); err != nil {
			return err
		}
		// I difetti del ciclo seguono il numero di change.
		if err := q.SyncDefectChangeNumbers(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) applyCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) error {
	q := testsql.New(tx)
	if err := applyCycleTexts(ctx, q, id, in); err != nil {
		return err
	}
	if err := applyCycleChange(ctx, q, id, in); err != nil {
		return err
	}
	if in.Application != nil {
		var app *string
		if strings.TrimSpace(*in.Application) != "" {
			a, err := s.appOf(ctx, tx, actor, *in.Application)
			if err != nil {
				return err
			}
			app = &a.ID
		}
		if err := q.SetCycleApplication(ctx, testsql.SetCycleApplicationParams{ID: id, ApplicationID: app}); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		field, col string
		v          *string
	}{{"starts_on", "starts_on", in.StartsOn}, {"ends_on", "ends_on", in.EndsOn}} {
		t, ok, err := parseDay(f.field, f.v)
		if err != nil {
			return err
		}
		if ok {
			if f.col == "starts_on" {
				err = q.SetCycleStartsOn(ctx, testsql.SetCycleStartsOnParams{ID: id, Day: t})
			} else {
				err = q.SetCycleEndsOn(ctx, testsql.SetCycleEndsOnParams{ID: id, Day: t})
			}
			if err != nil {
				return err
			}
		}
	}
	if err := s.applyKindProject(ctx, tx, actor, id, in); err != nil {
		return err
	}
	bad, err := q.CycleDatesInverted(ctx, id)
	if err != nil {
		return err
	}
	if bad {
		return engine.DateInvalid("ends_on", "la fine viene prima dell'inizio")
	}
	if in.Status != nil {
		if *in.Status != CycleOpen && *in.Status != CycleClosed {
			return engine.InvalidCode("validation.testing.cycle_status", "status", "stato del ciclo non valido")
		}
		if err := q.SetCycleStatus(ctx, testsql.SetCycleStatusParams{ID: id, Status: *in.Status}); err != nil {
			return err
		}
	}
	return nil
}
