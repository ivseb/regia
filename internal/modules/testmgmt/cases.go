package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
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
	var id string
	if err := tx.QueryRow(ctx, `select x.element_id from ext_application x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and upper(x.code) = upper($1) limit 1`, ref).Scan(&id); err == nil {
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
	err := tx.QueryRow(ctx, `select display_name from members where id = $1`, id).Scan(&p.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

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
	var raw []byte
	var appID, appKey, appTitle *string
	var source string
	var links []byte
	err = tx.QueryRow(ctx, `select x.kind, x.folder_id, x.automation_key, x.preconditions, x.steps, x.steps_version, x.source_key, x.links,
			a.id::text, a.ref, a.title
		from ext_test_case x
		left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
		where x.element_id = $1`, el.ID).Scan(&v.Kind, &v.FolderID, &v.AutomationKey, &v.Preconditions, &raw, &v.StepsVersion, &source, &links,
		&appID, &appKey, &appTitle)
	if errors.Is(err, pgx.ErrNoRows) {
		// Caso creato dall'interfaccia generica («Nuovo elemento»): l'estensione nasce vuota.
		if _, err := tx.Exec(ctx, `insert into ext_test_case (tenant_id, element_id) values (app_tenant(), $1) on conflict do nothing`, el.ID); err != nil {
			return nil, err
		}
		v.Kind, v.StepsVersion, raw, links = KindManual, 1, []byte("[]"), []byte("[]")
	} else if err != nil {
		return nil, err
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
		var f Folder
		if err := tx.QueryRow(ctx, `select id, parent_id, name, position from test_folders where id = $1`, *v.FolderID).Scan(&f.ID, &f.ParentID, &f.Name, &f.Position); err == nil {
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
	var path string
	err := tx.QueryRow(ctx, `with recursive up as (
			select id, parent_id, name, 1 as d from test_folders where id = $1
			union all select f.id, f.parent_id, f.name, up.d + 1 from test_folders f join up on f.id = up.parent_id where up.d < 50)
		select string_agg(name, ' / ' order by d desc) from up`, id).Scan(&path)
	return path, err
}

// verifies: gli elementi che il caso verifica e che l'attore legge.
func (s *Service) verifies(ctx context.Context, tx pgx.Tx, actor engine.Actor, caseID string) ([]Cover, error) {
	rows, err := tx.Query(ctx, `select e.id, e.ref, e.title, t.key, t.name, coalesce(o.name, ''), coalesce(o.category, '')
		from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
		join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where rt.key = $1 and r.source_id = $2 order by sp.key, e.number`, RelVerifies, caseID)
	if err != nil {
		return nil, err
	}
	return s.readableCovers(ctx, tx, actor, rows)
}

func (s *Service) readableCovers(ctx context.Context, tx pgx.Tx, actor engine.Actor, rows pgx.Rows) ([]Cover, error) {
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Cover, error) {
		var c Cover
		err := r.Scan(&c.ID, &c.Key, &c.Title, &c.Type, &c.TypeName, &c.State, &c.StateCategory)
		return c, err
	})
	if err != nil {
		return nil, err
	}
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
	var folder any
	if in.FolderID != "" {
		fsp, err := folderSpace(ctx, tx, in.FolderID)
		if err != nil {
			return nil, err
		}
		if fsp != sp.ID {
			return nil, engine.InvalidCode("validation.testing.folder_parent", "folder_id", "la cartella è di un altro spazio")
		}
		folder = in.FolderID
	}
	var appID any
	if strings.TrimSpace(in.Application) != "" {
		app, err := s.appOf(ctx, tx, actor, in.Application)
		if err != nil {
			return nil, err
		}
		appID = app.ID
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
	if _, err := tx.Exec(ctx, `insert into ext_test_case (tenant_id, element_id, folder_id, application_id, kind, automation_key, preconditions, steps)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7)`, el.ID, folder, appID, kind, auto, pre, raw); err != nil {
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
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.case.create", EntityType: CaseType, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"space": sp.Key, "steps": len(steps)}}); err != nil {
		return nil, err
	}
	return s.Case(ctx, tx, actor, el.ID)
}

func saveVersion(ctx context.Context, tx pgx.Tx, caseID string, version int, pre string, steps []byte, member string) error {
	_, err := tx.Exec(ctx, `insert into test_case_versions (tenant_id, case_id, version, preconditions, steps, created_by)
		values (app_tenant(), $1, $2, $3, $4, $5) on conflict do nothing`, caseID, version, pre, steps, sqlval.Nullable(member))
	return err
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

// UpdateCase modifica il caso; passi o precondizioni nuovi fanno una versione nuova.
func (s *Service) UpdateCase(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in CaseUpdate) (*CaseView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	cur, err := s.Case(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if !cur.Can.Edit {
		return nil, engine.ErrForbidden
	}
	if _, err := tx.Exec(ctx, `select 1 from ext_test_case where element_id = $1 for update`, cur.ID); err != nil {
		return nil, err
	}
	var version int
	var curRaw []byte
	if err := tx.QueryRow(ctx, `select steps_version, steps from ext_test_case where element_id = $1`, cur.ID).Scan(&version, &curRaw); err != nil {
		return nil, err
	}
	changes := map[string]any{}
	pre, steps := cur.Preconditions, cur.StepList
	newVersion := false
	if in.Preconditions != nil || in.Steps != nil {
		if in.StepsVersion != 0 && in.StepsVersion != version {
			return nil, engine.InvalidCode("validation.testing.version_conflict", "steps", "qualcuno ha cambiato i passi nel frattempo: ricarica e riprova")
		}
		if in.Preconditions != nil {
			pre = strings.TrimSpace(*in.Preconditions)
			if len(pre) > maxPrecond {
				return nil, engine.TooLong("preconditions", maxPrecond, "precondizioni troppo lunghe")
			}
		}
		if in.Steps != nil {
			if steps, err = cleanSteps(*in.Steps); err != nil {
				return nil, err
			}
		}
		newVersion = pre != cur.Preconditions || !slices.Equal(steps, cur.StepList)
	}
	if newVersion {
		raw, err := json.Marshal(steps)
		if err != nil {
			return nil, err
		}
		version++
		if _, err := tx.Exec(ctx, `update ext_test_case set preconditions = $2, steps = $3, steps_version = $4 where element_id = $1`, cur.ID, pre, raw, version); err != nil {
			return nil, err
		}
		if err := saveVersion(ctx, tx, cur.ID, version, pre, raw, actor.MemberID); err != nil {
			return nil, err
		}
		changes["steps_version"] = version
	}
	if in.FolderID != nil {
		var folder any
		if *in.FolderID != "" {
			fsp, err := folderSpace(ctx, tx, *in.FolderID)
			if err != nil {
				return nil, err
			}
			var spaceID string
			if err := tx.QueryRow(ctx, `select space_id from elements where id = $1`, cur.ID).Scan(&spaceID); err != nil {
				return nil, err
			}
			if fsp != spaceID {
				return nil, engine.InvalidCode("validation.testing.folder_parent", "folder_id", "la cartella è di un altro spazio")
			}
			folder = *in.FolderID
		}
		if _, err := tx.Exec(ctx, `update ext_test_case set folder_id = $2 where element_id = $1`, cur.ID, folder); err != nil {
			return nil, err
		}
		changes["folder"] = *in.FolderID
	}
	if in.Kind != nil {
		k, err := checkKind(*in.Kind)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `update ext_test_case set kind = $2 where element_id = $1`, cur.ID, k); err != nil {
			return nil, err
		}
		changes["kind"] = k
	}
	if in.Application != nil {
		var appID any
		if strings.TrimSpace(*in.Application) != "" {
			app, err := s.appOf(ctx, tx, actor, *in.Application)
			if err != nil {
				return nil, err
			}
			appID = app.ID
		}
		if _, err := tx.Exec(ctx, `update ext_test_case set application_id = $2 where element_id = $1`, cur.ID, appID); err != nil {
			return nil, automationErr(err)
		}
		changes["application"] = *in.Application
	}
	if in.AutomationKey != nil {
		a := strings.TrimSpace(*in.AutomationKey)
		if len(a) > 500 {
			return nil, engine.TooLong("automation_key", 500, "identificativo troppo lungo")
		}
		if _, err := tx.Exec(ctx, `update ext_test_case set automation_key = $2 where element_id = $1`, cur.ID, a); err != nil {
			return nil, automationErr(err)
		}
		changes["automation_key"] = a
	}
	if in.Assignee != nil {
		was := ""
		if cur.Assignee != nil {
			was = cur.Assignee.ID
		}
		if *in.Assignee != was {
			var ok bool
			if err := tx.QueryRow(ctx, `select $1 = '' or exists (select 1 from members where id::text = $1 and status = 'active')`, *in.Assignee).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.InvalidCode("validation.member_not_found", "member_id", "membro inesistente o non attivo")
			}
			if _, err := tx.Exec(ctx, `update elements set assignee_id = $2 where id = $1`, cur.ID, sqlval.Nullable(*in.Assignee)); err != nil {
				return nil, err
			}
			now, err := casePerson(ctx, tx, *in.Assignee)
			if err != nil {
				return nil, err
			}
			if err := engine.AddActivity(ctx, tx, cur.ID, actor.MemberID, "work", "assignee", personRef(now), personRef(cur.Assignee)); err != nil {
				return nil, err
			}
			changes["assignee_id"] = *in.Assignee
		}
	}
	if len(changes) == 0 {
		return cur, nil
	}
	if _, err := tx.Exec(ctx, `update elements set version = version + 1, updated_at = now(), updated_by = $2 where id = $1`, cur.ID, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.case.update", EntityType: CaseType, EntityID: cur.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: changes}); err != nil {
		return nil, err
	}
	return s.Case(ctx, tx, actor, cur.ID)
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
	rows, err := tx.Query(ctx, `select v.version, v.preconditions, v.steps, coalesce(m.display_name, ''), v.created_at
		from test_case_versions v left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
		where v.case_id = $1 order by v.version desc limit 200`, el.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CaseVersion, error) {
		var v CaseVersion
		var raw []byte
		if err := r.Scan(&v.Version, &v.Preconditions, &raw, &v.CreatedBy, &v.CreatedAt); err != nil {
			return v, err
		}
		v.Steps = []Step{}
		return v, json.Unmarshal(raw, &v.Steps)
	})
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
	if _, err := tx.Exec(ctx, `insert into relations (tenant_id, type_id, source_id, target_id, created_by)
		select app_tenant(), id, $2, $3, $4 from relation_types where key = $1
		on conflict do nothing`, RelVerifies, c.ID, t.ID, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.case.link", EntityType: CaseType, EntityID: c.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"target": t.Key}}); err != nil {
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
	if _, err := tx.Exec(ctx, `delete from relations r using relation_types rt
		where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $1 and r.source_id = $2 and r.target_id = $3`, RelVerifies, c.ID, t.ID); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.case.unlink", EntityType: CaseType, EntityID: c.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"target": t.Key}})
}
