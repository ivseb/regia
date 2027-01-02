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

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/items"
	"regia/internal/platform/modules"
)

//go:embed starter/*.json
var starters embed.FS

var processFiles = []string{"epic_standard.json", "story_standard.json", "task_standard.json", "bug_standard.json", "sprint_standard.json"}

// Register collega il modulo al motore: fatti per i gate, azioni delle regole, pacchetti di
// partenza, campo di query "sprint" e la reazione ai passaggi degli epic.
func Register(eng *engine.Service) *Service {
	s := newService()
	s.Eng = eng
	// Fatti dell'elemento di lavoro: per modulo, così valgono anche per i tipi creati dall'editor.
	eng.FactsModule("work", s.ItemFacts)
	eng.Facts(core.TypeEpic, s.ItemFacts)
	eng.Facts(core.TypeSprint, s.SprintFacts)
	eng.Facts(core.ImpactType, s.DeliveryFacts)
	eng.Facts(core.RequestType, s.DeliveryFacts)
	eng.Facts(core.WorkPackageType, s.DeliveryFacts)
	for _, typ := range []string{core.ImpactType, core.RequestType, core.WorkPackageType} {
		eng.FactModule(typ, modules.Work, "epic", "progress", "open_epics")
	}
	eng.ActionModule(modules.Work, core.ActionCreateEpic, core.ActionSprintStart, core.ActionSprintClose)
	eng.Action(core.ActionCreateEpic, s.ActionCreateEpic)
	eng.Action(core.ActionSprintStart, s.ActionSprintStart)
	eng.Action(core.ActionSprintClose, s.ActionSprintClose, checkSprintClose)
	eng.OnTransition(s.AfterTransition)
	eng.OnTransition(items.RequireDefectVerification)
	eng.OnTransition(s.TakeOnTriage)     // «Prendi in carico» assegna anche il Responsabile (take_ownership.go)
	eng.OnTransition(s.StartEpic)        // la prima story che parte avvia l'epic (epic_setup.go)
	eng.OnTransition(s.CompletePackages) // finiti gli epic, il work package li segue se l'organizzazione lo vuole
	eng.Link(engine.ElementLink{Key: epic.LinkEpicsComplete, Kind: engine.LinkMove, From: core.TypeEpic, To: core.WorkPackageType,
		FromMeaning: "done", ToMeaning: "done"})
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
		Kind:  "ref", RefType: core.TypeSprint, RefTitles: true, Types: []string{core.TypeEpic, core.TypeStory, core.TypeTask, core.TypeBug},
		Source: `select r.source_id as element_id, r.target_id as v from relations r
			join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = '` + core.RelPlannedIn + `'`,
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
	eng.DescribeFacts(core.TypeEpic, append(item, engine.FactInfo{Key: "progress", Name: "Avanzamento (% di story chiuse)", Kind: "number", Example: "100"})...)
	for _, t := range []string{core.TypeEpic, core.TypeStory, core.TypeTask, core.TypeBug} {
		eng.InputFacts(t, "assignee", "sprint")
	}
	eng.InputFacts(core.TypeSprint, "start", "end")
	eng.DescribeFacts(core.TypeSprint,
		engine.FactInfo{Key: "start", Name: "Data di inizio", Kind: "date"},
		engine.FactInfo{Key: "end", Name: "Data di fine", Kind: "date"},
		engine.FactInfo{Key: "active_sprints", Name: "Altri sprint attivi nello spazio", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "items", Name: "Elementi pianificati", Kind: "number"},
		engine.FactInfo{Key: "open_items", Name: "Elementi pianificati ancora aperti", Kind: "number"},
	)
	for _, t := range []string{core.ImpactType, core.RequestType, core.WorkPackageType} {
		eng.DescribeFacts(t,
			engine.FactInfo{Key: "progress", Name: "Avanzamento degli epic dei team (%)", Kind: "number", Example: "100"},
			engine.FactInfo{Key: "epic", Name: "Epic dei team", Kind: "text"},
			engine.FactInfo{Key: "open_epics", Name: "Epic dei team ancora aperti", Kind: "number", Example: "0"},
		)
	}
	eng.DescribeAction(engine.ActionSchema{Kind: core.ActionCreateEpic, Name: "Crea l'epic nello spazio del team",
		Description: "Sull'impatto: crea l'epic nello spazio di delivery del team owner, figlio dell'impatto, con l'assegnazione al team. " +
			"Sulla richiesta: un epic per ogni impatto con un team. Lo spazio del team si crea se manca; un epic già creato non si ricrea.",
		Fields: []engine.ActionField{}})
	eng.DescribeAction(engine.ActionSchema{Kind: core.ActionSprintStart, Name: "Fotografa l'impegno dello sprint",
		Description: "Sullo sprint: registra punti (o elementi) pianificati all'avvio, la base della linea ideale del burndown.",
		Fields:      []engine.ActionField{}})
	eng.DescribeAction(engine.ActionSchema{Kind: core.ActionSprintClose, Name: "Sposta gli incompiuti dello sprint",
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
