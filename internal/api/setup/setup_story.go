package setup

import (
	"context"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects"
	"regia/internal/modules/setup"
	"regia/internal/platform/i18n"
)

// Il racconto di come si lavorerà, accanto all'elenco delle voci: per ogni lavoro il percorso, chi approva, chi dà un
// parere e che cosa si scrive. Si legge dalla configurazione vera dell'organizzazione, dopo che la scelta l'ha preparata
// (nell'anteprima, dentro il punto di salvataggio), così non può dire una cosa diversa da ciò che c'è.

type setupStory struct {
	Chapters []storyChapter `json:"chapters"`
	// Bodies: comitati dove siede solo chi prepara l'organizzazione. Offices: uffici che danno pareri e sono vuoti.
	Bodies  []string `json:"bodies"`
	Offices []string `json:"offices"`
}

type storyChapter struct {
	Key  string       `json:"key"` // request | project | release | incident | risk | work
	Path []storyPhase `json:"path"`
	// Side: fasi fuori dal percorso (sospesa, respinta…).
	Side []string `json:"side"`
	// Stages: gli stati dell'elemento, quando il percorso mostrato è quello del modello di piano.
	Stages    []string               `json:"stages"`
	Approval  *approval.PolicyDetail `json:"approval,omitempty"`
	Opinions  []storyOpinion         `json:"opinions"`
	Fields    []string               `json:"fields"`
	Documents []storyConditioned     `json:"documents"`
	Variants  []storyVariant         `json:"variants"`
	Gates     []storyGate            `json:"gates"`
	Facts     []engine.FactInfo      `json:"facts"` // i dati citati dalle condizioni, per scriverle a parole
}

type storyPhase struct {
	Name string `json:"name"`
	// Approval: in questa fase qualcuno deve approvare.
	Approval bool   `json:"approval,omitempty"`
	stage    string // il nome con cui la citano le politiche
}

type storyConditioned struct {
	Name string `json:"name"`
	When string `json:"when"` // vuota = sempre
}

// storyOpinion è un ufficio con le valutazioni che gli arrivano.
type storyOpinion struct {
	Unit    string             `json:"unit"`
	Reviews []storyConditioned `json:"reviews"`
}

// storyVariant è un altro percorso dello stesso tipo, per gli elementi che soddisfano la condizione.
type storyVariant struct {
	Name string   `json:"name"`
	When string   `json:"when"`
	Path []string `json:"path"`
}

type storyGate struct {
	Environment string `json:"environment"`
	Mode        string `json:"mode"` // block | warn
	Rules       int    `json:"rules"`
}

// storyTopic dice quale tipo di elemento racconta un capitolo, quale modulo lo tiene acceso e chi ne decide l'iter.
type storyTopic struct {
	key, typeKey, module string
	area                 string // area della politica di approvazione; vuota = quella della fase con approvazione
}

var storyTopics = []storyTopic{
	{key: "request", typeKey: "business_request", module: "demand"},
	{key: "project", typeKey: "project", module: "projects", area: approval.AreaProjectGate},
	{key: "release", typeKey: "change", module: "devsecops"},
	{key: "incident", typeKey: "incident", module: "grc"},
	{key: "risk", typeKey: "risk", module: "grc", area: approval.AreaRisk},
}

// storyteller tiene ciò che i capitoli leggono una volta sola.
type storyteller struct {
	s       *Server
	tx      pgx.Tx
	actor   engine.Actor
	procs   []engine.ProcessInfo
	lang    string                 // lingua in cui si leggono le fasi
	offices map[string]storyOffice // tipo di valutazione → ufficio
}

type storyOffice struct{ review, unit string }

// story racconta la configurazione dell'organizzazione attiva.
func (s *Server) story(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*setupStory, error) {
	// Come l'elenco delle voci: chi prepara l'organizzazione la vede per intero.
	actor.Permissions = append(slices.Clone(actor.Permissions), engine.PermProcessAdmin, "tenant.admin", "element.read")
	off, err := shared.OffModules(ctx, tx)
	if err != nil {
		return nil, err
	}
	t := &storyteller{s: s, tx: tx, actor: actor, lang: i18n.Lang(ctx), offices: map[string]storyOffice{}}
	if t.procs, err = s.Engine.ListProcesses(ctx, tx, actor); err != nil {
		return nil, err
	}
	out := &setupStory{Chapters: []storyChapter{}, Bodies: []string{}, Offices: []string{}}
	// Senza richieste il lavoro è quello del team: gli altri percorsi restano pronti ma nessuno li ha chiesti.
	topics := storyTopics
	if off["demand"] {
		topics = []storyTopic{{key: "work", typeKey: "task", module: "work"}}
	} else if out.Offices, err = t.readOffices(ctx); err != nil {
		return nil, err
	}
	for _, topic := range topics {
		if off[topic.module] {
			continue
		}
		c, err := t.chapter(ctx, topic)
		if err != nil {
			return nil, err
		}
		if c != nil {
			out.Chapters = append(out.Chapters, *c)
		}
	}
	bodies, err := setup.UnstaffedBodies(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Bodies = append(out.Bodies, bodies...)
	return out, nil
}

// readOffices ricorda a chi va ogni valutazione e restituisce i pareri che nessuno può ancora dare: senza un'unità, o con
// un'unità senza persone.
func (t *storyteller) readOffices(ctx context.Context) ([]string, error) {
	types, err := t.s.Reviews.Types(ctx, t.tx, t.actor)
	if err != nil {
		return nil, err
	}
	empty := []string{}
	for _, rt := range types {
		if rt.Archived {
			continue
		}
		t.offices[rt.Key] = storyOffice{review: rt.Name, unit: rt.Unit}
		if rt.UnitMembers == 0 && !slices.Contains(empty, rt.Unit) {
			empty = append(empty, rt.Unit)
		}
	}
	slices.Sort(empty)
	return empty, nil
}

// flows dà i percorsi in uso del tipo: prima quello che vale per tutti, poi quelli con una condizione.
func (t *storyteller) flows(typeKey string) (main *engine.ProcessInfo, others []engine.ProcessInfo) {
	for i, p := range t.procs {
		if p.Archived || p.TypeKey != typeKey {
			continue
		}
		if p.AppliesWhen == "" && main == nil {
			main = &t.procs[i]
		} else if p.AppliesWhen != "" {
			others = append(others, p)
		}
	}
	return main, others
}

func (t *storyteller) chapter(ctx context.Context, topic storyTopic) (*storyChapter, error) {
	main, others := t.flows(topic.typeKey)
	if main == nil {
		return nil, nil
	}
	p, err := t.s.Engine.GetProcess(ctx, t.tx, t.actor, main.Key)
	if err != nil || p.Current == nil {
		return nil, err
	}
	c := &storyChapter{Key: topic.key, Path: []storyPhase{}, Side: []string{}, Stages: []string{}, Opinions: t.opinions(p.Current),
		Fields: []string{}, Documents: []storyConditioned{}, Variants: []storyVariant{}, Gates: []storyGate{}, Facts: []engine.FactInfo{}}
	c.addPhases(p.Current, t.lang)
	for _, o := range others {
		if err := t.addVariant(ctx, c, o); err != nil {
			return nil, err
		}
	}
	fields, err := t.s.Engine.TypeFields(ctx, t.tx, topic.typeKey)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		c.Fields = append(c.Fields, f.Name)
	}
	if topic.key == "project" {
		if err := t.addPlan(ctx, c); err != nil {
			return nil, err
		}
	}
	if topic.key == "release" {
		if err := t.addGates(ctx, c); err != nil {
			return nil, err
		}
	}
	if err := t.addApproval(ctx, c, topic); err != nil {
		return nil, err
	}
	return c, t.addFacts(ctx, c, topic.typeKey)
}

// phaseLabel è il nome della fase nella lingua di chi legge.
func phaseLabel(ph engine.Phase, lang string) string {
	if name := ph.Labels[lang]; name != "" {
		return name
	}
	return ph.Name
}

func (c *storyChapter) addPhases(w *engine.Workflow, lang string) {
	approved := map[string]bool{}
	for _, tr := range w.Transitions {
		if tr.Approval != "" {
			approved[tr.To] = true
		}
	}
	for _, ph := range w.Phases {
		if ph.OffPath {
			c.Side = append(c.Side, phaseLabel(ph, lang))
		} else {
			c.Path = append(c.Path, storyPhase{Name: phaseLabel(ph, lang), Approval: approved[ph.Name], stage: ph.Name})
		}
	}
}

func (t *storyteller) addVariant(ctx context.Context, c *storyChapter, p engine.ProcessInfo) error {
	full, err := t.s.Engine.GetProcess(ctx, t.tx, t.actor, p.Key)
	if err != nil || full.Current == nil {
		return err
	}
	v := storyVariant{Name: p.Name, When: p.AppliesWhen, Path: []string{}}
	for _, ph := range full.Current.Phases {
		if !ph.OffPath {
			v.Path = append(v.Path, phaseLabel(ph, t.lang))
		}
	}
	c.Variants = append(c.Variants, v)
	return nil
}

// opinions raccoglie per ufficio le valutazioni che le regole del percorso aprono.
func (t *storyteller) opinions(w *engine.Workflow) []storyOpinion {
	out := []storyOpinion{}
	seen := map[string]bool{}
	for _, r := range w.Rules {
		for _, a := range r.Actions {
			office, ok := t.offices[a.Ref]
			if a.Kind != "open_review" || !ok || seen[a.Ref] {
				continue
			}
			seen[a.Ref] = true
			at := slices.IndexFunc(out, func(o storyOpinion) bool { return o.Unit == office.unit })
			if at < 0 {
				out, at = append(out, storyOpinion{Unit: office.unit}), len(out)
			}
			when := r.When
			if when == "" {
				when = a.When
			}
			out[at].Reviews = append(out[at].Reviews, storyConditioned{Name: office.review, When: when})
		}
	}
	return out
}

// addPlan mostra le fasi del piano predefinito al posto degli stati del progetto, e i documenti che il piano richiede.
func (t *storyteller) addPlan(ctx context.Context, c *storyChapter) error {
	st, err := t.s.Projects.GetSettings(ctx, t.tx)
	if err != nil {
		return err
	}
	templates, err := t.s.Projects.PlanTemplates(ctx, t.tx, t.actor)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(templates, func(p projects.PlanTemplate) bool { return p.Key == st.DefaultTemplate })
	if at >= 0 && len(templates[at].Phases) > 0 {
		for _, ph := range c.Path {
			c.Stages = append(c.Stages, ph.Name)
		}
		c.Path = make([]storyPhase, len(templates[at].Phases))
		for i, ph := range templates[at].Phases {
			c.Path[i] = storyPhase{Name: ph.Name, Approval: ph.Gate}
		}
	}
	docs, err := t.s.DocumentPlan.Config(ctx, t.tx, t.actor)
	if err != nil {
		return err
	}
	for _, r := range docs.Rows {
		if !r.Archived {
			c.Documents = append(c.Documents, storyConditioned{Name: r.Name, When: r.Condition})
		}
	}
	return nil
}

// addGates dice quanti controlli ha ogni ambiente prima di un rilascio.
func (t *storyteller) addGates(ctx context.Context, c *storyChapter) error {
	cfg, err := t.s.DevSecOps.GateConfig(ctx, t.tx, t.actor)
	if err != nil {
		return err
	}
	for _, p := range cfg.Policies {
		n := 0
		for _, r := range p.Rules {
			if r.Enabled {
				n++
			}
		}
		if n > 0 && p.Mode != "off" {
			c.Gates = append(c.Gates, storyGate{Environment: p.Environment, Mode: p.Mode, Rules: n})
		}
	}
	return nil
}

// addApproval aggiunge chi approva: la politica dell'area, oppure quella della fase del percorso che chiede approvazione.
func (t *storyteller) addApproval(ctx context.Context, c *storyChapter, topic storyTopic) error {
	if topic.key == "project" && !slices.ContainsFunc(c.Path, func(ph storyPhase) bool { return ph.Approval }) {
		return nil // un piano senza cancelli non chiede firme
	}
	list, err := t.s.Approvals.Policies(ctx, t.tx, t.actor, approval.PolicyFilter{Area: topic.area})
	if err != nil {
		return err
	}
	gated := func(p approval.PolicySummary) bool {
		return p.Type == topic.typeKey && slices.ContainsFunc(c.Path, func(ph storyPhase) bool {
			return ph.Approval && strings.EqualFold(ph.stage, p.Stage)
		})
	}
	for _, p := range list {
		if topic.area == "" && !gated(p) {
			continue
		}
		c.Approval, err = t.s.Approvals.PolicyByID(ctx, t.tx, t.actor, p.ID)
		return err
	}
	return nil
}

// conditions elenca le condizioni scritte nel capitolo.
func (c *storyChapter) conditions() []string {
	var used []string
	for _, v := range c.Variants {
		used = append(used, v.When)
	}
	for _, d := range c.Documents {
		used = append(used, d.When)
	}
	for _, o := range c.Opinions {
		for _, r := range o.Reviews {
			used = append(used, r.When)
		}
	}
	if c.Approval != nil {
		for _, r := range c.Approval.Rules.Rules {
			used = append(used, r.When.If)
		}
	}
	return used
}

// addFacts porta i nomi dei soli dati citati dalle condizioni del capitolo. Alcune valutazioni si aprono sulle
// applicazioni toccate: i dati che il tipo del capitolo non ha si cercano lì.
func (t *storyteller) addFacts(ctx context.Context, c *storyChapter, typeKey string) error {
	all := strings.Join(c.conditions(), " ")
	if strings.TrimSpace(all) == "" {
		return nil
	}
	for _, key := range []string{typeKey, "application"} {
		facts, err := t.s.Engine.FactsOfType(ctx, t.tx, t.actor, key)
		if err != nil {
			return err
		}
		for _, f := range facts {
			known := slices.ContainsFunc(c.Facts, func(o engine.FactInfo) bool { return o.Key == f.Key })
			if !known && strings.Contains(all, f.Key+":") {
				c.Facts = append(c.Facts, engine.FactInfo{Key: f.Key, Name: f.Name, Kind: f.Kind, ValueNames: f.ValueNames})
			}
		}
	}
	return nil
}
