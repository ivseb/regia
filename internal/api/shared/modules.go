package shared

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/tenant"
)

// Module è un modulo del prodotto che il tenant può accendere o spegnere.
type Module struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Spegnendolo: cosa non si vede e non si raggiunge più.
	Effect string `json:"effect"`
	// prefissi di /api/v1/ che appartengono al modulo
	prefixes []string
}

// Le chiavi devono coincidere con web/src/modules.ts.
var ModuleDefs = []Module{
	{Key: "discovery", Name: "Discovery", Description: "Domande, incontri e documento condiviso prima del Demand.", Effect: "Le Discovery restano salvate. Demand e progetti pubblicati proseguono il loro iter.", prefixes: []string{"discovery"}},
	{
		Key: "demand", Name: "Demand e portafoglio",
		Description: "Richieste, valutazioni, graduatoria, roadmap, cruscotto, governance, finanza e portale dei richiedenti.",
		Effect:      "Spariscono richieste, cruscotto, roadmap, graduatoria, governance, finanza e portale.",
		prefixes:    []string{"demand", "portfolio", "scorecards", "governance", "finance", "portal", "report", "status-reports", "dashboard", "reviews", "review-config", "impacts"},
	},
	{
		Key: "projects", Name: "Progetti",
		Description: "Progetti sopra le epiche: piano del PM con fasi, work package agili, a cascata o del fornitore, milestone e Panoramica.",
		Effect:      "Spariscono progetti, piani e Panoramica.",
		prefixes:    []string{"projects", "plan-items", "plan-phases", "plan-baselines", "change-requests", "progress-claims", "deliverables", "programs", "project-reports"},
	},
	{
		Key: "work", Name: "Work e delivery",
		Description: "Board dei team, backlog e sprint, il mio lavoro, team e capacità.",
		Effect:      "Spariscono board, backlog, il mio lavoro, i team e anche il timesheet.",
		prefixes:    []string{"work"},
	},
	{
		Key: "timesheet", Name: "Timesheet",
		Description: "Ore lavorate su ogni attività, settimana da inviare e approvare, report delle ore. Ha bisogno di «Work e delivery».",
		Effect:      "Spariscono timesheet, report delle ore, «Registra ore» e i grafici sulle ore. Team, assenze e capacità restano; le ore già registrate si conservano.",
	},
	{
		Key: "knowledge", Name: "Knowledge",
		Description: "Spazi di documentazione, pagine, documenti controllati e conferme di lettura.",
		Effect:      "Spariscono i documenti.",
		prefixes:    []string{"kb"},
	},
	{
		Key: "devsecops", Name: "DevSecOps",
		Description: "Rilasci, vulnerabilità, metriche di consegna, aderenza della pipeline, connettori GitHub, GitLab e Gitea.",
		Effect:      "Spariscono pannello, vulnerabilità, metriche e aderenza, e Regia smette di ricevere i dati delle pipeline.",
		prefixes:    []string{"devsecops", "suppliers", "supplier-assignments", "supplier-portal", "security-tests"},
	},
	{
		Key: "grc", Name: "Conformità, rischi e incidenti",
		Description: "Cataloghi normativi, controlli ed evidenze, rischi, fornitori ICT, incidenti e notifiche alle autorità.",
		Effect:      "Spariscono conformità, rischi e incidenti.",
		prefixes:    []string{"grc", "risk", "risks", "risks.csv", "risk-config", "ict", "incidents", "regulatory-notifications", "privacy"},
	},
	{
		Key: "architecture", Name: "Architettura",
		Description: "Mappa delle applicazioni, capability, dipendenze, razionalizzazione e diagrammi.",
		Effect:      "Spariscono mappa, capability e diagrammi. Il catalogo delle applicazioni e degli asset resta in lettura, perché lo usano le altre aree.",
		prefixes:    []string{"architecture", "external-services"},
	},
	{
		Key: "continuity", Name: "Continuità operativa",
		Description: "BIA delle capability, RTO e RPO richiesti contro dichiarati, incoerenze lungo le dipendenze, piani di continuità e test di resilienza.",
		Effect:      "Spariscono la scheda Continuità, il livello sulla mappa e i blocchi nelle applicazioni. BIA e test restano come elementi.",
		prefixes:    []string{"continuity"},
	},
	{
		Key: "testing", Name: "Gestione dei test",
		Description: "Piano dei test con casi, passi e cartelle, cicli su versione e ambiente, esecuzione passo per passo, bug dai passi, test automatici da JUnit e migrazione da ALM.",
		Effect:      "Spariscono il piano dei test, i cicli e l'esecuzione. I casi restano come elementi; la certificazione e il gate continuano a leggere i risultati già registrati.",
		prefixes:    []string{"testing"},
	},
}

// sharedPrefixes sono le aree che servono a più moduli: rispondono finché almeno uno è acceso. Le
// valutazioni, per esempio, fermano anche progetti e work package: se sparissero con la domanda,
// quei controlli non si potrebbero più superare. Il primo modulo è quello del menu. La chiave è il primo
// pezzo del percorso o, quando solo una parte dell'area è comune, i primi due.
var sharedPrefixes = map[string][]string{
	"reviews":        {modules.Demand, modules.Projects},
	"review-config":  {modules.Demand, modules.Projects},
	"finance":        {modules.Demand, modules.Projects},
	"report":         {modules.Demand, modules.Projects},
	"status-reports": {modules.Demand, modules.Projects},
	// Anche DevSecOps: l'ordine del giorno del CAB si compone con le stesse sedute.
	"governance": {modules.Demand, modules.Projects, modules.Devsecops, modules.GRC},
	// Il censimento dei servizi esterni serve al catalogo e alla sicurezza, che si accendono da soli.
	"external-services":    {modules.Architecture, modules.Devsecops},
	"suppliers":            {modules.Devsecops, modules.Projects},
	"supplier-assignments": {modules.Devsecops, modules.Projects},
	"supplier-portal":      {modules.Devsecops, modules.Projects},
	// Lo strumento dei test serve ai rilasci e alla gestione dei test, che si accendono da soli.
	"devsecops/alm": {modules.Devsecops, modules.Testing},
}

// sharedBy dice a quali moduli serve l'area di un percorso, se serve a più d'uno. Ore e tariffe della finanza
// sono del solo timesheet: domanda e progetti non le tengono accese.
func sharedBy(path string) []string {
	rest := strings.TrimPrefix(path, "/api/v1/")
	if timesheetPath(rest) {
		return nil
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) > 1 {
		if mods, ok := sharedPrefixes[parts[0]+"/"+parts[1]]; ok {
			return mods
		}
	}
	return sharedPrefixes[parts[0]]
}

// RequestOff dice se la richiesta è di un'area spenta: il suo modulo lo è, e lo sono anche gli altri
// moduli a cui l'area serve.
func RequestOff(off map[string]bool, method, path string) bool {
	mod := ModuleForRequest(method, path)
	if mod == "" || !off[mod] {
		return false
	}
	return !slices.ContainsFunc(sharedBy(path), func(m string) bool { return !off[m] })
}

// ModuleByKey cerca una chiave nel catalogo dei moduli indipendentemente dallo stato di attivazione nell’organizzazione.
func ModuleByKey(key string) (Module, bool) {
	for _, m := range ModuleDefs {
		if m.Key == key {
			return m, true
		}
	}
	return Module{}, false
}

// ModuleForRequest dice a quale modulo appartiene la richiesta ("" = a nessuno).
func ModuleForRequest(method, path string) string {
	rest, ok := strings.CutPrefix(path, "/api/v1/")
	if !ok {
		return ""
	}
	seg, _, _ := strings.Cut(rest, "/")
	if optionalProcess(method, path) {
		return "devsecops"
	}
	// Il catalogo delle applicazioni e degli asset serve a più aree (per esempio gli impatti
	// di una richiesta): resta leggibile anche con l'architettura spenta.
	if seg == "architecture" && method == http.MethodGet {
		if rest == "architecture/applications" || rest == "architecture/assets" || rest == "architecture/criticality-labels" {
			return ""
		}
	}
	if timesheetPath(rest) {
		return modules.Timesheet
	}
	for _, m := range ModuleDefs {
		if slices.Contains(m.prefixes, seg) {
			return m.Key
		}
	}
	return ""
}

// timesheetPath dice se il percorso (senza /api/v1/) registra, approva o conta le ore. Team, assenze e capacità
// stanno sotto lo stesso «work» ma servono anche a board e piani: seguono il delivery. In finanza le ore e le
// tariffe esistono solo per dare un costo al lavoro registrato: seguono il timesheet.
func timesheetPath(rest string) bool {
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return false
	}
	if parts[0] == "finance" {
		return parts[1] == "work-logs" || parts[1] == "rates"
	}
	if parts[0] != "work" {
		return false
	}
	return parts[1] == "timesheet" || parts[1] == "time" || (parts[1] == "elements" && len(parts) == 4 && parts[3] == "time")
}

type modulesEntry struct {
	off map[string]bool
	at  time.Time
}

// moduleCache evita una query per ogni richiesta; la scrittura la azzera subito.
type moduleCache struct {
	mu sync.Mutex
	m  map[string]modulesEntry
}

const moduleCacheTTL = 10 * time.Second

func (c *moduleCache) get(tenantID string) (map[string]bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[tenantID]
	if !ok || time.Since(e.at) > moduleCacheTTL {
		return nil, false
	}
	return e.off, true
}

// Put conserva la configurazione per la durata della cache del modulo.
func (c *moduleCache) Put(tenantID string, off map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]modulesEntry{}
	}
	c.m[tenantID] = modulesEntry{off: off, at: time.Now()}
}

// Forget invalida la copia dei moduli della sola organizzazione interessata per forzare la rilettura al prossimo accesso.
func (c *moduleCache) Forget(tenantID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, tenantID)
}

// ModulesOff è l'insieme dei moduli spenti del tenant.
func (s *State) ModulesOff(ctx context.Context, tenantID string) (map[string]bool, error) {
	if off, ok := s.Modules.get(tenantID); ok {
		return off, nil
	}
	var off map[string]bool
	err := s.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		off, err = OffModules(ctx, tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.Modules.Put(tenantID, off)
	return off, nil
}

// OffModules legge i moduli spenti: quelli con la riga «enabled = false» e quelli spenti di default
// (modules.OffByDefault) che non hanno ancora una riga.
func OffModules(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	return modules.Off(ctx, tx)
}

// WithModules risponde 404 alle API dei moduli spenti del tenant attivo.
func (s *State) WithModules(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mod := ModuleForRequest(r.Method, r.URL.Path); mod != "" {
			if p := Principal(r.Context()); p != nil && p.TenantID != "" {
				off, err := s.ModulesOff(r.Context(), p.TenantID)
				switch {
				case db.AcquireTimedOut(r.Context()):
					WriteProblem(w, r, http.StatusServiceUnavailable, "internal.unavailable", "")
					return
				case err != nil:
					// Non è un controllo di sicurezza (i permessi restano): se la lettura fallisce si lascia passare.
					s.Log.Warn("moduli del tenant non disponibili", "error", err, "request_id", RequestID(r.Context()))
				case s.processHidden(w, r, p):
					return
				case RequestOff(off, r.Method, r.URL.Path):
					ModuleDisabled(w, r, mod)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ModuleDisabled risponde che il modulo è spento: i dati ci sono ancora, ma non si aprono.
func ModuleDisabled(w http.ResponseWriter, r *http.Request, key string) {
	m, _ := ModuleByKey(key)
	WriteProblem(w, r, http.StatusNotFound, "module.disabled", "il modulo «"+m.Name+"» è spento per questa organizzazione")
}

// ModuleState affianca alla definizione del modulo lo stato nell’organizzazione e, se disponibili, autore e data dell’ultima modifica.
type ModuleState struct {
	Module
	Enabled   bool       `json:"enabled"`
	UpdatedAt *time.Time `json:"updated_at"`
	UpdatedBy *string    `json:"updated_by"`
}

// ReadModules applica le scelte dell’organizzazione al catalogo dei moduli mantenendo i valori predefiniti per le voci non configurate.
func ReadModules(ctx context.Context, tx pgx.Tx) ([]ModuleState, error) {
	stored, err := tenant.ModuleRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]ModuleState, 0, len(ModuleDefs))
	for _, m := range ModuleDefs {
		st := ModuleState{Module: m, Enabled: !modules.OffByDefault(m.Key)}
		if v, ok := stored[m.Key]; ok {
			at := v.At
			st.Enabled, st.UpdatedAt, st.UpdatedBy = v.Enabled, &at, v.By
		}
		out = append(out, st)
	}
	return out, nil
}
