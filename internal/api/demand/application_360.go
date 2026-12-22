package demand

import (
	"context"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

type a360Owner struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

type a360Node struct {
	Key         string  `json:"key"`
	Code        *string `json:"code"`
	Name        string  `json:"name"`
	Criticality *string `json:"criticality"`
	Via         string  `json:"via"`
}

type a360Deps struct {
	Dependencies []a360Node `json:"dependencies"`
	Dependents   []a360Node `json:"dependents"`
}

type a360Impact = architecture.AppImpact

type a360Vuln struct {
	ID       string     `json:"id"`
	CVE      string     `json:"cve"`
	Severity string     `json:"severity"`
	Package  *string    `json:"package"`
	DueAt    *time.Time `json:"due_at"`
	DaysLeft *int       `json:"days_left"`
	Overdue  bool       `json:"overdue"`
}

type a360Vulns struct {
	Open         int        `json:"open"`
	Overdue      int        `json:"overdue"`
	Soon         int        `json:"soon"`
	CriticalOpen int        `json:"critical_open"`
	CriticalProd int        `json:"critical_prod"`
	KEVOpen      int        `json:"kev_open"` // da correggere e usate in attacchi nel mondo
	Exceptions   int        `json:"exceptions"`
	Items        []a360Vuln `json:"items"`
}

type a360Release struct {
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	Version     string    `json:"version"`
	At          time.Time `json:"at"`
	Status      string    `json:"checks_status"`
	Request     *string   `json:"request_key"`
}

type a360Releases struct {
	Services   int           `json:"services"`
	OnPipeline int           `json:"on_pipeline"`
	Stale      int           `json:"stale"`
	Unscanned  int           `json:"unscanned"`
	Latest     []a360Release `json:"latest"`
}

type a360GateCell struct {
	Environment string `json:"environment"`
	Production  bool   `json:"production"`
	Result      string `json:"result"` // pass | warn | fail | "" (nessuna decisione)
	Mode        string `json:"mode"`
	Version     string `json:"version,omitempty"`
	Reasons     int    `json:"failing_reasons"`
}

type a360Gate struct {
	Configured bool           `json:"configured"`
	Cells      []a360GateCell `json:"cells"`
	Failing    int            `json:"failing"`
	Overrides  int            `json:"overrides_pending"`
}

type a360Pipeline struct {
	Configured bool     `json:"configured"`
	Status     string   `json:"status"`
	Class      string   `json:"class"`
	Missing    []string `json:"missing"`
	Services   int      `json:"services"`
}

type a360Control struct {
	Key           string `json:"key"`
	Title         string `json:"title"`
	Effectiveness string `json:"effectiveness"`
	Valid         bool   `json:"valid"`
}

type a360Framework struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Worst   string `json:"worst"`
	Percent int    `json:"percent"`
	Gaps    int    `json:"gaps"`
}

type a360Compliance struct {
	Applicable int             `json:"applicable"`
	Covered    int             `json:"covered"`
	Percent    int             `json:"percent"`
	Gaps       int             `json:"gaps"` // requisiti senza controllo o senza evidenza valida
	Frameworks []a360Framework `json:"frameworks"`
	Controls   []a360Control   `json:"controls"`
	Invalid    int             `json:"controls_invalid"`
}

type a360Incident = risk.ApplicationIncident

type a360Doc struct {
	Key        string `json:"key"`
	Title      string `json:"title"`
	Space      string `json:"space"`
	Controlled bool   `json:"controlled"`
}

type a360Out struct {
	Key             string          `json:"key"`
	ID              string          `json:"id"`
	Owners          []a360Owner     `json:"owners"`
	Team            *string         `json:"team"`
	TeamLead        *string         `json:"team_lead"`
	Actions         []SummaryAction `json:"actions"`
	Deps            *a360Deps       `json:"deps"`
	Requests        []a360Impact    `json:"requests"`
	RequestsOpen    int             `json:"requests_open"`
	Vulns           *a360Vulns      `json:"vulns"`
	Releases        *a360Releases   `json:"releases"`
	Gate            *a360Gate       `json:"gate"`
	Pipeline        *a360Pipeline   `json:"pipeline"`
	Compliance      *a360Compliance `json:"compliance"`
	Risks           []sumRisk       `json:"risks"`
	RisksOpen       int             `json:"risks_open"`
	Incidents       []a360Incident  `json:"incidents"`
	IncidentsOpen   int             `json:"incidents_open"`
	Documents       []a360Doc       `json:"documents"`
	HasRisks        bool            `json:"has_risks"`
	HasIncidents    bool            `json:"has_incidents"`
	HasDocuments    bool            `json:"has_documents"`
	HasCompliance   bool            `json:"has_compliance"`
	HasDevsecops    bool            `json:"has_devsecops"`
	HasArchitecture bool            `json:"has_architecture"`
}

// application360 restituisce la vista a 360 gradi di un'applicazione: rischi, incidenti, documenti, conformità, sicurezza e architettura collegati.
func (s *Server) application360(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Finance: p.Can(rbac.FinanceRead), Member: p.MemberID}, func(tx pgx.Tx) error {
		out, err := s.buildApplication360(r.Context(), p, shared.ActorOf(r, p), tx, r.PathValue("ref"))
		if err != nil {
			return err
		}
		shared.WriteJSON(w, http.StatusOK, out)
		return nil
	})
	if err != nil {
		s.EngineError(w, r, err)
	}
}

func isOpenCat(c string) bool { return c != "done" && c != "cancelled" }

func (s *Server) buildApplication360(ctx context.Context, p *auth.Principal, actor engine.Actor, tx pgx.Tx, ref string) (*a360Out, error) {
	el, err := s.Engine.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != architecture.AppType {
		return nil, engine.InvalidCode("validation.default_tab.view360_application", "ref", "la vista 360 è di un'applicazione")
	}
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	out := &a360Out{Key: el.Key, ID: el.ID, Owners: []a360Owner{}, Actions: []SummaryAction{}, Requests: []a360Impact{}, Risks: []sumRisk{},
		Incidents: []a360Incident{}, Documents: []a360Doc{}}
	// Riunita in un'altra applicazione: i suoi servizi sono là, e anche ciò che c'è da fare su di loro.
	joined, err := architecture.IsJoined(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	b := &app360{s: s, ctx: ctx, tx: tx, actor: actor, el: el, out: out, joined: joined}

	b.owners()

	if !off["architecture"] {
		if err := b.dependencies(); err != nil {
			return nil, err
		}
	}

	if err := b.openImpacts(); err != nil {
		return nil, err
	}

	if !off["devsecops"] && s.DevSecOps != nil {
		if err := b.devsecops(); err != nil {
			return nil, err
		}
	}

	if !off["grc"] && s.GRC != nil {
		out.HasCompliance = true
		if err := b.compliance(); err != nil {
			return nil, err
		}
		out.HasRisks, out.HasIncidents = true, true
		if s.Risk != nil {
			if err := b.openRisks(); err != nil {
				return nil, err
			}
			if err := b.openIncidents(); err != nil {
				return nil, err
			}
		}
	}

	if !off["knowledge"] && s.Knowledge != nil {
		out.HasDocuments = true
		if err := b.documents(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
