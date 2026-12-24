package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/platform/i18n"
)

// Aderenza alla politica: per ogni servizio, i controlli
// che la pipeline riporta davvero (ultimo check_run del branch predefinito) confrontati con quelli che la
// politica richiede per la classe dell'applicazione. Niente viene letto dal repository:
// conta ciò che la pipeline ha dichiarato di eseguire e in quale modalità.
//
// Stato di un servizio:
//   - aderente: ogni controllo richiesto gira in una modalità almeno forte quanto richiesto;
//   - parziale: alcuni girano, gli altri non sono riportati;
//   - fuori politica: un controllo richiesto gira in modalità più debole (o spento), oppure
//     nessuno di quelli richiesti gira;
//   - non in pipeline: nessun esito dei controlli è mai arrivato.

const (
	// StAdherent: ogni controllo richiesto gira in una modalità almeno forte quanto richiesto.
	StAdherent = "adherent"
	// StPartial: alcuni controlli richiesti girano, gli altri non sono riportati.
	StPartial = "partial"
	// StOff: un controllo richiesto gira in modalità più debole, oppure nessuno di quelli richiesti gira.
	StOff = "out_of_policy"
	// StNone: dal servizio non è mai arrivato alcun esito dei controlli.
	StNone = "not_on_pipeline"
)

var statusRank = map[string]int{StAdherent: 0, StPartial: 1, StNone: 2, StOff: 3}

// ControlState è lo stato di un controllo per un servizio.
type ControlState struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Required string `json:"required"`           // off | warn | block
	Observed string `json:"observed,omitempty"` // modalità riportata dalla pipeline; vuoto = non riportato
	Status   string `json:"status"`             // ok | missing | weaker | na
}

// evaluate confronta i controlli riportati con quelli richiesti dalla classe.
func evaluate(def *PolicyDef, class *Class, checks []contract.CheckResult, hasRun bool) (string, []ControlState) {
	idx := def.controlIndex()
	seen := map[string]string{} // controllo → modalità più forte tra quelle riportate
	for _, c := range checks {
		k, ok := idx[strings.ToLower(c.Name)]
		if !ok || c.Outcome == "not_run" {
			continue
		}
		m := c.Mode
		if _, ok := modeRank[m]; !ok {
			m = "warn"
		}
		if cur, ok := seen[k]; !ok || modeRank[m] > modeRank[cur] {
			seen[k] = m
		}
	}
	states := make([]ControlState, 0, len(def.Controls))
	required, met, weaker := 0, 0, 0
	for _, c := range def.Controls {
		st := ControlState{Key: c.Key, Name: c.Name, Required: orOff(class.Modes[c.Key]), Observed: seen[c.Key]}
		switch {
		case st.Required == "off":
			st.Status = "na"
		case hasRun && st.Observed != "" && modeRank[st.Observed] >= modeRank[st.Required]:
			st.Status = "ok"
			required, met = required+1, met+1
		case hasRun && st.Observed != "":
			st.Status = "weaker"
			required, weaker = required+1, weaker+1
		default:
			st.Status = "missing"
			required++
		}
		states = append(states, st)
	}
	switch {
	case !hasRun:
		return StNone, states
	case met == required:
		return StAdherent, states
	case weaker > 0 || met == 0:
		return StOff, states
	}
	return StPartial, states
}

// ServiceAdherence è l'aderenza di un servizio.
type ServiceAdherence struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Repository *string        `json:"repository"`
	Status     string         `json:"status"`
	Controls   []ControlState `json:"controls"`
	Missing    []string       `json:"missing"` // nomi dei controlli richiesti e non rispettati
	LastRun    *time.Time     `json:"last_run"`
	Commit     string         `json:"commit,omitempty"`
}

// AppAdherence è l'aderenza di un'applicazione: lo stato peggiore dei suoi servizi.
type AppAdherence struct {
	ID               string             `json:"id"`
	Key              string             `json:"key"`
	Name             string             `json:"name"`
	Code             *string            `json:"code"`
	Class            string             `json:"class"`
	ClassKey         string             `json:"class_key"`
	Criticality      string             `json:"criticality"`
	CriticalFunction bool               `json:"supports_critical_function"`
	Status           string             `json:"status"`
	Missing          []string           `json:"missing"` // chiavi dei controlli mancanti su almeno un servizio
	Services         []ServiceAdherence `json:"services"`
	Required         []ControlState     `json:"required"` // i controlli richiesti dalla classe, per leggerli senza un servizio
}

type fleetSvc struct {
	ID, Name   string
	Repository *string
	Checks     []contract.CheckResult
	HasRun     bool
	At         *time.Time
	Commit     string
}

type fleetApp struct {
	ID, Key, Name string
	Code          *string
	Attrs         AppAttrs
	Services      []fleetSvc
}

// loadFleet legge le applicazioni (tutte, o quelle indicate) con i servizi e l'ultimo
// check_run di ciascuno. Restituisce anche i servizi senza applicazione.
func loadFleet(ctx context.Context, tx pgx.Tx, exposureField string, only []string) ([]*fleetApp, []fleetSvc, error) {
	q := pipelinesql.New(tx)
	fleet, err := q.FleetApplications(ctx, pipelinesql.FleetApplicationsParams{ExposureField: exposureField, Applications: only})
	if err != nil {
		return nil, nil, err
	}
	var apps []*fleetApp
	byID := map[string]*fleetApp{}
	for _, r := range fleet {
		a := &fleetApp{ID: r.ID, Key: r.Ref, Name: r.Title, Code: r.Code,
			Attrs: AppAttrs{Criticality: r.Criticality, CriticalFunction: r.SupportsCriticalFunction, Data: r.DataClassification, Exposure: r.Exposure}}
		apps = append(apps, a)
		byID[a.ID] = a
	}
	// Conta solo l'ultimo check_run del branch predefinito del repository (quello del
	// connettore, associato al servizio per nome o per repository). Se il branch non è noto,
	// solo i check_run dello stesso commit di un rilascio del servizio: una pipeline di una
	// pull request o di un branch di lavoro non cambia lo stato del servizio. Più workflow sullo
	// stesso commit (esecuzioni diverse) si sommano: i test in uno, l'immagine in un altro.
	services, err := q.FleetServices(ctx, only)
	if err != nil {
		return nil, nil, err
	}
	var orphans []fleetSvc
	for _, r := range services {
		sv := fleetSvc{ID: r.ID, Name: r.Name, Repository: r.Repository, At: r.CheckedAt}
		appID, commit, raw := r.ApplicationElementID, r.Commit, r.Checks
		if commit != nil {
			sv.Commit = *commit
		}
		if sv.At != nil {
			sv.HasRun = true
			if err := json.Unmarshal(raw, &sv.Checks); err != nil {
				return nil, nil, err
			}
		}
		if appID != nil && byID[*appID] != nil {
			byID[*appID].Services = append(byID[*appID].Services, sv)
		} else if appID == nil {
			orphans = append(orphans, sv)
		}
	}
	return apps, orphans, nil
}

func evalService(def *PolicyDef, class *Class, sv fleetSvc) ServiceAdherence {
	st, controls := evaluate(def, class, sv.Checks, sv.HasRun)
	out := ServiceAdherence{ID: sv.ID, Name: sv.Name, Repository: sv.Repository, Status: st, Controls: controls, Missing: []string{}, LastRun: sv.At, Commit: sv.Commit}
	for _, c := range controls {
		if c.Status == "missing" || c.Status == "weaker" {
			out.Missing = append(out.Missing, c.Name)
		}
	}
	return out
}

// aggregate è lo stato di un'applicazione dai suoi servizi.
func aggregate(svcs []ServiceAdherence) string {
	if len(svcs) == 0 {
		return StNone
	}
	worst, none := StAdherent, 0
	for _, s := range svcs {
		if s.Status == StNone {
			none++
			continue
		}
		if statusRank[s.Status] > statusRank[worst] {
			worst = s.Status
		}
	}
	switch {
	case none == len(svcs):
		return StNone
	case none > 0 && worst == StAdherent:
		return StPartial
	}
	return worst
}

func evalApp(def *PolicyDef, a *fleetApp) AppAdherence {
	class := def.ClassOf(a.Attrs)
	out := AppAdherence{ID: a.ID, Key: a.Key, Name: a.Name, Code: a.Code, Class: class.Name, ClassKey: class.Key,
		Criticality: a.Attrs.Criticality, CriticalFunction: a.Attrs.CriticalFunction, Missing: []string{}, Services: []ServiceAdherence{}}
	for _, sv := range a.Services {
		out.Services = append(out.Services, evalService(def, class, sv))
	}
	out.Status = aggregate(out.Services)
	_, out.Required = evaluate(def, class, nil, false)
	out.Required = slices.DeleteFunc(out.Required, func(c ControlState) bool { return c.Required == "off" })
	for _, s := range out.Services {
		for _, c := range s.Controls {
			if (c.Status == "missing" || c.Status == "weaker") && !slices.Contains(out.Missing, c.Key) {
				out.Missing = append(out.Missing, c.Key)
			}
		}
	}
	if len(out.Services) == 0 {
		for _, c := range out.Required {
			out.Missing = append(out.Missing, c.Key)
		}
	}
	return out
}

// Counts conta gli elementi per stato.
type Counts struct {
	Total         int `json:"total"`
	Adherent      int `json:"adherent"`
	Partial       int `json:"partial"`
	OutOfPolicy   int `json:"out_of_policy"`
	NotOnPipeline int `json:"not_on_pipeline"`
}

func (c *Counts) add(st string) {
	c.Total++
	switch st {
	case StAdherent:
		c.Adherent++
	case StPartial:
		c.Partial++
	case StOff:
		c.OutOfPolicy++
	case StNone:
		c.NotOnPipeline++
	}
}

// ControlGap è quanti servizi non rispettano un controllo.
type ControlGap struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Missing int    `json:"missing"` // richiesto e non riportato
	Weaker  int    `json:"weaker"`  // riportato in una modalità più debole
	Ok      int    `json:"ok"`
}

// AssetAdherence è il riepilogo di un asset logico.
type AssetAdherence struct {
	ID           string `json:"id"`
	Key          string `json:"key"`
	Name         string `json:"name"`
	Applications Counts `json:"applications"`
}

// AdherenceOverview è la vista di portafoglio.
type AdherenceOverview struct {
	Configured   bool             `json:"configured"`
	Version      int              `json:"version"`
	Apps         Counts           `json:"apps"`
	Services     Counts           `json:"services"`
	Orphans      int              `json:"unassigned_services"`
	Gaps         []ControlGap     `json:"gaps"`
	Assets       []AssetAdherence `json:"assets"`
	Applications []AppAdherence   `json:"applications"`
	Truncated    bool             `json:"truncated"`
	// Observed: cosa fanno oggi le pipeline, anche senza politica (adherence_observed.go).
	Observed *ObservedPipelines `json:"observed"`
}

// Adherence calcola l'aderenza del portafoglio.
func (s *Service) Adherence(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*AdherenceOverview, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	o := &AdherenceOverview{Gaps: []ControlGap{}, Assets: []AssetAdherence{}, Applications: []AppAdherence{}}
	def, v, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	def = def.in(i18n.Lang(ctx))
	if o.Observed, err = observedPipelines(ctx, tx, actor, def); err != nil {
		return nil, err
	}
	if def == nil {
		return o, nil
	}
	o.Configured, o.Version = true, v
	apps, orphans, err := loadFleet(ctx, tx, def.ExposureField, nil)
	if err != nil {
		return nil, err
	}
	o.Orphans = len(orphans)
	gaps := map[string]*ControlGap{}
	for _, c := range def.Controls {
		gaps[c.Key] = &ControlGap{Key: c.Key, Name: c.Name}
	}
	statusOf := map[string]string{}
	var all []AppAdherence
	for _, a := range apps {
		ev := evalApp(def, a)
		all = append(all, ev)
		statusOf[a.ID] = ev.Status
		o.Apps.add(ev.Status)
		for _, sv := range ev.Services {
			o.Services.add(sv.Status)
			for _, c := range sv.Controls {
				g := gaps[c.Key]
				switch c.Status {
				case "ok":
					g.Ok++
				case "missing":
					g.Missing++
				case "weaker":
					g.Weaker++
				}
			}
		}
	}
	for _, c := range def.Controls {
		o.Gaps = append(o.Gaps, *gaps[c.Key])
	}
	// I peggiori per primi; a parità, per nome.
	slices.SortStableFunc(all, func(a, b AppAdherence) int {
		if d := statusRank[b.Status] - statusRank[a.Status]; d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	o.Applications = all
	// Per asset: le applicazioni che l'asset compone o usa.
	assets, err := pipelinesql.New(tx).AssetApplications(ctx, pipelinesql.AssetApplicationsParams{ComposedOf: architecture.RelComposedOf, Uses: architecture.RelUses})
	if err != nil {
		return nil, err
	}
	for _, r := range assets {
		x, ids := AssetAdherence{ID: r.ID, Key: r.Ref, Name: r.Title}, r.Applications
		for _, id := range ids {
			if st, ok := statusOf[id]; ok {
				x.Applications.add(st)
			}
		}
		if x.Applications.Total > 0 {
			o.Assets = append(o.Assets, x)
		}
	}
	return o, nil
}

// ---------------------------------------------------------------------------
// Fatti per le condizioni dei processi

// RegisterPolicyFacts registra sul motore i fatti dell'aderenza alla politica della pipeline
// (stato, controlli mancanti e loro chiavi) per le condizioni dei processi sulle applicazioni.
func (s *Service) RegisterPolicyFacts(eng *engine.Service) {
	eng.Facts(architecture.AppType, s.policyFacts, "pipeline_adherence", "missing_controls", "missing_controls_list")
	eng.DescribeFacts(architecture.AppType,
		engine.FactInfo{Key: "pipeline_adherence", Name: "Aderenza della pipeline alla politica", Kind: "text",
			Values: []string{StAdherent, StPartial, StOff, StNone}, Example: StAdherent,
			ValueNames: map[string]string{StAdherent: "aderente", StPartial: "parziale", StOff: "fuori politica", StNone: "non in pipeline"}},
		engine.FactInfo{Key: "missing_controls", Name: "Controlli della politica non rispettati", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "missing_controls_list", Name: "Controlli della politica non rispettati (chiavi)", Kind: "text", Example: "secrets"},
	)
}

// sharedPolicy tiene la politica per chi legge i fatti di molte applicazioni di fila.
type sharedPolicy struct{}

// policyFacts: senza una politica salvata i fatti non esistono (le condizioni non li vedono).
func (s *Service) policyFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	def, err := engine.SharedRead(ctx, sharedPolicy{}, func() (*PolicyDef, error) {
		def, _, err := LoadPolicy(ctx, tx)
		return def, err
	})
	if err != nil || def == nil {
		return err
	}
	apps, _, err := loadFleet(ctx, tx, def.ExposureField, []string{el.ID})
	if err != nil || len(apps) == 0 {
		return err
	}
	ev := evalApp(def, apps[0])
	f.Set("pipeline_adherence", ev.Status)
	f.Set("missing_controls", len(ev.Missing))
	if len(ev.Missing) > 0 {
		f.Set("missing_controls_list", deploy.ToAny(ev.Missing)...)
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
