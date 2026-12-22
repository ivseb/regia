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
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

const (
	// TypeEpic è il tipo di elemento «epic»: ciò che un team fa per un impatto o una richiesta.
	TypeEpic = "epic"
	// TypeStory è il tipo di elemento «story».
	TypeStory = "story"
	// TypeTask è il tipo di elemento «task».
	TypeTask = "task"
	// TypeBug è il tipo di elemento «bug».
	TypeBug = "bug"
	// TypeSprint è il tipo di elemento «sprint», con il suo backlog.
	TypeSprint = "sprint"

	// ImpactType è il tipo dell'impatto di una richiesta, definito dal modulo dell'architettura; l'epic nasce
	// nello spazio del team quando questo lo accetta.
	ImpactType = "impact" // modulo architettura
	// WorkPackageType è il tipo del work package, definito dal modulo dei progetti.
	WorkPackageType = "work_package" // modulo dei progetti
	// RequestType è il tipo della richiesta, definito dal modulo del demand.
	RequestType = "business_request" // modulo demand

	// RelPlannedIn: elemento → sprint in cui è pianificato (al massimo uno).
	RelPlannedIn = "planned_in"

	// Azioni delle regole di processo registrate dal modulo.
	ActionCreateEpic = "create_epic" // sull'impatto (o sulla richiesta): epic nello spazio del team
	// ActionSprintStart è l'azione di processo che all'avvio dello sprint ne fotografa l'impegno, base del
	// burndown.
	ActionSprintStart = "sprint_start" // sullo sprint: fotografa l'impegno per il burndown
	// ActionSprintClose è l'azione di processo che alla chiusura dello sprint sposta gli elementi incompiuti:
	// il riferimento è next (lo sprint successivo) o backlog.
	ActionSprintClose = "sprint_close" // sullo sprint: sposta gli incompiuti (ref = next | backlog)

	// Campi di default (work_fields.json): chiavi stabili, nomi modificabili.
	FieldPriority = "priorita"
	// FieldPoints è la chiave del campo dei punti (story point) di una story.
	FieldPoints = "punti"
	// FieldEstimate è la chiave del campo della stima di un elemento, numerica; il dettaglio del tempo di un
	// elemento la riporta accanto ai minuti lavorati.
	FieldEstimate = "stima"
	// FieldCriteria: criteri di accettazione della story (campo di sistema, testo in Markdown).
	FieldCriteria = "criteri_accettazione"

	// PermArch è il permesso di gestire team e spazi (oltre a tenant.admin e ai referenti dello spazio).
	PermArch = "architecture.write"
)

// WorkTypes sono i tipi del modulo, ammessi in ogni spazio di team.
var WorkTypes = []struct{ Key, Name, Ext string }{
	{TypeEpic, "Epic", ""},
	{TypeStory, "Story", ""},
	{TypeTask, "Task", ""},
	{TypeBug, "Bug", ""},
	{TypeSprint, "Sprint", "sprint"},
}

//go:embed starter/*.json
var starters embed.FS

var processFiles = []string{"epic_standard.json", "story_standard.json", "task_standard.json", "bug_standard.json", "sprint_standard.json"}

// Service è il modulo del lavoro dei team. Register lo collega al motore.
type Service struct {
	Eng *engine.Service
	// ap: motore delle approvazioni, per le settimane di timesheet inviate (UseApprovals).
	Ap *approval.Service
}

// Register collega il modulo al motore: fatti per i gate, azioni delle regole, pacchetti di
// partenza, campo di query "sprint" e la reazione ai passaggi degli epic.
func Register(eng *engine.Service) *Service {
	s := &Service{Eng: eng}
	// Fatti dell'elemento di lavoro: per modulo, così valgono anche per i tipi creati dall'editor.
	eng.FactsModule("work", s.ItemFacts)
	eng.Facts(TypeEpic, s.ItemFacts)
	eng.Facts(TypeSprint, s.SprintFacts)
	eng.Facts(ImpactType, s.DeliveryFacts)
	eng.Facts(RequestType, s.DeliveryFacts)
	eng.Facts(WorkPackageType, s.DeliveryFacts)
	eng.Action(ActionCreateEpic, s.ActionCreateEpic)
	eng.Action(ActionSprintStart, s.ActionSprintStart)
	eng.Action(ActionSprintClose, s.ActionSprintClose, checkSprintClose)
	eng.OnTransition(s.AfterTransition)
	eng.OnTransition(RequireDefectVerification)
	eng.OnTransition(s.TakeOnTriage) // «Prendi in carico» assegna anche il Responsabile (take_ownership.go)
	eng.OnTransition(s.StartEpic)    // la prima story che parte avvia l'epic (epic_setup.go)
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

// CanManageSpace: configurare la board e gestire gli sprint dello spazio. Amministratori,
// chi gestisce i team (architecture.write), il responsabile dello spazio o del team, e chi
// può scrivere gli elementi (i team si organizzano da soli; il processo resta il vincolo).
func CanManageSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil || scoped {
		return allowed, err
	}
	if actor.Has("tenant.admin") || actor.Has(PermArch) {
		return true, nil
	}
	if ok, err := writesOnSpace(ctx, tx, actor, spaceID); err != nil || ok {
		return ok, err
	}
	return LeadsSpace(ctx, tx, actor, spaceID)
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
	return timesql.New(tx).UnitsOnSpace(ctx, timesql.UnitsOnSpaceParams{SpaceID: spaceID, Units: units})
}

// CanRank: ordinare il backlog di uno spazio di team. Lo decide backlog.rank (sull'organizzazione o
// sull'unità del team), non element.write: chi pianifica non ordina per questo, e chi ordina non pianifica.
// Il referente del team (o il responsabile dello spazio) ordina il proprio spazio come prima, anche con
// il solo ruolo di lettura. Negli spazi dei team di un programma resta il perimetro del programma:
// chi lo ha (responsabile o incarico di sviluppo) ordina, gli altri solo con un incarico sull'unità.
func CanRank(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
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
	return LeadsSpace(ctx, tx, actor, spaceID)
}

// LeadsSpace: l'attore è il responsabile dello spazio o il referente di un team che lo usa.
func LeadsSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	return timesql.New(tx).LeadsSpace(ctx, timesql.LeadsSpaceParams{SpaceID: spaceID, MemberID: sqlval.OptionalString(actor.MemberID)})
}

// CanManageSprints: creare, modificare, avviare, chiudere e riaprire gli sprint. Chi può
// lavorare sugli elementi (element.write) o amministra, se gestisce lo spazio; e il referente del
// team (o il responsabile dello spazio) anche con il solo ruolo di lettura: gli sprint del suo
// team li pianifica lui. Le operazioni sugli
// sprint passano poi da sprintActor.
func CanManageSprints(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil || scoped {
		return allowed, err
	}
	writes, err := writesOnSpace(ctx, tx, actor, spaceID)
	if err != nil {
		return false, err
	}
	if actor.Has("tenant.admin") || writes {
		return CanManageSpace(ctx, tx, actor, spaceID)
	}
	return LeadsSpace(ctx, tx, actor, spaceID)
}

// SprintActor è l'attore con cui il motore crea e fa avanzare lo sprint, dopo canManageSprints:
// al referente senza element.write si aggiunge per questa operazione, così il processo dello
// sprint (gate, regole, registro) vale come per tutti.
func SprintActor(actor engine.Actor) engine.Actor {
	if actor.Has("element.write") {
		return actor
	}
	a := actor
	a.Permissions = append(slices.Clone(actor.Permissions), "element.read", "element.write")
	return a
}

// GrantersOf: chi concede i permessi nell'organizzazione (amministratori), per dire a chi
// chiedere quando la pagina è in sola lettura. Al massimo tre nomi.
func GrantersOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]string, error) {
	return timesql.New(tx).Granters(ctx, sqlval.OptionalString(actor.MemberID))
}

// CanWork: lavorare sugli elementi di uno spazio di team (creare, ordinare, assegnare,
// pianificare, spostare sulla board). Serve element.write, come per i passaggi di fase dei
// processi senza ruoli: così la board non promette spostamenti che il motore rifiuterebbe.
// Il referente del team (o il responsabile dello spazio) lavora sul proprio spazio anche con il
// ruolo di lettura, come per gli sprint: chi crea lo sprint lo deve poter riempire, ordinare il
// backlog e spostare le card. Le operazioni passano
// poi da workItem o workActor, che gli danno element.write per quell'operazione.
func CanWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	if scoped, allowed, err := deliveryAccess(ctx, tx, actor, spaceID); err != nil || scoped {
		return allowed, err
	}
	if ok, err := writesOnSpace(ctx, tx, actor, spaceID); err != nil || ok {
		return ok, err
	}
	if spaceID == "" {
		return false, nil
	}
	return LeadsSpace(ctx, tx, actor, spaceID)
}

// WorkActor: l'attore con cui il motore lavora sugli elementi dello spazio, dopo canWork. Al
// referente senza element.write si aggiunge per questa operazione (come sprintActor).
func WorkActor(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (engine.Actor, error) {
	ok, err := CanWork(ctx, tx, actor, spaceID)
	if err != nil || !ok {
		return actor, FirstErr(err, engine.ErrForbidden)
	}
	return SprintActor(actor), nil
}

// InTeam: l'attore è il responsabile dello spazio, il referente o un membro del team.
func InTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	return timesql.New(tx).InSpaceTeam(ctx, timesql.InSpaceTeamParams{SpaceID: spaceID, MemberID: actor.MemberID})
}

// ---------------------------------------------------------------------------
// Helper

func FirstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// RelationTypeID restituisce l'id del tipo di relazione (creato dal provisioning).
func RelationTypeID(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	id, err := timesql.New(tx).RelationTypeID(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.work.not_provisioned", "work", "modulo non configurato in questo tenant: esegui «regia tenant provision»")
	}
	return id, err
}

// SpaceRow è uno spazio con il team di cui è lo spazio di delivery.
type SpaceRow struct {
	ID     string
	Key    string
	Name   string
	TeamID *string
	Team   *string
}

func LoadSpace(ctx context.Context, tx pgx.Tx, key string) (*SpaceRow, error) {
	r, err := timesql.New(tx).SpaceByKey(ctx, strings.ToUpper(strings.TrimSpace(key)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &SpaceRow{ID: r.ID, Key: r.Key, Name: r.Name, TeamID: r.TeamID, Team: r.Team}, err
}

// TypeIDs risolve le chiavi dei tipi in id.
func TypeIDs(ctx context.Context, tx pgx.Tx, keys []string) (map[string]string, error) {
	rows, err := timesql.New(tx).TypeIDs(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Key] = r.ID
	}
	return out, nil
}

// Lo stesso incarico deve coprire lo spazio e l'azione richiesta.
func deliveryAccess(ctx context.Context, tx pgx.Tx, a engine.Actor, spaceID string) (bool, bool, error) {
	if spaceID == "" || a.MemberID == "" || a.Has("tenant.admin") {
		return false, false, nil
	}
	r, err := timesql.New(tx).DeliveryAccess(ctx, timesql.DeliveryAccessParams{SpaceID: spaceID, MemberID: a.MemberID, CanWrite: a.Has("element.write")})
	return r.Scoped, r.Allowed, err
}
