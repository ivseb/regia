package setup

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/continuity"
	"regia/internal/modules/demand"
	"regia/internal/modules/demandproject"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/projects"
	"regia/internal/modules/regulated"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/sectest"
	"regia/internal/modules/setup"
	"regia/internal/modules/testmgmt"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/tenant"
)

type setupBody struct {
	Key, Kind, It, En string
}

type setupModel struct {
	Key       string
	Available bool
	ModulesOn []string
	Catalogs  []string
	Bodies    []setupBody
	// Persona: modello «persona sola / home lab», con i suoi passi (setup_person.go).
	Persona bool
	// Lean: modello «Demand snello, valutazioni nel progetto» (reviews.ApplyLean): dopo le Provision
	// sposta le valutazioni dalla richiesta al progetto e ai work package, con nuove versioni dei processi.
	Lean bool
	// Regulated: modello «SDLC regolato» (regulated.Apply): parte dal modello snello e porta campi, requisiti,
	// questionari, processi, piano documentale e il resto del processo regolato con contenuti d'esempio.
	Regulated bool
	// DemandProject: modello «Dal demand al progetto» (demandproject.Apply): nuove versioni dei processi della
	// richiesta e del progetto, un ruolo, i campi «cosa si chiede», la politica di approvazione della verifica del
	// budget e il documento dei requisiti di business. Include la parte del modello snello (Lean: le valutazioni stanno
	// sul progetto e sui work package, non sulla richiesta). Si applica a qualsiasi organizzazione, una volta sola.
	DemandProject bool
	// BookableBodies: chiavi degli organi (di Bodies) con l'agenda prenotabile.
	BookableBodies []string
}

// SetupCatalogItem: il primo modello è banca/assicurazione; gli altri hanno la struttura ma sono «in arrivo».
var SetupCatalogItem = []setupModel{
	{
		Key: "bank_insurance", Available: true,
		ModulesOn: []string{"demand", "work", "knowledge", "devsecops", "grc", "architecture", "continuity", "testing"},
		Catalogs:  []string{"dora", "nis2"},
		Bodies: []setupBody{
			{"ict_risk", "other", "Comitato rischi ICT", "ICT risk committee"},
			{"info_security", "other", "Comitato sicurezza delle informazioni", "Information security committee"},
			{"architecture", "architecture_board", "Comitato architetture", "Architecture board"},
			{"change_cab", "cab", "Comitato modifiche (CAB)", "Change advisory board (CAB)"},
		},
	},
	{Key: personaKey, Available: true, Persona: true, ModulesOn: personaOn},
	// Valutazioni nel progetto (docs/development/project-assessments.md): la richiesta decide cosa fare e il
	// budget con una stima di massima; sicurezza, architettura e compliance si valutano sul progetto.
	{Key: LeanModelKey, Available: true, Lean: true,
		ModulesOn: []string{"demand", "work", "knowledge", "devsecops", "grc", "architecture", "continuity", "testing"}},
	// SDLC regolato (docs/development/first-setup.md): il processo regolato acceso con contenuti d'esempio generici.
	{Key: regulated.ModelKey, Available: true, Lean: true, Regulated: true,
		ModulesOn: []string{"demand", "work", "knowledge", "devsecops", "grc", "architecture", "continuity", "testing"},
		Bodies: []setupBody{
			{"investment_committee", "investment_committee", "Comitato investimenti", "Investment committee"},
			{"design_authority", "architecture_board", "Design Authority", "Design Authority"},
			{"cab", "cab", "Comitato modifiche (CAB)", "Change advisory board (CAB)"},
			{"emergency_cab", "cab_emergency", "CAB ristretto per le emergenze", "Emergency CAB"},
			{"risk_committee", "risk_committee", "Comitato rischi", "Risk committee"},
		},
		BookableBodies: []string{"design_authority"}},
	// Dal demand al progetto (docs/guide/04-projects.md): la richiesta entra in portafoglio dopo la verifica del
	// budget, da lì nasce il progetto, che parte dal disegno e si avvia solo dentro il budget approvato.
	{Key: demandproject.ModelKey, Available: true, Lean: true, DemandProject: true, ModulesOn: []string{"demand", "work", "knowledge"}},
	{Key: "software_house"},
	{Key: "sme"},
	{Key: "public_sector"},
	{Key: "consultant"},
}

func setupModelByKey(key string) (setupModel, bool) {
	for _, m := range SetupCatalogItem {
		if m.Key == key {
			return m, true
		}
	}
	return setupModel{}, false
}

type provisionFn = func(ctx context.Context, tx pgx.Tx, adminMemberID string) error

// setupProvisioners sono le Provision dei moduli, nello stesso ordine di cmd/regia/tenant.go.
func setupProvisioners() []provisionFn {
	return []provisionFn{demand.ProvisionNew, architecture.Provision, portfolio.Provision, finance.Provision, reviews.Provision,
		work.Provision, projects.Provision, requirements.Provision, risk.Provision, grc.Provision, knowledge.Provision,
		continuity.Provision, testmgmt.Provision, change.Provision, calendar.Provision, changemodel.Provision, sectest.Provision, engine.EnsureRefPrefixes}
}

// existingBody: l'organo che il modello userebbe al posto di crearne uno, se c'è (nome e se è lo stesso nome del modello).
func existingBody(ctx context.Context, tx pgx.Tx, b setupBody) (name string, same bool) {
	if name, err := setup.FirstBodyNamed(ctx, tx, []string{b.It, b.En}); err == nil {
		return name, true
	}
	if b.Kind == "other" {
		return "", false
	}
	if name, err := setup.FirstBodyOfKind(ctx, tx, b.Kind); err == nil {
		return name, false
	}
	return "", false
}

func (b setupBody) name(lang string) string {
	if lang == i18n.En {
		return b.En
	}
	return b.It
}

type setupSnap struct {
	types  map[string]string // chiave → nome
	procs  map[string]string
	bodies map[string]bool // nome
	// bodyKinds: per tipo, il nome del primo organo non archiviato di quel tipo (un modello lo usa invece di crearne un secondo).
	bodyKinds map[string]string
	fws       map[string]bool // chiave
	modules   map[string]bool // moduli spenti
}

func takeSnap(ctx context.Context, tx pgx.Tx) (*setupSnap, error) {
	sn := &setupSnap{types: map[string]string{}, procs: map[string]string{}, bodies: map[string]bool{}, bodyKinds: map[string]string{}, fws: map[string]bool{}, modules: map[string]bool{}}
	if err := setup.TypeNames(ctx, tx, sn.types); err != nil {
		return nil, err
	}
	if err := setup.ProcessNames(ctx, tx, sn.procs); err != nil {
		return nil, err
	}
	names := map[string]string{}
	if err := setup.BodyNames(ctx, tx, names); err != nil {
		return nil, err
	}
	for n := range names {
		sn.bodies[n] = true
	}
	kinds := map[string]string{}
	if err := setup.BodyNamesByKind(ctx, tx, kinds); err != nil {
		return nil, err
	}
	sn.bodyKinds = kinds
	fw := map[string]string{}
	if err := setup.FrameworkNames(ctx, tx, fw); err != nil {
		return nil, err
	}
	for k := range fw {
		sn.fws[k] = true
	}
	off, err := shared.OffModules(ctx, tx)
	if err != nil {
		return nil, err
	}
	for k := range off {
		sn.modules[k] = true
	}
	return sn, nil
}

// runModel porta nel tenant ciò che il modello prevede. Serve sia all'applicazione sia all'anteprima
// (che lo esegue in un punto di salvataggio e lo annulla).
func (s *Server) runModel(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, m setupModel, lang string) (*ModelResult, error) {
	return runModelAs(ctx, tx, p.MemberID, p.MemberID, m, lang, s.GRC.ImportStarter, actor, s.regulatedDeps(), s.demandProjectDeps())
}

// ModelResult dice cosa hanno fatto le parti del modello che lo dicono: il modello snello e quello regulated.
type ModelResult struct {
	Lean          *reviews.LeanResult
	Regulated     *regulated.Result
	DemandProject *demandproject.Result
}

// regulatedDeps sono i servizi che il modello «SDLC regolato» chiama.
func (s *Server) regulatedDeps() regulated.Deps {
	return regulated.Deps{Eng: s.Engine, Reviews: s.Reviews, Req: s.Requirements, Proj: s.Projects, Pdoc: s.DocumentPlan,
		Approvals: s.Approvals, Dso: s.DevSecOps, Tm: s.TestManagement, Sec: s.SecurityTests, Cab: s.ChangeModel, Gov: s.GovernanceService}
}

// demandProjectDeps sono i servizi che il modello «Dal demand al progetto» chiama.
func (s *Server) demandProjectDeps() demandproject.Deps {
	return demandproject.Deps{Eng: s.Engine, Pdoc: s.DocumentPlan, Proj: s.Projects}
}

// LeanModelKey è la chiave del modello «Demand snello, valutazioni nel progetto».
const LeanModelKey = "lean_demand"

// ApplyModelFull è ApplyModel con anche l'esito del modello «SDLC regolato» (nil per gli altri).
func ApplyModelFull(ctx context.Context, tx pgx.Tx, adminMemberID, key string, build func() *Server) (*ModelResult, error) {
	m, ok := setupModelByKey(key)
	if !ok || !m.Available {
		return nil, fmt.Errorf("modello %q inesistente o non disponibile", key)
	}
	if m.Persona {
		return nil, fmt.Errorf("il modello %q ha i suoi passi: si applica dal primo avvio guidato", key)
	}
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return nil, err
	}
	actor := engine.Actor{Permissions: []string{"*"}}
	g := grc.Register(engine.New())
	srv := build()
	before, err := takeSnap(ctx, tx)
	if err != nil {
		return nil, err
	}
	res, err := runModelAs(ctx, tx, adminMemberID, "", m, lang, g.ImportStarter, actor, srv.regulatedDeps(), srv.demandProjectDeps())
	if err != nil {
		return nil, err
	}
	// Lo stesso registro dell'interfaccia: «Cosa è applicato» deve dire che il modello è arrivato anche da qui.
	var items []setupItem
	if cat, err := srv.Engine.Catalog(ctx, tx, actor); err == nil {
		for _, st := range cat.Starters {
			if _, was := before.procs[st.Key]; !was {
				items = append(items, setupItem{Kind: "process", Key: st.Key, State: "new"})
			}
		}
	}
	for _, k := range m.Catalogs {
		if !before.fws[k] {
			items = append(items, setupItem{Kind: "catalog", Key: k, State: "new", Unverified: true})
		}
	}
	for _, b := range m.Bodies {
		if !before.bodies[b.It] && !before.bodies[b.En] {
			items = append(items, setupItem{Kind: "body", Key: b.Key, State: "new"})
		}
	}
	if err := recordModelApplication(ctx, tx, m, adminMemberID, items); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "setup.model.apply", EntityType: "tenant"}, modelApplyCLIPayload{Model: key, CLI: true, Lean: res.Lean}); err != nil {
		return nil, err
	}
	return res, nil
}

type importStarterFn = func(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, publish bool) (*grc.StarterResult, error)

func runModelAs(ctx context.Context, tx pgx.Tx, memberID, actorID string, m setupModel, lang string, importStarter importStarterFn, actor engine.Actor, reg regulated.Deps, dp demandproject.Deps) (*ModelResult, error) {
	for _, prov := range setupProvisioners() {
		if err := prov(ctx, tx, memberID); err != nil {
			return nil, err
		}
	}
	out := &ModelResult{}
	if m.Lean {
		var err error
		if out.Lean, err = reviews.ApplyLean(ctx, tx, actorID); err != nil {
			return nil, err
		}
	}
	// Il modello regolato va dopo la creazione degli organi (le politiche «Chi approva» li citano) e prima
	// della traduzione dei nomi.
	between := func() error {
		var err error
		if m.Regulated {
			if out.Regulated, err = regulated.Apply(ctx, tx, reg, memberID); err != nil {
				return err
			}
		}
		if m.DemandProject {
			out.DemandProject, err = demandproject.Apply(ctx, tx, dp, memberID, lang)
		}
		return err
	}
	if err := runModelRest(ctx, tx, memberID, m, lang, importStarter, actor, between); err != nil {
		return nil, err
	}
	return out, nil
}

func runModelRest(ctx context.Context, tx pgx.Tx, memberID string, m setupModel, lang string, importStarter importStarterFn, actor engine.Actor, between func() error) error {
	for _, key := range m.Catalogs {
		exists, err := setup.FrameworkExists(ctx, tx, key)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := importStarter(ctx, tx, actor, key, true); err != nil {
			return err
		}
	}
	// Norme: DORA vale solo per i modelli che portano il suo catalogo (banca e assicurazione). Per gli
	// altri si spegne lo schema degli incidenti e il parere di conformità del progetto non cita DORA.
	dora := slices.Contains(m.Catalogs, "dora")
	if err := risk.SetDoraApplies(ctx, tx, memberID, dora); err != nil {
		return err
	}
	if !dora {
		if err := setup.RenameProjectComplianceReview(ctx, tx); err != nil {
			return err
		}
	}
	for _, b := range m.Bodies {
		// Un organo con lo stesso nome c'è già; oppure ce n'è uno non archiviato dello stesso tipo (per «altro» non
		// vale: i tipi generici sono organi diversi): il modello usa quello invece di crearne un secondo.
		if name, _ := existingBody(ctx, tx, b); name != "" {
			continue
		}
		id := db.NewID()
		if err := setup.InsertBody(ctx, tx, id, b.name(lang), b.Kind, memberID); err != nil {
			return err
		}
		if err := setup.AddBodyMember(ctx, tx, id, memberID); err != nil {
			return err
		}
		if slices.Contains(m.BookableBodies, b.Key) {
			if err := setup.MakeBodyBookable(ctx, tx, id); err != nil {
				return err
			}
		}
	}
	if between != nil {
		if err := between(); err != nil {
			return err
		}
	}
	for _, mod := range m.ModulesOn {
		if err := setup.EnableModule(ctx, tx, mod, memberID); err != nil {
			return err
		}
	}
	return tenant.Localize(ctx, tx, lang)
}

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
		"document_plan": 9, "approval_policy": 10, "gate_rule": 11, "waiver_class": 12, "change_model": 13, "agenda": 14}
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

func (s *Server) setupModels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (modelList, error) {
		applied, err := setup.AppliedModelKeys(r.Context(), tx)
		if err != nil {
			return modelList{}, err
		}
		out := make([]modelRow, 0, len(SetupCatalogItem))
		for _, m := range SetupCatalogItem {
			out = append(out, modelRow{Key: m.Key, Available: m.Available, Applied: slices.Contains(applied, m.Key)})
		}
		return modelList{Items: out}, nil
	})
}

func (s *Server) setupModelOf(w http.ResponseWriter, r *http.Request) (setupModel, bool) {
	m, ok := setupModelByKey(r.PathValue("key"))
	if !ok {
		s.EngineError(w, r, engine.ErrNotFound)
		return m, false
	}
	if !m.Available {
		s.EngineError(w, r, engine.InvalidCode("validation.setup.model_unavailable", "key", "il modello non è ancora disponibile"))
		return m, false
	}
	return m, true
}

// setupPreview dice cosa farebbe il modello senza lasciare nulla: lo esegue in un punto di salvataggio
// e lo annulla, così l'elenco è quello vero e non una descrizione scritta a parte.
func (s *Server) setupPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	m, ok := s.setupModelOf(w, r)
	if !ok {
		return
	}
	par, ok := setupParamsOf(w, r)
	if !ok {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupPreview, error) {
		ctx := r.Context()
		actor := shared.ActorOf(r, p)
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return nil, err
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = sp.Rollback(ctx) }()
		items, err := s.modelItems(ctx, sp, p, actor, m, par, lang)
		if err != nil {
			return nil, err
		}
		out := &setupPreview{Key: m.Key, Available: true, Items: items}
		out.New, out.Present = countItems(items)
		out.Applied, err = setup.ModelApplied(ctx, sp, m.Key)
		return out, err
	})
}

func (s *Server) setupApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	m, ok := s.setupModelOf(w, r)
	if !ok {
		return
	}
	par, ok := setupParamsOf(w, r)
	if !ok {
		return
	}
	defer s.Modules.Forget(p.TenantID)
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*setupPreview, error) {
		ctx := r.Context()
		actor := shared.ActorOf(r, p)
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return nil, err
		}
		items, err := s.modelItems(ctx, tx, p, actor, m, par, lang)
		if err != nil {
			return nil, err
		}
		if err := recordModelApplication(ctx, tx, m, p.MemberID, items); err != nil {
			return nil, err
		}
		n, present := countItems(items)
		if err := setupAudit(ctx, tx, r, p, "setup.model.apply", modelApplyPayload{Model: m.Key, New: n, Present: present}); err != nil {
			return nil, err
		}
		return &setupPreview{Key: m.Key, Available: true, Items: items, New: n, Present: present, Applied: true}, nil
	})
}

// recordModelApplication registra in «Cosa è applicato» che il modello è stato applicato e cosa ha portato
// (processi, cataloghi, organi nuovi): serve a ogni canale (interfaccia, riga di comando), così la pagina
// non dice «nessun modello» a un'organizzazione nata da un modello.
func recordModelApplication(ctx context.Context, tx pgx.Tx, m setupModel, memberID string, items []setupItem) error {
	by := sqlval.OptionalString(memberID)
	rec := func(kind, key string, unverified bool) error {
		return setup.RecordApplied(ctx, tx, m.Key, kind, key, by, unverified)
	}
	if err := rec("model", m.Key, false); err != nil {
		return err
	}
	for _, it := range items {
		if slices.Contains([]string{"process", "catalog", "body"}, it.Kind) && !m.Persona && it.State == "new" {
			if err := rec(it.Kind, it.Key, it.Unverified); err != nil {
				return err
			}
		}
	}
	return nil
}
