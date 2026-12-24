package setup

import (
	"context"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demandproject"
	"regia/internal/modules/regulated"
	"regia/internal/modules/reviews"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
)

type setupItem struct {
	Kind  string `json:"kind"` // module | type | field | process | team | board | body | catalog
	Key   string `json:"key"`
	Name  string `json:"name"`
	State string `json:"state"` // new | present
	// Unverified: testo normativo non ancora verificato da una persona.
	Unverified bool `json:"unverified,omitempty"`
	Detail     int  `json:"detail,omitempty"` // requisiti del catalogo
	// Off: modulo che il modello spegne o tipo che archivia.
	Off bool `json:"off,omitempty"`
	// Using: per un organo, il nome di quello dello stesso tipo che c'è già e che il modello usa invece di crearne un secondo.
	Using string `json:"using,omitempty"`
}

type setupPreview struct {
	Key       string      `json:"key"`
	Available bool        `json:"available"`
	Items     []setupItem `json:"items"`
	New       int         `json:"new"`
	Present   int         `json:"present"`
	Applied   bool        `json:"applied"`
	// Story: come si lavorerà, dalla configurazione preparata; manca se si parte da vuoto.
	Story *setupStory `json:"story,omitempty"`
}

func (s *Server) buildItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, m setupModel, lang string, before, after *setupSnap) ([]setupItem, error) {
	var items []setupItem
	for _, mod := range m.ModulesOn {
		def, ok := shared.ModuleByKey(mod)
		if !ok {
			continue
		}
		items = append(items, setupItem{Kind: "module", Key: mod, Name: def.Name, State: snapState(!before.modules[mod])})
	}
	catItems, err := s.catalogItems(ctx, tx, actor, m, before)
	if err != nil {
		return nil, err
	}
	items = append(items, catItems...)
	items = append(items, bodyItems(m, lang, before)...)
	cat, err := s.Engine.Catalog(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	typeKeys := map[string]bool{}
	for _, st := range cat.Starters {
		name := st.Name
		if n, ok := after.procs[st.Key]; ok {
			name = n
		}
		_, was := before.procs[st.Key]
		items = append(items, setupItem{Kind: "process", Key: st.Key, Name: name, State: snapState(was)})
		typeKeys[st.Type] = true
	}
	for k := range after.types {
		if _, was := before.types[k]; !was {
			typeKeys[k] = true
		}
	}
	for k := range typeKeys {
		if name, ok := after.types[k]; ok {
			_, was := before.types[k]
			items = append(items, setupItem{Kind: "type", Key: k, Name: name, State: snapState(was)})
		}
	}
	sortPreviewItems(items)
	return items, nil
}

// catalogItems elenca i cataloghi di partenza del modello con nome e contenuto, se la libreria li conosce.
func (s *Server) catalogItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, m setupModel, before *setupSnap) ([]setupItem, error) {
	lib, err := s.GRC.Library(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var items []setupItem
	for _, key := range m.Catalogs {
		it := setupItem{Kind: "catalog", Key: key, Name: key, State: snapState(before.fws[key]), Unverified: true}
		for _, st := range lib.Starters {
			if st.Key == key {
				it.Name, it.Detail = st.Name, st.Items
			}
		}
		items = append(items, it)
	}
	return items, nil
}

// bodyItems elenca gli organi del modello, riconoscendo quelli già presenti anche con un altro nome.
func bodyItems(m setupModel, lang string, before *setupSnap) []setupItem {
	var items []setupItem
	for _, b := range m.Bodies {
		it := setupItem{Kind: "body", Key: b.Key, Name: b.name(lang), State: snapState(before.bodies[b.It] || before.bodies[b.En])}
		// Un organo dello stesso tipo c'è già: il modello lo usa invece di crearne un secondo.
		if it.State == "new" && b.Kind != "other" {
			if n := before.bodyKinds[b.Kind]; n != "" {
				it.State, it.Using = "present", n
			}
		}
		items = append(items, it)
	}
	return items
}

func snapState(was bool) string {
	if was {
		return "present"
	}
	return "new"
}

// sortPreviewItems ordina gli elementi dell'anteprima per genere e poi per nome.
func sortPreviewItems(items []setupItem) {
	order := map[string]int{"module": 0, "type": 1, "field": 2, "process": 3, "body": 4, "catalog": 5, "review_type": 6, "setting": 7, "plan_template": 8,
		"document_plan": 9, "approval_policy": 10, "gate_rule": 11, "waiver_class": 12, "change_model": 13, "agenda": 14, "unit": 15, "work_space": 16}
	slices.SortStableFunc(items, func(a, b setupItem) int {
		if a.Kind != b.Kind {
			return order[a.Kind] - order[b.Kind]
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

func countItems(items []setupItem) (n, present int) {
	for _, it := range items {
		if it.State == "new" {
			n++
		} else {
			present++
		}
	}
	return n, present
}

// modelItems esegue il modello nella transazione e dice cosa è nato e cosa c'era già.
func (s *Server) modelItems(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, m setupModel, par setupParams, lang string) ([]setupItem, error) {
	if m.Persona {
		return s.runPersona(ctx, tx, p, actor, par, lang)
	}
	before, err := takeSnap(ctx, tx)
	if err != nil {
		return nil, err
	}
	out, err := s.runModel(ctx, tx, p, actor, m, lang)
	if err != nil {
		return nil, err
	}
	after, err := takeSnap(ctx, tx)
	if err != nil {
		return nil, err
	}
	items, err := s.buildItems(ctx, tx, actor, m, lang, before, after)
	if err != nil {
		return items, err
	}
	if out.Lean != nil {
		items = append(items, leanItems(ctx, tx, out.Lean)...)
	}
	if out.Regulated != nil {
		items = append(items, regulatedItems(out.Regulated)...)
	}
	if out.DemandProject != nil {
		items = append(items, demandProjectItems(out.DemandProject)...)
	}
	return items, nil
}

// regulatedItems: le voci del modello «SDLC regolato». I tipi di valutazione sono già nell'elenco del
// modello snello solo per quelli suoi: qui ci sono quelli del modello regulated.
func regulatedItems(r *regulated.Result) []setupItem {
	out := make([]setupItem, 0, len(r.Items))
	for _, it := range r.Items {
		st := "present"
		if it.New {
			st = "new"
		}
		out = append(out, setupItem{Kind: it.Kind, Key: it.Key, Name: it.Name, State: st, Detail: it.Detail})
	}
	return out
}

// demandProjectItems: le voci del modello «Dal demand al progetto».
func demandProjectItems(r *demandproject.Result) []setupItem {
	out := make([]setupItem, 0, len(r.Items))
	for _, it := range r.Items {
		st := "present"
		if it.New {
			st = "new"
		}
		out = append(out, setupItem{Kind: it.Kind, Key: it.Key, Name: it.Name, State: st})
	}
	return out
}

// leanItems: tipi di valutazione e nuove versioni dei processi del modello snello.
func leanItems(ctx context.Context, tx pgx.Tx, lean *reviews.LeanResult) []setupItem {
	var out []setupItem
	state := func(list []string, k string) string {
		if slices.Contains(list, k) {
			return "new"
		}
		return "present"
	}
	for _, k := range reviews.LeanTypeKeys() {
		if name, ok := setup.ReviewTypeName(ctx, tx, k); ok {
			out = append(out, setupItem{Kind: "review_type", Key: k, Name: name, State: state(lean.Types, k)})
		}
	}
	for _, k := range reviews.LeanProcesses {
		if name, ok := setup.ProcessName(ctx, tx, k); ok {
			out = append(out, setupItem{Kind: "version", Key: k, Name: name, State: state(lean.Processes, k)})
		}
	}
	return out
}
