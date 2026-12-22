package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Step è un passo del caso di test.
type Step struct {
	Action   string `json:"action"`
	Expected string `json:"expected"`
	Data     string `json:"data"`
}

// cleanSteps toglie i passi vuoti e controlla i limiti.
func cleanSteps(in []Step) ([]Step, error) {
	out := []Step{}
	for _, st := range in {
		st.Action, st.Expected, st.Data = strings.TrimSpace(st.Action), strings.TrimSpace(st.Expected), strings.TrimSpace(st.Data)
		if st.Action == "" && st.Expected == "" && st.Data == "" {
			continue
		}
		if st.Action == "" {
			return nil, engine.InvalidCode("validation.testing.step_action", "steps", "ogni passo ha un'azione")
		}
		for _, v := range []string{st.Action, st.Expected, st.Data} {
			if len(v) > maxStepText {
				return nil, engine.TooLong("steps", maxStepText, "testo del passo troppo lungo")
			}
		}
		out = append(out, st)
	}
	if len(out) > maxSteps {
		return nil, engine.InvalidCode("validation.testing.too_many_steps", "steps", "al massimo 200 passi")
	}
	return out, nil
}

// CaseBrief è un caso in un elenco.
type CaseBrief struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	State         string  `json:"state"`
	StateCategory string  `json:"state_category"`
	Kind          string  `json:"kind"`
	FolderID      *string `json:"folder_id"`
	Steps         int     `json:"steps"`
	Application   *Ref    `json:"application"`
	Covers        int     `json:"covers"`
	LastOutcome   *string `json:"last_outcome"`
	LastRunAt     *string `json:"last_run_at"`
}

// CaseView è il dettaglio del caso.
type CaseView struct {
	CaseBrief
	SpaceKey      string  `json:"space_key"`
	Folder        *Folder `json:"folder"`
	FolderPath    string  `json:"folder_path"`
	AutomationKey string  `json:"automation_key"`
	Preconditions string  `json:"preconditions"`
	StepList      []Step  `json:"step_list"`
	StepsVersion  int     `json:"steps_version"`
	Imported      bool    `json:"imported"`
	Links         []Link  `json:"links"` // allegati rimasti in ALM
	Verifies      []Cover `json:"verifies"`
	// Assignee: il responsabile del caso (chi lo scrive e lo tiene aggiornato).
	Assignee *CasePerson `json:"assignee"`
	Can      struct {
		Edit bool `json:"edit"`
	} `json:"can"`
}

// CasePerson è una persona citata nel caso.
type CasePerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Cover è un elemento verificato da un caso (o un caso che verifica un elemento).
type Cover struct {
	ID            string `json:"id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	TypeName      string `json:"type_name"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
}

func (s *Service) caseElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != CaseType {
		return nil, engine.NotFound("ref", "", "caso di test %q inesistente", ref)
	}
	return el, nil
}

// appOf risolve un'applicazione del catalogo per chiave, id o codice (ORD).
func (s *Service) appOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	ref = strings.TrimSpace(ref)
	if id, err := testsql.New(tx).FindApplicationByCode(ctx, ref); err == nil {
		ref = id
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil || el.TypeKey != AppType {
		return nil, engine.InvalidCode("validation.testing.application", "application", "applicazione %q inesistente", ref)
	}
	return el, nil
}

// Case restituisce il dettaglio del caso.
// personRef è il valore per la storia: senza persona nil, non un puntatore vuoto.
func personRef(p *CasePerson) any {
	if p == nil {
		return nil
	}
	return p
}

// casePerson legge il nome di un membro; nil se l'id è vuoto o non c'è più.
func casePerson(ctx context.Context, tx pgx.Tx, id string) (*CasePerson, error) {
	if id == "" {
		return nil, nil
	}
	p := &CasePerson{ID: id}
	name, err := testsql.New(tx).MemberName(ctx, id)
	p.Name = name
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Case dà il caso di test con i passi, la copertura (cosa verifica) e l'origine. Serve poter leggere i test;
// ErrNotFound se il caso non esiste o non è visibile.
func (s *Service) Case(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*CaseView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.caseElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	v := &CaseView{CaseBrief: CaseBrief{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory},
		SpaceKey: el.SpaceKey, Verifies: []Cover{}, StepList: []Step{}}
	q := testsql.New(tx)
	var raw, links []byte
	var source string
	var appID, appKey, appTitle *string
	ext, err := q.GetCaseExt(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Caso creato dall'interfaccia generica («Nuovo elemento»): l'estensione nasce vuota.
		if err := q.InsertEmptyCaseExt(ctx, el.ID); err != nil {
			return nil, err
		}
		v.Kind, v.StepsVersion, raw, links = KindManual, 1, []byte("[]"), []byte("[]")
	} else if err != nil {
		return nil, err
	} else {
		v.Kind, v.FolderID, v.AutomationKey, v.Preconditions, v.StepsVersion = ext.Kind, ext.FolderID, ext.AutomationKey, ext.Preconditions, int(ext.StepsVersion)
		raw, links, source, appID, appKey, appTitle = ext.Steps, ext.Links, ext.SourceKey, ext.AppID, ext.AppKey, ext.AppTitle
	}
	v.Imported = source != ""
	v.Links = []Link{}
	_ = json.Unmarshal(links, &v.Links)
	if err := json.Unmarshal(raw, &v.StepList); err != nil {
		return nil, err
	}
	v.Steps = len(v.StepList)
	if appID != nil {
		v.Application = &Ref{ID: *appID, Key: sqlval.Deref(appKey), Title: sqlval.Deref(appTitle)}
	}
	if v.Assignee, err = casePerson(ctx, tx, sqlval.Deref(el.AssigneeID)); err != nil {
		return nil, err
	}
	if v.FolderID != nil {
		if row, err := q.GetFolder(ctx, *v.FolderID); err == nil {
			f := Folder{ID: row.ID, ParentID: row.ParentID, Name: row.Name, Position: int(row.Position)}
			v.Folder = &f
			v.FolderPath, err = folderPath(ctx, tx, f.ID)
			if err != nil {
				return nil, err
			}
		}
	}
	if v.Verifies, err = s.verifies(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	v.Covers = len(v.Verifies)
	last, err := lastOutcomes(ctx, tx, []string{el.ID})
	if err != nil {
		return nil, err
	}
	if o, ok := last[el.ID]; ok {
		v.LastOutcome, v.LastRunAt = &o.status, o.at
	}
	if actor.Has(PermWrite) {
		r, err := s.eng.Rights(ctx, tx, actor, el.SpaceID)
		if err != nil {
			return nil, err
		}
		v.Can.Edit = r.Write // anche i casi migrati da ALM: dopo la migrazione si curano in Regia
	}
	return v, nil
}

// folderPath è il percorso «A / B / C» della cartella.
func folderPath(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return testsql.New(tx).FolderPath(ctx, id)
}

// verifies: gli elementi che il caso verifica e che l'attore legge.
func (s *Service) verifies(ctx context.Context, tx pgx.Tx, actor engine.Actor, caseID string) ([]Cover, error) {
	rows, err := testsql.New(tx).ListVerifies(ctx, testsql.ListVerifiesParams{Relation: RelVerifies, CaseID: caseID})
	if err != nil {
		return nil, err
	}
	all := make([]Cover, len(rows))
	for i, r := range rows {
		all[i] = Cover{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Type: r.Key, TypeName: r.Name, State: r.State, StateCategory: r.StateCategory}
	}
	return s.readableCovers(ctx, tx, actor, all)
}

func (s *Service) readableCovers(ctx context.Context, tx pgx.Tx, actor engine.Actor, all []Cover) ([]Cover, error) {
	out := []Cover{}
	for _, c := range all {
		ok, err := s.eng.CanRead(ctx, tx, actor, c.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// CaseInput crea un caso di test.
type CaseInput struct {
	Space         string   `json:"space"`
	FolderID      string   `json:"folder_id"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Kind          string   `json:"kind"`
	Application   string   `json:"application"`
	AutomationKey string   `json:"automation_key"`
	Preconditions string   `json:"preconditions"`
	Steps         []Step   `json:"steps"`
	Verifies      []string `json:"verifies"` // chiavi degli elementi verificati
}

func checkKind(k string) (string, error) {
	switch k {
	case "":
		return KindManual, nil
	case KindManual, KindAutomated:
		return k, nil
	}
	return "", engine.InvalidCode("validation.testing.kind", "kind", "tipo di caso non valido")
}

func automationErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && strings.Contains(pe.ConstraintName, "automation") {
		return engine.InvalidCode("validation.testing.automation_exists", "automation_key", "c'è già un caso con questo identificativo per l'applicazione")
	}
	return err
}

// caseTargets risolve cartella e applicazione indicate per un caso nuovo (nil = nessuna).
func (s *Service) caseTargets(ctx context.Context, tx pgx.Tx, actor engine.Actor, sp SpaceInfo, in CaseInput) (folder, appID *string, err error) {
	if in.FolderID != "" {
		fsp, err := folderSpace(ctx, tx, in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		if fsp != sp.ID {
			return nil, nil, engine.InvalidCode("validation.testing.folder_parent", "folder_id", "la cartella è di un altro spazio")
		}
		folder = &in.FolderID
	}
	if strings.TrimSpace(in.Application) != "" {
		app, err := s.appOf(ctx, tx, actor, in.Application)
		if err != nil {
			return nil, nil, err
		}
		appID = &app.ID
	}
	return folder, appID, nil
}

// CreateCase crea un caso di test nello spazio (testing.write e scrittura sullo spazio).
func (s *Service) CreateCase(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CaseInput) (*CaseView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, in.Space)
	if err != nil {
		return nil, err
	}
	if !sp.Write {
		return nil, engine.ErrForbidden
	}
	kind, err := checkKind(in.Kind)
	if err != nil {
		return nil, err
	}
	steps, err := cleanSteps(in.Steps)
	if err != nil {
		return nil, err
	}
	pre := strings.TrimSpace(in.Preconditions)
	if len(pre) > maxPrecond {
		return nil, engine.TooLong("preconditions", maxPrecond, "precondizioni troppo lunghe")
	}
	auto := strings.TrimSpace(in.AutomationKey)
	if len(auto) > 500 {
		return nil, engine.TooLong("automation_key", 500, "identificativo troppo lungo")
	}
	folder, appID, err := s.caseTargets(ctx, tx, actor, sp, in)
	if err != nil {
		return nil, err
	}
	if err := ensureCaseType(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: sp.Key, TypeKey: CaseType, Title: in.Title, BodyText: in.Description, DeferStart: true})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(steps)
	if err != nil {
		return nil, err
	}
	if err := testsql.New(tx).InsertCaseExt(ctx, testsql.InsertCaseExtParams{ID: el.ID, FolderID: folder, ApplicationID: appID, Kind: kind,
		AutomationKey: auto, Preconditions: pre, Steps: raw}); err != nil {
		return nil, automationErr(err)
	}
	if err := saveVersion(ctx, tx, el.ID, 1, pre, raw, actor.MemberID); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	for _, ref := range in.Verifies {
		if _, err := s.Link(ctx, tx, actor, el.ID, ref); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.case.create", EntityType: CaseType, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Space string `json:"space"`
		Steps int    `json:"steps"`
	}{sp.Key, len(steps)}); err != nil {
		return nil, err
	}
	return s.Case(ctx, tx, actor, el.ID)
}

func saveVersion(ctx context.Context, tx pgx.Tx, caseID string, version int, pre string, steps []byte, member string) error {
	return testsql.New(tx).InsertCaseVersion(ctx, testsql.InsertCaseVersionParams{CaseID: caseID, Version: int32(version), Preconditions: pre, Steps: steps,
		CreatedBy: sqlval.OptionalString(member)})
}

// CaseUpdate sono i campi del caso propri della gestione dei test (titolo, descrizione e fase
// si cambiano come per ogni elemento).
type CaseUpdate struct {
	FolderID      *string `json:"folder_id"` // "" = nessuna cartella
	Kind          *string `json:"kind"`
	Application   *string `json:"application"` // "" = nessuna
	AutomationKey *string `json:"automation_key"`
	Preconditions *string `json:"preconditions"`
	Steps         *[]Step `json:"steps"`
	Assignee      *string `json:"assignee"` // "" = nessuno
	// StepsVersion: la versione su cui si è lavorato; se nel frattempo è cambiata, conflitto.
	StepsVersion int `json:"steps_version"`
}

// CaseVersion è una versione dei passi.
type CaseVersion struct {
	Version       int       `json:"version"`
	Preconditions string    `json:"preconditions"`
	Steps         []Step    `json:"steps"`
	CreatedBy     string    `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
}

// Versions elenca le versioni dei passi, dalla più recente.
func (s *Service) Versions(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]CaseVersion, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.caseElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := testsql.New(tx).ListCaseVersions(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := make([]CaseVersion, len(rows))
	for i, r := range rows {
		out[i] = CaseVersion{Version: int(r.Version), Preconditions: r.Preconditions, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, Steps: []Step{}}
		if err := json.Unmarshal(r.Steps, &out[i].Steps); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Link collega il caso a un elemento che verifica (relazione «verifies»).
func (s *Service) Link(ctx context.Context, tx pgx.Tx, actor engine.Actor, caseRef, targetRef string) (*Cover, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	c, err := s.caseElement(ctx, tx, actor, caseRef)
	if err != nil {
		return nil, err
	}
	t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(targetRef))
	if err != nil {
		return nil, engine.NotFound("target", "", "elemento %q inesistente", targetRef)
	}
	if t.TypeKey == CaseType || t.ID == c.ID {
		return nil, engine.InvalidCode("validation.testing.cover_target", "target", "un caso verifica una story, un'epic, un bug o un requisito, non un altro caso")
	}
	if err := testsql.New(tx).LinkCaseToTarget(ctx, testsql.LinkCaseToTargetParams{Relation: RelVerifies, SourceID: c.ID, TargetID: t.ID,
		MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.case.link", EntityType: CaseType, EntityID: c.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, targetPayload{Target: t.Key}); err != nil {
		return nil, err
	}
	return &Cover{ID: t.ID, Key: t.Key, Title: t.Title, Type: t.TypeKey, TypeName: t.TypeName, State: t.State, StateCategory: t.StateCategory}, nil
}

// Unlink toglie il collegamento.
func (s *Service) Unlink(ctx context.Context, tx pgx.Tx, actor engine.Actor, caseRef, targetRef string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	c, err := s.caseElement(ctx, tx, actor, caseRef)
	if err != nil {
		return err
	}
	t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(targetRef))
	if err != nil {
		return engine.NotFound("target", "", "elemento %q inesistente", targetRef)
	}
	if err := testsql.New(tx).DeleteVerifiesRelation(ctx, testsql.DeleteVerifiesRelationParams{Relation: RelVerifies, SourceID: c.ID, TargetID: t.ID}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.case.unlink", EntityType: CaseType, EntityID: c.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, targetPayload{Target: t.Key})
}

// targetPayload è il dettaglio del registro quando un caso si collega a un elemento o se ne stacca.
type targetPayload struct {
	Target string `json:"target"`
}
