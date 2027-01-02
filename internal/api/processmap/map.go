package processmap

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/processmap"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
)

// Mappa d'insieme dei processi: sola lettura, per tutti.
//
//	GET /api/v1/process-map   per ogni processo pubblicato: fasi in fila e, agganciati alle fasi,
//	                              team coinvolti, valutazioni aperte da regole, approvazioni, gate e azioni.
//
// Legge le versioni pubblicate (process_versions.definition), i tipi di valutazione e le politiche di
// approvazione: non scrive nulla e non porta in giro altro che nomi e condizioni.
func (s *Server) mapRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/process-map", shared.Authed(shared.InternalOnly(s.mappaProcessi)))
}

// mapItem è qualcosa che si aggancia a una fase della mappa.
type mapItem struct {
	// Kind: review | approval | gate | action.
	Kind string `json:"kind"`
	// Key: tipo di valutazione, chiave del gate, tipo di azione o fase dell'approvazione.
	Key  string `json:"key"`
	Name string `json:"name"`
	// On: quando scatta rispetto alla fase: create | enter | exit | transition.
	On string `json:"on"`
	// When: condizione (testo grezzo; l'interfaccia la riscrive in parole).
	When string `json:"when,omitempty"`
	// Scope: per le valutazioni, request | impact.
	Scope string `json:"scope,omitempty"`
	// Team: team valutatore o gruppo coinvolto.
	Team string `json:"team,omitempty"`
	// Role: per «assegna un ruolo», il ruolo (prima la chiave, poi il nome: lo mette loadMappa).
	Role      string `json:"role,omitempty"`
	Mandatory bool   `json:"mandatory,omitempty"`
	// Rule: chiave della regola che lo produce (apre l'editor del processo su quella regola).
	Rule string `json:"rule,omitempty"`
	// Steps: per le approvazioni, i passi in sequenza (ogni passo: chi approva).
	Steps [][]string `json:"steps,omitempty"`
	// Missing: la configurazione a cui rimanda non esiste più (tipo di valutazione archiviato, politica assente…).
	Missing bool `json:"missing,omitempty"`
}

type mapPhase struct {
	Name     string    `json:"name"`
	Category string    `json:"category"`
	OffPath  bool      `json:"off_path,omitempty"`
	Initial  bool      `json:"initial,omitempty"`
	Items    []mapItem `json:"items"`
}

type mapLink struct {
	// Kind: review | epic.
	Kind  string `json:"kind"`
	Scope string `json:"scope,omitempty"`
	Phase string `json:"phase"`
}

type mapProcess struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	TypeKey     string     `json:"type_key"`
	TypeName    string     `json:"type_name"`
	Version     int        `json:"version"`
	AppliesWhen string     `json:"applies_when,omitempty"`
	Phases      []mapPhase `json:"phases"`
	Teams       []string   `json:"teams"`
	Links       []mapLink  `json:"links"`
	// Facts: nomi dei dati usati nelle condizioni (chiave → nome), per scriverle in parole.
	Facts map[string]string `json:"facts,omitempty"`
	// ValueNames: nomi dei valori che sono codici, per gli stessi dati (chiave → valore → nome).
	ValueNames map[string]map[string]string `json:"value_names,omitempty"`
}

type mapOut struct {
	Processes []mapProcess `json:"processes"`
	// Unpublished: processi che esistono ma non hanno una versione pubblicata (non governano nessun elemento).
	Unpublished []mapUnpublished `json:"unpublished"`
}

type mapUnpublished = processmap.Unpublished

// mapProcRow è una riga letta dal database: il processo con la sua versione pubblicata.
type mapProcRow = processmap.ProcessRow

type mapReviewType = processmap.ReviewType

type mapPolicy struct {
	Steps [][]string
}

// buildMap trasforma le definizioni pubblicate in mappa. Funzione pura (testabile senza database).
// policies è indicizzata da «tipo|fase» in minuscolo, con «|fase» per le politiche valide per tutti i tipi.
func buildMap(rows []mapProcRow, reviews map[string]mapReviewType, policies map[string]mapPolicy) []mapProcess {
	out := []mapProcess{}
	for _, r := range rows {
		var w engine.Workflow
		if json.Unmarshal(r.Definition, &w) != nil {
			continue
		}
		b := newProcessBuilder(r, w)
		b.addRuleItems(w, reviews)
		b.addTransitionItems(w, r.TypeKey, policies)
		out = append(out, b.p)
	}
	return out
}

// processBuilder accumula fasi e voci di un processo e tiene l'elenco dei team senza doppioni.
type processBuilder struct {
	p        mapProcess
	idx      map[string]int
	teamSeen map[string]bool
}

// newProcessBuilder prepara il processo con le sue fasi, ancora senza voci.
func newProcessBuilder(r mapProcRow, w engine.Workflow) *processBuilder {
	b := &processBuilder{idx: map[string]int{}, teamSeen: map[string]bool{}}
	b.p = mapProcess{Key: r.Key, Name: r.Name, TypeKey: r.TypeKey, TypeName: r.TypeName, Version: r.Version,
		AppliesWhen: r.AppliesWhen, Phases: []mapPhase{}, Teams: []string{}, Links: []mapLink{}}
	for _, ph := range w.Phases {
		b.idx[ph.Name] = len(b.p.Phases)
		b.p.Phases = append(b.p.Phases, mapPhase{Name: ph.Name, Category: ph.Category, OffPath: ph.OffPath,
			Initial: ph.Name == w.Initial, Items: []mapItem{}})
	}
	return b
}

// add mette la voce nella fase indicata (se esiste) e registra il suo team.
func (b *processBuilder) add(phase string, it mapItem) {
	i, ok := b.idx[phase]
	if !ok {
		return
	}
	b.p.Phases[i].Items = append(b.p.Phases[i].Items, it)
	if it.Team != "" && !b.teamSeen[it.Team] {
		b.teamSeen[it.Team] = true
		b.p.Teams = append(b.p.Teams, it.Team)
	}
}

// addRuleItems aggiunge le azioni delle regole: «create» sulla fase iniziale, «enter:X» / «exit:X» sulla fase X.
func (b *processBuilder) addRuleItems(w engine.Workflow, reviews map[string]mapReviewType) {
	for _, rule := range w.Rules {
		on, phase := "create", w.Initial
		if k, ph, ok := strings.Cut(rule.On, ":"); ok {
			on, phase = k, ph
		}
		for _, a := range rule.Actions {
			it := mapItem{Kind: "action", Key: a.Kind, Name: rule.Name, On: on, When: joinWhen(rule.When, a.When), Rule: rule.Key}
			switch a.Kind {
			case "open_review":
				rt, ok := reviews[a.Ref]
				it.Kind, it.Key = "review", a.Ref
				it.Name, it.Team, it.Scope, it.Mandatory = rt.Name, rt.Team, rt.Scope, rt.Mandatory
				if !ok || rt.Archived {
					it.Missing = true
					it.Name = a.Ref
				}
				b.p.Links = append(b.p.Links, mapLink{Kind: "review", Scope: rt.Scope, Phase: phase})
			case "create_epic":
				b.p.Links = append(b.p.Links, mapLink{Kind: "epic", Phase: phase})
			case "assign_role":
				it.Team = a.Group
				it.Role = a.Role
			}
			b.add(phase, it)
		}
	}
}

// addTransitionItems aggancia gate e approvazioni alla fase di arrivo delle transizioni.
func (b *processBuilder) addTransitionItems(w engine.Workflow, typeKey string, policies map[string]mapPolicy) {
	for _, tr := range w.Transitions {
		i, ok := b.idx[tr.To]
		if !ok {
			continue
		}
		for _, gk := range tr.Gates {
			g := engine.Gate{Key: gk, Name: gk}
			for _, x := range w.Gates {
				if x.Key == gk {
					g = x
				}
			}
			if hasItem(b.p.Phases[i].Items, "gate", g.Key) {
				continue
			}
			b.add(tr.To, mapItem{Kind: "gate", Key: g.Key, Name: g.Name, On: "transition", When: g.Condition})
		}
		if tr.Approval != "" && !hasItem(b.p.Phases[i].Items, "approval", tr.To) {
			it := mapItem{Kind: "approval", Key: tr.To, Name: tr.To, On: "transition", When: tr.When}
			pol, ok := policies[strings.ToLower(typeKey+"|"+tr.To)]
			if !ok {
				pol, ok = policies[strings.ToLower("|"+tr.To)]
			}
			if ok {
				it.Steps = pol.Steps
			} else {
				it.Missing = true
			}
			b.add(tr.To, it)
		}
	}
}

func joinWhen(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return "(" + a + ") + (" + b + ")"
}

func hasItem(items []mapItem, kind, key string) bool {
	for _, i := range items {
		if i.Kind == kind && i.Key == key {
			return true
		}
	}
	return false
}

// mappaProcessi restituisce la mappa dei processi pubblicati dell'organizzazione, con fasi, revisioni, politiche attive, nomi di organi e ruoli e i nomi dei dati usati dalle condizioni.
// Serve un'organizzazione attiva.
func (s *Server) mappaProcessi(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if p.TenantID == "" {
		shared.WriteProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*mapOut, error) {
		out, err := LoadMap(r.Context(), tx)
		if err != nil {
			return nil, err
		}
		// I nomi dei dati delle condizioni («Unità richiedente è presente», non «Unita»): chi non li può leggere
		// vede la chiave resa leggibile, come prima.
		names := &factNames{s: s, ctx: shared.LangCtx(r.Context(), tx, p), tx: tx, actor: shared.ActorOf(r, p), byType: map[string]typeNames{}}
		for i := range out.Processes {
			names.fill(&out.Processes[i])
		}
		return out, nil
	})
}

// typeNames sono i nomi dei dati di un tipo e dei loro valori.
type typeNames struct {
	facts  map[string]string
	values map[string]map[string]string
}

// factNames tiene i nomi già letti: più processi dello stesso tipo li chiedono una volta sola.
type factNames struct {
	s      *Server
	ctx    context.Context
	tx     pgx.Tx
	actor  engine.Actor
	byType map[string]typeNames
}

func (n *factNames) of(typeKey string) typeNames {
	if t, ok := n.byType[typeKey]; ok {
		return t
	}
	var t typeNames
	if facts, _, err := n.s.Engine.TypeFacts(n.ctx, n.tx, n.actor, typeKey); err == nil {
		t = typeNames{facts: map[string]string{}, values: map[string]map[string]string{}}
		for _, f := range facts {
			t.facts[f.Key] = f.Name
			if len(f.ValueNames) > 0 {
				t.values[f.Key] = f.ValueNames
			}
		}
	}
	n.byType[typeKey] = t
	return t
}

// fill dà al processo i nomi dei dati del suo tipo e, per le valutazioni che apre su ogni applicazione toccata, di ciò
// su cui si aprono: la loro condizione parla dell'applicazione, non del progetto o della richiesta.
func (n *factNames) fill(p *mapProcess) {
	own := n.of(p.TypeKey)
	p.Facts, p.ValueNames = own.facts, own.values
	for _, l := range p.Links {
		if p.Facts == nil || l.Kind != "review" || (l.Scope != reviews.ScopeImpact && l.Scope != reviews.ScopeWorkPackage) {
			continue
		}
		reached := n.of(l.Scope)
		p.Facts, p.ValueNames = withMissing(p.Facts, reached.facts), withMissing(p.ValueNames, reached.values)
	}
}

// withMissing aggiunge a una copia di base le voci che non ha.
func withMissing[V any](base, more map[string]V) map[string]V {
	out := maps.Clone(more)
	if out == nil {
		out = map[string]V{}
	}
	maps.Copy(out, base)
	return out
}

// LoadMap compone la mappa dei processi pubblicati con le revisioni e le politiche attive, risolvendo i nomi di organi e ruoli.
func LoadMap(ctx context.Context, tx pgx.Tx) (*mapOut, error) {
	procs, err := processmap.PublishedProcesses(ctx, tx)
	if err != nil {
		return nil, err
	}
	reviews, err := processmap.ReviewTypes(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Le politiche possono indicare l'organo preciso per id: si mostra il suo nome.
	bodyNames, err := processmap.BodyNames(ctx, tx)
	if err != nil {
		return nil, err
	}
	policyRows, err := processmap.ActivePolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	policies := policiesOf(policyRows, bodyNames)
	out := &mapOut{Processes: buildMap(procs, reviews, policies)}
	// I ruoli assegnati dalle regole si mostrano col nome, non con la chiave.
	roleNames, err := processmap.RoleNames(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, p := range out.Processes {
		for _, ph := range p.Phases {
			for i := range ph.Items {
				if n := roleNames[ph.Items[i].Role]; n != "" {
					ph.Items[i].Role = n
				}
			}
		}
	}
	out.Unpublished, err = processmap.UnpublishedProcesses(ctx, tx)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// policiesOf riduce le politiche attive ai passi di approvazione, indicizzati da «tipo|fase» in minuscolo.
func policiesOf(rows []processmap.PolicyRow, bodyNames map[string]string) map[string]mapPolicy {
	policies := map[string]mapPolicy{}
	for _, row := range rows {
		var pol struct {
			Rules []struct {
				Steps []struct {
					Approvers []struct{ Role, Body, Member string } `json:"approvers"`
				} `json:"steps"`
			} `json:"rules"`
		}
		key := strings.ToLower(row.TypeKey + "|" + row.Stage)
		if json.Unmarshal(row.Rules, &pol) != nil || len(pol.Rules) == 0 {
			policies[key] = mapPolicy{}
			continue
		}
		// Si mostra la prima regola con passi: è quella che dice chi approva di norma.
		var steps [][]string
		for _, st := range pol.Rules[0].Steps {
			var who []string
			for _, a := range st.Approvers {
				switch {
				case a.Role != "":
					who = append(who, a.Role)
				case bodyNames[a.Body] != "":
					who = append(who, bodyNames[a.Body])
				case a.Body != "":
					who = append(who, a.Body)
				case a.Member != "":
					who = append(who, "member")
				}
			}
			steps = append(steps, who)
		}
		policies[key] = mapPolicy{Steps: steps}
	}
	return policies
}
