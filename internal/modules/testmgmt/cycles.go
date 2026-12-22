package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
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
// da ALM. I test set di origine «import» (migrazione da ALM) si vedono come cicli chiusi.

// Stati del ciclo.
const (
	CycleOpen   = "open"
	CycleClosed = "closed"
	maxItems    = 2000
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
	if c.Origin == "import" {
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
	} `json:"can"`
	// AccessFrom: chi concede i ruoli dei test (gli amministratori, come per il riquadro di sola
	// lettura degli sprint), per chi apre il ciclo senza poterlo eseguire o modificare. Vuoto altrimenti.
	AccessFrom []string `json:"access_from"`
	// ChangeKnown: esiste un change con quel numero (o alias). Un refuso stacca i test dalla
	// certificazione e dal gate: l'interfaccia lo avvisa. Assente senza numero.
	ChangeKnown *bool `json:"change_known,omitempty"`
	// Exit: criteri di uscita con l'esito riga per riga (solo cicli nativi). ExitCriteria: quelli del ciclo (nulli = predefiniti del tipo).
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
	if native {
		if err := s.fillAcceptance(ctx, tx, actor, v); err != nil {
			return nil, err
		}
	}
	v.Can.Edit = native && actor.Has(PermWrite)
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

// UpdateCycle modifica un ciclo nativo; «status» lo apre o lo chiude.
func (s *Service) UpdateCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) (*CycleView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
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

// AddItemsResult dice quanti casi sono entrati nel ciclo e quanti si sono saltati.
type AddItemsResult struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

// PlanInput aggiunge casi al ciclo: per chiave, o tutti quelli di una cartella.
type PlanInput struct {
	FromCycle string   `json:"from_cycle"`
	Variants  []string `json:"variants"`
	Cases     []string `json:"cases"`
	Folder    string   `json:"folder"`
	Deep      bool     `json:"deep"`
	Assignee  string   `json:"assignee"`
}

// planCaseIDs raccoglie i casi da pianificare: quelli indicati e quelli della cartella che l'attore può leggere.
func (s *Service) planCaseIDs(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PlanInput) ([]string, error) {
	q := testsql.New(tx)
	ids := []string{}
	for _, ref := range in.Cases {
		c, err := s.caseElement(ctx, tx, actor, ref)
		if err != nil {
			return nil, err
		}
		if c.StateCategory == "cancelled" {
			return nil, engine.InvalidCode("validation.testing.case_obsolete", "cases", "il caso %s è obsoleto", c.Key)
		}
		ids = append(ids, c.ID)
	}
	if in.Folder != "" {
		more, err := q.FolderCaseIDs(ctx, testsql.FolderCaseIDsParams{Folder: &in.Folder, Deep: &in.Deep})
		if err != nil {
			return nil, err
		}
		for _, id := range more {
			if ok, err := s.eng.CanRead(ctx, tx, actor, id); err != nil {
				return nil, err
			} else if ok {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

// planSelection dice quali casi e varianti entrano nel ciclo: quelli di un altro ciclo, oppure i casi scelti per ogni variante.
func (s *Service) planSelection(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, in PlanInput, ids, variants []string) (cases, configs []string, err error) {
	if in.FromCycle != "" {
		if len(in.Cases) > 0 || in.Folder != "" || len(in.Variants) > 0 || in.FromCycle == cycleID {
			return nil, nil, engine.InvalidCode("validation.testing.copy_plan", "from_cycle", "Scegli un ciclo di origine diverso, senza altri casi o varianti.")
		}
		source, err := s.Cycle(ctx, tx, actor, in.FromCycle)
		if err != nil {
			return nil, nil, err
		}
		for _, it := range source.Items {
			if it.CaseID != nil {
				cases = append(cases, *it.CaseID)
				configs = append(configs, it.Variant)
			}
		}
	} else {
		for _, id := range ids {
			for _, variant := range variants {
				cases = append(cases, id)
				configs = append(configs, variant)
			}
		}
	}
	return cases, configs, nil
}

// AddItems pianifica casi nel ciclo; quelli già presenti si saltano.
func (s *Service) AddItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, cycleID string, in PlanInput) (*AddItemsResult, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, cycleID)
	if err != nil {
		return nil, err
	}
	if v.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	q := testsql.New(tx)
	ids, err := s.planCaseIDs(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	var assignee *string
	if in.Assignee != "" {
		if err := checkMember(ctx, tx, in.Assignee); err != nil {
			return nil, err
		}
		assignee = &in.Assignee
	}
	variants, err := normalizeVariants(in.Variants)
	if err != nil {
		return nil, err
	}
	if len(ids)*len(variants) > maxItems {
		return nil, engine.InvalidCode("validation.testing.too_many_items", "cases", "al massimo 2000 casi per ciclo")
	}
	cases, configs, err := s.planSelection(ctx, tx, actor, v.ID, in, ids, variants)
	if err != nil {
		return nil, err
	}
	// Copiamo solo riferimenti a casi visibili e non obsoleti. I tentativi,
	// le decisioni e la firma restano nel ciclo da cui si è partiti.
	if err := q.LockCycleRow(ctx, v.ID); err != nil {
		return nil, err
	}
	n, err := q.PlanCycleItems(ctx, testsql.PlanCycleItemsParams{CycleID: v.ID, Cases: cases, AssigneeID: assignee, Variants: configs})
	if err != nil {
		return nil, err
	}
	added := int(n)
	total, err := q.CountCycleItems(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	if total > maxItems {
		return nil, engine.InvalidCode("validation.testing.too_many_items", "cases", "al massimo 2000 casi per ciclo")
	}
	if added > 0 {
		if err := s.decayAcceptance(ctx, tx, actor, v.ID, ""); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.cycle.plan", EntityType: "test_cycle", EntityID: v.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Added     int    `json:"added"`
		FromCycle string `json:"from_cycle"`
	}{added, in.FromCycle}); err != nil {
		return nil, err
	}
	return &AddItemsResult{Added: added, Skipped: len(cases) - added}, nil
}

func checkMember(ctx context.Context, tx pgx.Tx, id string) error {
	ok, err := testsql.New(tx).MemberExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.testing.member", "assignee", "persona inesistente")
	}
	return nil
}

// itemOf legge un caso pianificato con il suo ciclo.
func (s *Service) itemOf(ctx context.Context, tx pgx.Tx, itemID string) (cycleID, origin, status string, err error) {
	row, err := testsql.New(tx).ItemCycleInfo(ctx, itemID)
	cycleID, origin, status = row.ID, row.Origin, row.Status
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.NotFound("item", "", "caso pianificato inesistente")
	}
	return
}

// AssignItem cambia chi esegue un caso pianificato ("" = nessuno).
func (s *Service) AssignItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID, member string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	_, origin, _, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if origin != "native" {
		return engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	var m *string
	if member != "" {
		if err := checkMember(ctx, tx, member); err != nil {
			return err
		}
		m = &member
	}
	return testsql.New(tx).AssignItem(ctx, testsql.AssignItemParams{ID: itemID, AssigneeID: m})
}

// RemoveItem toglie un caso dal ciclo, se non ha esecuzioni.
func (s *Service) RemoveItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemID string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	cycleID, origin, _, err := s.itemOf(ctx, tx, itemID)
	if err != nil {
		return err
	}
	if origin != "native" {
		return engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	q := testsql.New(tx)
	runs, err := q.ItemHasRuns(ctx, itemID)
	if err != nil {
		return err
	}
	if runs {
		return engine.InvalidCode("validation.testing.item_has_runs", "item", "il caso ha già esecuzioni nel ciclo: segnalo come non applicabile invece di toglierlo")
	}
	if err := q.DeleteItem(ctx, itemID); err != nil {
		return err
	}
	if err := s.decayAcceptance(ctx, tx, actor, cycleID, ""); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.cycle.unplan", EntityType: "test_cycle", EntityID: cycleID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// applyKindProject imposta tipo, progetto e criteri di uscita. Con l'accettazione richiesta o firmata
// tipo e progetto non si cambiano: la firma riguarda quel ciclo di quel progetto.
func (s *Service) applyKindProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) error {
	if in.Kind == nil && in.Project == nil && in.ExitCriteria == nil {
		return nil
	}
	q := testsql.New(tx)
	scope, err := q.CycleKindScope(ctx, id)
	if err != nil {
		return err
	}
	kind, proj, locked := scope.CycleKind, scope.ProjectElementID, scope.Locked

	if in.Kind != nil {
		if err := setCycleKind(ctx, q, id, *in.Kind, kind, locked); err != nil {
			return err
		}
	}
	if in.Project != nil {
		if err := s.setCycleProject(ctx, tx, q, actor, id, *in.Project, proj, locked); err != nil {
			return err
		}
	}
	if in.ExitCriteria != nil {
		if err := in.ExitCriteria.validate(); err != nil {
			return err
		}
		raw, _ := json.Marshal(in.ExitCriteria)
		if string(raw) == "{}" {
			raw = nil
		}
		if err := q.SetCycleExitCriteria(ctx, testsql.SetCycleExitCriteriaParams{ID: id, Criteria: raw}); err != nil {
			return err
		}
	}
	return nil
}

// setCycleKind imposta il tipo del ciclo, che con l'accettazione già chiesta o firmata non cambia.
func setCycleKind(ctx context.Context, q *testsql.Queries, id, raw string, current *string, locked bool) error {
	k := strings.TrimSpace(raw)
	if k != "" && !validKind(k) {
		return engine.InvalidCode("validation.testing.cycle_kind", "kind", "tipo di ciclo non valido")
	}
	if locked && k != sqlval.Deref(current) {
		return engine.InvalidCode("validation.testing.acceptance_locked", "kind", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
	}
	return q.SetCycleKind(ctx, testsql.SetCycleKindParams{ID: id, Kind: sqlval.OptionalString(k)})
}

// setCycleProject imposta il progetto del ciclo («» lo toglie), che con l'accettazione già chiesta o firmata non cambia.
func (s *Service) setCycleProject(ctx context.Context, tx pgx.Tx, q *testsql.Queries, actor engine.Actor, id, raw string, current *string, locked bool) error {
	var pid *string
	if ref := strings.TrimSpace(raw); ref != "" {
		el, err := s.eng.Get(ctx, tx, actor, ref)
		if err != nil {
			return engine.NotFound("project", "", "progetto inesistente")
		}
		if el.TypeKey != "project" {
			return engine.InvalidCode("validation.testing.project_type", "project", "l'elemento indicato non è un progetto")
		}
		pid = &el.ID
		if locked && el.ID != sqlval.Deref(current) {
			return engine.InvalidCode("validation.testing.acceptance_locked", "project", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
		}
	} else if locked {
		return engine.InvalidCode("validation.testing.acceptance_locked", "project", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
	}
	return q.SetCycleProject(ctx, testsql.SetCycleProjectParams{ID: id, ProjectID: pid})
}
