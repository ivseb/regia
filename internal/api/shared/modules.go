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
	// defaultOff: senza riga in tenant_modules il modulo è spento («partire piccoli»): si accende
	// da Configurazione → Moduli o con un modello di avvio che lo prevede.
	defaultOff bool
}

// Le chiavi devono coincidere con web/src/modules.ts.
var ModuleDefs = []Module{
	{Key: "discovery", Name: "Discovery", Description: "Domande, incontri e documento condiviso prima del Demand.", Effect: "Le Discovery restano salvate. Demand e progetti pubblicati proseguono il loro iter.", prefixes: []string{"discovery"}, defaultOff: true},
	{
		Key: "demand", Name: "Demand e portafoglio",
		Description: "Richieste, valutazioni, graduatoria, roadmap, cruscotto, governance, finanza e portale dei richiedenti.",
		Effect:      "Spariscono richieste, cruscotto, roadmap, graduatoria, governance, finanza e portale; le API della domanda rispondono 404.",
		prefixes:    []string{"demand", "portfolio", "scorecards", "governance", "finance", "portal", "report", "status-reports", "dashboard", "reviews", "review-config", "impacts"},
	},
	{
		Key: "projects", Name: "Progetti",
		Description: "Progetti sopra le epiche: piano del PM con fasi, work package agili, a cascata o del fornitore, milestone e Panoramica.",
		Effect:      "Spariscono progetti, piani e Panoramica; le API dei progetti rispondono 404.",
		prefixes:    []string{"projects", "plan-items", "plan-phases", "plan-baselines", "change-requests", "progress-claims", "deliverables", "programs", "project-reports"},
	},
	{
		Key: "work", Name: "Work e delivery",
		Description: "Board dei team, backlog e sprint, il mio lavoro, timesheet e capacità.",
		Effect:      "Spariscono board, backlog, il mio lavoro e timesheet; le API del lavoro rispondono 404.",
		prefixes:    []string{"work"},
	},
	{
		Key: "knowledge", Name: "Knowledge",
		Description: "Spazi di documentazione, pagine, documenti controllati e conferme di lettura.",
		Effect:      "Spariscono i documenti; le API di Knowledge rispondono 404.",
		prefixes:    []string{"kb"},
	},
	{
		Key: "devsecops", Name: "DevSecOps",
		Description: "Rilasci, vulnerabilità, metriche di consegna, aderenza della pipeline, connettori GitHub, GitLab e Gitea.",
		Effect:      "Spariscono pannello, vulnerabilità, metriche e aderenza; le API DevSecOps (anche quelle delle pipeline) rispondono 404.",
		prefixes:    []string{"devsecops", "suppliers", "supplier-assignments", "supplier-portal", "security-tests"},
	},
	{
		Key: "grc", Name: "Conformità, rischi e incidenti",
		Description: "Cataloghi normativi, controlli ed evidenze, rischi, fornitori ICT, incidenti e notifiche alle autorità.",
		Effect:      "Spariscono conformità, rischi e incidenti; le loro API rispondono 404.",
		prefixes:    []string{"grc", "risk", "risks", "risks.csv", "risk-config", "ict", "incidents", "regulatory-notifications", "privacy"},
	},
	{
		Key: "architecture", Name: "Architettura",
		Description: "Mappa delle applicazioni, capability, dipendenze, razionalizzazione e diagrammi.",
		Effect:      "Spariscono mappa, capability e diagrammi; le loro API rispondono 404. Il catalogo delle applicazioni e degli asset resta in lettura, perché lo usano le altre aree.",
		prefixes:    []string{"architecture"},
	},
	{
		Key: "continuity", Name: "Continuità operativa",
		Description: "BIA delle capability, RTO e RPO richiesti contro dichiarati, incoerenze lungo le dipendenze, piani di continuità e test di resilienza.",
		Effect:      "Spariscono la scheda Continuità, il livello sulla mappa e i blocchi nelle applicazioni; le API della continuità rispondono 404. BIA e test restano come elementi.",
		prefixes:    []string{"continuity"},
		defaultOff:  true,
	},
	{
		Key: "testing", Name: "Gestione dei test",
		Description: "Piano dei test con casi, passi e cartelle, cicli su versione e ambiente, esecuzione passo per passo, bug dai passi, test automatici da JUnit e migrazione da ALM.",
		Effect:      "Spariscono il piano dei test, i cicli e l'esecuzione; le API dei test rispondono 404. I casi restano come elementi; la certificazione e il gate continuano a leggere i risultati già registrati.",
		prefixes:    []string{"testing"},
		defaultOff:  true,
	},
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
	for _, m := range ModuleDefs {
		if slices.Contains(m.prefixes, seg) {
			return m.Key
		}
	}
	return ""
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
// (defaultOff) che non hanno ancora una riga.
func OffModules(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	stored, err := tenant.StoredModules(ctx, tx)
	if err != nil {
		return nil, err
	}
	off := map[string]bool{}
	for k, on := range stored {
		if !on {
			off[k] = true
		}
	}
	for _, m := range ModuleDefs {
		if _, ok := stored[m.Key]; !ok && m.defaultOff {
			off[m.Key] = true
		}
	}
	return off, nil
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
				case off[mod]:
					m, _ := ModuleByKey(mod)
					WriteProblem(w, r, http.StatusNotFound, "module.disabled", "il modulo «"+m.Name+"» è spento per questa organizzazione")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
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
		st := ModuleState{Module: m, Enabled: !m.defaultOff}
		if v, ok := stored[m.Key]; ok {
			at := v.At
			st.Enabled, st.UpdatedAt, st.UpdatedBy = v.Enabled, &at, v.By
		}
		out = append(out, st)
	}
	return out, nil
}
