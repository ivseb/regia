// Package work è il work management di base:
// spazi dei team con epic, story, task e bug, board con colonne dalle fasi del processo e
// limiti WIP, ordinamento manuale con indice frazionario, sprint come elementi con backlog e
// burndown, ore lavorate che diventano costi (modulo finance) e l'epic che nasce nello spazio
// del team quando il team accetta l'impatto di una richiesta, con l'avanzamento che risale.
//
// Tutto è dato del motore: tipi, processi (pacchetti di partenza in starter/), campi
// (priorità, punti, stima), relazione "pianificato in". Il modulo aggiunge viste e azioni.
package work

import (
	"context"
	"embed"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

const (
	TypeEpic   = "epic"
	TypeStory  = "story"
	TypeTask   = "task"
	TypeBug    = "bug"
	TypeSprint = "sprint"

	ImpactType      = "impact"           // modulo architettura
	WorkPackageType = "work_package"     // modulo dei progetti
	RequestType     = "business_request" // modulo demand

	// RelPlannedIn: elemento → sprint in cui è pianificato (al massimo uno).
	RelPlannedIn = "planned_in"

	// Azioni delle regole di processo registrate dal modulo.
	ActionCreateEpic  = "create_epic"  // sull'impatto (o sulla richiesta): epic nello spazio del team
	ActionSprintStart = "sprint_start" // sullo sprint: fotografa l'impegno per il burndown
	ActionSprintClose = "sprint_close" // sullo sprint: sposta gli incompiuti (ref = next | backlog)

	// Campi di default (work_fields.json): chiavi stabili, nomi modificabili.
	FieldPriority = "priorita"
	FieldPoints   = "punti"
	FieldEstimate = "stima"
	// FieldCriteria: criteri di accettazione della story (campo di sistema, testo in Markdown).
	FieldCriteria = "criteri_accettazione"

	// PermWrite: gestire spazi e sprint (oltre a tenant.admin e ai referenti).
	permArch = "architecture.write"
)

// workTypes sono i tipi del modulo, ammessi in ogni spazio di team.
var workTypes = []struct{ key, name, ext string }{
	{TypeEpic, "Epic", ""},
	{TypeStory, "Story", ""},
	{TypeTask, "Task", ""},
	{TypeBug, "Bug", ""},
	{TypeSprint, "Sprint", "sprint"},
}

//go:embed starter/*.json
var starters embed.FS

var processFiles = []string{"epic_standard.json", "story_standard.json", "task_standard.json", "bug_standard.json", "sprint_standard.json"}

type Service struct {
	eng *engine.Service
	// ap: motore delle approvazioni, per le settimane di timesheet inviate (UseApprovals).
	ap *approval.Service
}

// Register collega il modulo al motore: fatti per i gate, azioni delle regole, pacchetti di
// partenza, campo di query "sprint" e la reazione ai passaggi degli epic.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng}
	// Fatti dell'elemento di lavoro: per modulo, così valgono anche per i tipi creati dall'editor.
	eng.FactsModule("work", s.itemFacts)
	eng.Facts(TypeEpic, s.itemFacts)
	eng.Facts(TypeSprint, s.sprintFacts)
	eng.Facts(ImpactType, s.deliveryFacts)
	eng.Facts(RequestType, s.deliveryFacts)
	eng.Facts(WorkPackageType, s.deliveryFacts)
	eng.Action(ActionCreateEpic, s.actionCreateEpic)
	eng.Action(ActionSprintStart, s.actionSprintStart)
	eng.Action(ActionSprintClose, s.actionSprintClose, checkSprintClose)
	eng.OnTransition(s.afterTransition)
	eng.OnTransition(requireDefectVerification)
	eng.OnTransition(s.takeOnTriage) // «Prendi in carico» assegna anche il Responsabile (take_ownership.go)
	eng.OnTransition(s.startEpic)    // la prima story che parte avvia l'epic (epic_setup.go)
	describe(eng)
	for _, f := range processFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	eng.QueryField(engine.QueryField{
		Key: "sprint", Names: []string{"sprint"},
		Label: "Sprint in cui è pianificato (chiave o titolo, es. WEB-12)",
		Kind:  "ref", RefType: TypeSprint, RefTitles: true,
		Source: `select r.source_id as element_id, r.target_id as v from relations r
			join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = '` + RelPlannedIn + `'`,
	})
	eng.QueryField(engine.QueryField{
		Key: "label", Names: []string{"etichetta", "etichette", "label", "tag"},
		Label:   "Etichetta (tag) dell'elemento",
		Kind:    "ref",
		Source:  `select et.element_id, et.tag_id as v from element_tags et`,
		Lookup:  `select id::text, lower(name) from tags where owner_id is null and lower(name) = any($1)`,
		Suggest: `select name, 'etichetta' from tags where owner_id is null and name ilike $1 order by name limit $2`,
	})
	return s
}

func describe(eng *engine.Service) {
	item := []engine.FactInfo{
		{Key: "assignee", Name: "Assegnatario", Kind: "presence"},
		{Key: "open_children", Name: "Elementi figli ancora aperti", Kind: "number", Example: "0"},
		{Key: "children", Name: "Elementi figli", Kind: "number"},
		{Key: "sprint", Name: "Sprint", Kind: "text"},
		{Key: "logged_hours", Name: "Ore registrate", Kind: "number"},
	}
	eng.DescribeFactsModule("work", item...)
	eng.DescribeFacts(TypeEpic, append(item, engine.FactInfo{Key: "progress", Name: "Avanzamento (% di story chiuse)", Kind: "number", Example: "100"})...)
	eng.DescribeFacts(TypeSprint,
		engine.FactInfo{Key: "start", Name: "Data di inizio", Kind: "date"},
		engine.FactInfo{Key: "end", Name: "Data di fine", Kind: "date"},
		engine.FactInfo{Key: "active_sprints", Name: "Altri sprint attivi nello spazio", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "items", Name: "Elementi pianificati", Kind: "number"},
		engine.FactInfo{Key: "open_items", Name: "Elementi pianificati ancora aperti", Kind: "number"},
	)
	for _, t := range []string{ImpactType, RequestType, WorkPackageType} {
		eng.DescribeFacts(t,
			engine.FactInfo{Key: "progress", Name: "Avanzamento degli epic dei team (%)", Kind: "number", Example: "100"},
			engine.FactInfo{Key: "epic", Name: "Epic dei team", Kind: "text"},
			engine.FactInfo{Key: "open_epics", Name: "Epic dei team ancora aperti", Kind: "number", Example: "0"},
		)
	}
	eng.DescribeAction(engine.ActionSchema{Kind: ActionCreateEpic, Name: "Crea l'epic nello spazio del team",
		Description: "Sull'impatto: crea l'epic nello spazio di delivery del team owner, figlio dell'impatto, con l'assegnazione al team. " +
			"Sulla richiesta: un epic per ogni impatto con un team. Lo spazio del team si crea se manca; un epic già creato non si ricrea.",
		Fields: []engine.ActionField{}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionSprintStart, Name: "Fotografa l'impegno dello sprint",
		Description: "Sullo sprint: registra punti (o elementi) pianificati all'avvio, la base della linea ideale del burndown.",
		Fields:      []engine.ActionField{}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionSprintClose, Name: "Sposta gli incompiuti dello sprint",
		Description: "Sullo sprint: gli elementi non chiusi passano allo sprint pianificato successivo (next) oppure al backlog (backlog).",
		Fields: []engine.ActionField{{Key: "ref", Name: "Destinazione", Kind: "text", Required: true,
			Help: "next = primo sprint pianificato dello spazio (se non c'è, il backlog); backlog = tornano nel backlog."}}})
}

func checkSprintClose(_ context.Context, _ pgx.Tx, a engine.Action) ([]string, error) {
	if a.Ref != "next" && a.Ref != "backlog" {
		return []string{"destinazione degli incompiuti: next oppure backlog"}, nil
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Permessi

// canManageSpace: configurare la board e gestire gli sprint dello spazio. Amministratori,
// chi gestisce i team (architecture.write), il responsabile dello spazio o del team, e chi
// può scrivere gli elementi (i team si organizzano da soli; il processo resta il vincolo).
func canManageSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil || scoped {
		return allowed, err
	}
	if actor.Has("tenant.admin") || actor.Has(permArch) {
		return true, nil
	}
	if ok, err := writesOnSpace(ctx, tx, actor, spaceID); err != nil || ok {
		return ok, err
	}
	return leadsSpace(ctx, tx, actor, spaceID)
}

// writesOnSpace: element.write sull'organizzazione o sull'unità del team che lavora nello spazio (o su
// un'unità sopra di lui): il PM di un reparto organizza il lavoro dei team del reparto.
func writesOnSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	return holdsOnSpace(ctx, tx, actor, spaceID, "element.write")
}

// holdsOnSpace: il permesso sull'organizzazione o sull'unità del team che lavora nello spazio (o su
// un'unità sopra di lui).
func holdsOnSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID, perm string) (bool, error) {
	if actor.Has(perm) {
		return true, nil
	}
	return holdsOnSpaceUnit(ctx, tx, actor, spaceID, perm)
}

// holdsOnSpaceUnit: come holdsOnSpace, ma solo con un incarico su un'unità, mai sull'organizzazione.
func holdsOnSpaceUnit(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID, perm string) (bool, error) {
	units := actor.Units[perm]
	if len(units) == 0 || spaceID == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select from org_units where kind = 'team' and space_id = $1 and not archived
		and id = any($2::uuid[]))`, spaceID, units).Scan(&ok)
	return ok, err
}

// canRank: ordinare il backlog di uno spazio di team. Lo decide backlog.rank (sull'organizzazione o
// sull'unità del team), non element.write: chi pianifica non ordina per questo, e chi ordina non pianifica.
// Il referente del team (o il responsabile dello spazio) ordina il proprio spazio come prima, anche con
// il solo ruolo di lettura. Negli spazi dei team di un programma resta il perimetro del programma:
// chi lo ha (responsabile o incarico di sviluppo) ordina, gli altri solo con un incarico sull'unità.
func canRank(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil {
		return false, err
	} else if scoped {
		if allowed {
			return true, nil
		}
		return holdsOnSpaceUnit(ctx, tx, actor, spaceID, rbac.BacklogRank)
	}
	if ok, err := holdsOnSpace(ctx, tx, actor, spaceID, rbac.BacklogRank); err != nil || ok {
		return ok, err
	}
	if spaceID == "" {
		return false, nil
	}
	return leadsSpace(ctx, tx, actor, spaceID)
}

// leadsSpace: l'attore è il responsabile dello spazio o il referente di un team che lo usa.
func leadsSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from spaces where id = $1 and lead_id = $2)
		or exists (select 1 from org_units where kind = 'team' and space_id = $1 and manager_id = $2 and not archived)`, spaceID, sqlval.Nullable(actor.MemberID)).Scan(&ok)
	return ok, err
}

// canManageSprints: creare, modificare, avviare, chiudere e riaprire gli sprint. Chi può
// lavorare sugli elementi (element.write) o amministra, se gestisce lo spazio; e il referente del
// team (o il responsabile dello spazio) anche con il solo ruolo di lettura: gli sprint del suo
// team li pianifica lui. Le operazioni sugli
// sprint passano poi da sprintActor.
func canManageSprints(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil || scoped {
		return allowed, err
	}
	writes, err := writesOnSpace(ctx, tx, actor, spaceID)
	if err != nil {
		return false, err
	}
	if actor.Has("tenant.admin") || writes {
		return canManageSpace(ctx, tx, actor, spaceID)
	}
	return leadsSpace(ctx, tx, actor, spaceID)
}

// sprintActor è l'attore con cui il motore crea e fa avanzare lo sprint, dopo canManageSprints:
// al referente senza element.write si aggiunge per questa operazione, così il processo dello
// sprint (gate, regole, registro) vale come per tutti.
func sprintActor(actor engine.Actor) engine.Actor {
	if actor.Has("element.write") {
		return actor
	}
	a := actor
	a.Permissions = append(slices.Clone(actor.Permissions), "element.read", "element.write")
	return a
}

// grantersOf: chi concede i permessi nell'organizzazione (amministratori), per dire a chi
// chiedere quando la pagina è in sola lettura. Al massimo tre nomi.
func grantersOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]string, error) {
	rows, err := tx.Query(ctx, `
		select m.display_name from members m
		where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from $1::uuid and exists (
		  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
		    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
		order by m.display_name limit 3`, sqlval.Nullable(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

// canWork: lavorare sugli elementi di uno spazio di team (creare, ordinare, assegnare,
// pianificare, spostare sulla board). Serve element.write, come per i passaggi di fase dei
// processi senza ruoli: così la board non promette spostamenti che il motore rifiuterebbe.
// Il referente del team (o il responsabile dello spazio) lavora sul proprio spazio anche con il
// ruolo di lettura, come per gli sprint: chi crea lo sprint lo deve poter riempire, ordinare il
// backlog e spostare le card. Le operazioni passano
// poi da workItem o workActor, che gli danno element.write per quell'operazione.
func canWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil || scoped {
		return allowed, err
	}
	if ok, err := writesOnSpace(ctx, tx, actor, spaceID); err != nil || ok {
		return ok, err
	}
	if spaceID == "" {
		return false, nil
	}
	return leadsSpace(ctx, tx, actor, spaceID)
}

// workActor: l'attore con cui il motore lavora sugli elementi dello spazio, dopo canWork. Al
// referente senza element.write si aggiunge per questa operazione (come sprintActor).
func workActor(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (engine.Actor, error) {
	ok, err := canWork(ctx, tx, actor, spaceID)
	if err != nil || !ok {
		return actor, firstErr(err, engine.ErrForbidden)
	}
	return sprintActor(actor), nil
}

// inTeam: l'attore è il responsabile dello spazio, il referente o un membro del team.
func inTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from spaces where id = $1 and lead_id = $2)
		or exists (select 1 from org_units t where t.kind = 'team' and t.space_id = $1
		           and (t.manager_id = $2 or exists (select 1 from unit_members tm where tm.unit_id = t.id and tm.member_id = $2)))`,
		spaceID, actor.MemberID).Scan(&ok)
	return ok, err
}

// ---------------------------------------------------------------------------
// Helper

func firstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// relationTypeID restituisce l'id del tipo di relazione (creato dal provisioning).
func relationTypeID(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, "select id from relation_types where key = $1", key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.work.not_provisioned", "work", "modulo non configurato in questo tenant: esegui «regia tenant provision»")
	}
	return id, err
}

// spaceRow è uno spazio con il team di cui è lo spazio di delivery.
type spaceRow struct {
	ID     string
	Key    string
	Name   string
	TeamID *string
	Team   *string
}

func loadSpace(ctx context.Context, tx pgx.Tx, key string) (*spaceRow, error) {
	sp := &spaceRow{}
	err := tx.QueryRow(ctx, `select s.id, s.key, s.name, t.id, t.name from spaces s
		left join org_units t on t.tenant_id = s.tenant_id and t.space_id = s.id
		where s.key = $1 and not s.archived and program_space_access(s.id,conf_viewer()) limit 1`, strings.ToUpper(strings.TrimSpace(key))).
		Scan(&sp.ID, &sp.Key, &sp.Name, &sp.TeamID, &sp.Team)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return sp, err
}

// typeIDs risolve le chiavi dei tipi in id.
func typeIDs(ctx context.Context, tx pgx.Tx, keys []string) (map[string]string, error) {
	rows, err := tx.Query(ctx, "select key, id::text from element_types where key = any($1)", keys)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var k, id string
	_, err = pgx.ForEachRow(rows, []any{&k, &id}, func() error { out[k] = id; return nil })
	return out, err
}

// Lo stesso incarico deve coprire lo spazio e l'azione richiesta.
func deliveryAccess(ctx context.Context, tx pgx.Tx, a engine.Actor, spaceID string) (bool, bool, error) {
	if spaceID == "" || a.MemberID == "" || a.Has("tenant.admin") {
		return false, false, nil
	}
	var scoped, allowed bool
	err := tx.QueryRow(ctx, `select count(*)>0,coalesce(bool_or(t.manager_id=$2 or
 (program_team_access(t.id,$2) and $3) or exists(select from program_duties($2) d where d.duty='delivery' and d.program_id=x.program_id)),false)
 from org_units t join program_applications x on t.id=x.team_id where t.space_id=$1`, spaceID, a.MemberID, a.Has("element.write")).Scan(&scoped, &allowed)
	return scoped, allowed, err
}
