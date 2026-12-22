package responsibilities

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/responsibilities"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// «Chi fa cosa»: la copertura dei ruoli (rbac.Duties). Per ogni azione del lavoro di tutti i giorni
// dei moduli accesi: quali ruoli la permettono e quali persone attive li hanno davvero, senza contare
// l'amministratore (che può tutto d'ufficio, ma da cui il lavoro non deve dipendere).
//
//	GET /api/v1/admin/who-does-what       tutte le azioni, con ruoli, persone e vuoti (tenant.admin)
//	GET /api/v1/who-can?perm=…          a chi chiedere un'azione: chi la fa, con quale ruolo, chi concede il ruolo
//
// Chi conta: membri attivi (non fornitori) con un ruolo dell'organizzazione che dà il permesso, di
// persona o con un gruppo, e i responsabili di un'area intera (rbac.AreaPermission). Un ruolo con
// «*» non conta: è l'amministratore. Le implicazioni (rbac.Expand) valgono come al login.
func (s *Server) whoDoesWhatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/responsibilities", shared.AdminOnly(s.responsibilities))
	mux.HandleFunc("POST /api/v1/admin/responsibilities", shared.AdminOnly(s.responsibilities))
	mux.HandleFunc("GET /api/v1/admin/who-does-what", shared.AdminOnly(s.chiFaCosa))
	mux.HandleFunc("GET /api/v1/who-can", shared.Can(rbac.ElementRead, s.whoCan))
}

// Le persone, i ruoli e i responsabili di progetto sono letti dal modulo.
type (
	DutyHolder = responsibilities.DutyHolder
	dutyRole   = responsibilities.DutyRole
)

// LoadDutyHolders individua i membri che coprono gli incarichi senza contare i permessi generali dell’amministratore.
var LoadDutyHolders = responsibilities.LoadDutyHolders

func rolesFor(d rbac.Duty, roles []responsibilities.RoleWithPerms) []dutyRole {
	out := []dutyRole{}
	for _, r := range roles {
		if d.Covers(r.Perms) {
			out = append(out, r.DutyRole)
		}
	}
	return out
}

type dutyPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func holdersFor(d rbac.Duty, people []DutyHolder) []dutyPerson {
	out := []dutyPerson{}
	for _, h := range people {
		if d.Covers(h.Perms) {
			out = append(out, dutyPerson{h.ID, h.Name})
		}
	}
	return out
}

// dutyCoverage è una riga di «Chi fa cosa».
type dutyCoverage struct {
	rbac.Duty
	// Enabled: il modulo è acceso (le azioni dei moduli spenti si mostrano a parte).
	Enabled bool         `json:"enabled"`
	Roles   []dutyRole   `json:"roles"`
	Holders []dutyPerson `json:"holders"`
}

// Gap: nessuno, a parte l'amministratore, può fare l'azione in un modulo acceso.
func (c dutyCoverage) Gap() bool { return c.Enabled && len(c.Holders) == 0 }

// DutiesCoverage calcola «Chi fa cosa» per l'organizzazione corrente.
func DutiesCoverage(ctx context.Context, tx pgx.Tx, off map[string]bool) ([]dutyCoverage, error) {
	people, err := LoadDutyHolders(ctx, tx)
	if err != nil {
		return nil, err
	}
	return DutiesCoverageOf(ctx, tx, off, people)
}

// DutiesCoverageOf: come dutiesCoverage, con le persone già lette.
func DutiesCoverageOf(ctx context.Context, tx pgx.Tx, off map[string]bool, people []DutyHolder) ([]dutyCoverage, error) {
	roles, err := responsibilities.LoadRolesWithPerms(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]dutyCoverage, 0, len(rbac.Duties))
	for _, d := range rbac.Duties {
		out = append(out, dutyCoverage{Duty: d, Enabled: d.Module == "" || !off[d.Module], Roles: rolesFor(d, roles), Holders: holdersFor(d, people)})
	}
	return out, nil
}

// BlockingGaps conta le azioni che fermano il lavoro di un modulo acceso: nessuno le può fare.
func BlockingGaps(items []dutyCoverage) int {
	n := 0
	for _, c := range items {
		if c.Gap() && c.Level == rbac.DutyBlocking {
			n++
		}
	}
	return n
}

// NobodyHasOwn: nessuna persona attiva ha di suo il permesso (l'amministratore non conta). Per le code
// di «Da fare» che vanno solo a chi ha il permesso proprio: se non c'è nessuno, vanno all'amministratore.
func NobodyHasOwn(people []DutyHolder, perm string) bool {
	for _, h := range people {
		if slices.Contains(h.Perms, perm) {
			return false
		}
	}
	return true
}

// chiFaCosa elenca le azioni dell'organizzazione con chi le può fare oggi, i ruoli che le danno e quante sono le lacune che bloccano il lavoro (azioni che nessuno, amministratori a parte, può fare in un modulo acceso).
// Con il modulo dei progetti acceso indica anche chi guida i progetti; riservato a chi amministra.
func (s *Server) chiFaCosa(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*whoDoesWhatOut, error) {
		items, err := DutiesCoverage(r.Context(), tx, off)
		if err != nil {
			return nil, err
		}
		out := &whoDoesWhatOut{Items: items, BlockingGaps: BlockingGaps(items)}
		// «Guidare un progetto» non è un permesso ma un ruolo sull'oggetto: lo si mostra solo col modulo acceso.
		if !off["projects"] {
			pm, err := responsibilities.ProjectManagers(r.Context(), tx)
			if err != nil {
				return nil, err
			}
			out.ProjectManagers = &pm
		}
		return out, nil
	})
}

// whoCanMax: quanti nomi dire a chi chiede (chi fa l'azione, chi concede il ruolo).
const whoCanMax = 5

// whoCan dice a chi si trova davanti un'azione che non può fare chi la fa oggi (al massimo cinque nomi, escluso chi chiede), con quali ruoli, e chi concede il ruolo (gli amministratori).
// Il permesso (perm) deve essere un permesso assegnabile diverso dall'amministrazione dell'organizzazione, altrimenti la richiesta è respinta.
func (s *Server) whoCan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	perm := r.URL.Query().Get("perm")
	if perm == "" || !rbac.Assignable(perm) || perm == rbac.TenantAdmin {
		shared.WriteProblem(w, r, http.StatusBadRequest, "validation.who_can.perm", "permesso sconosciuto")
		return
	}
	me := shared.ActorOf(r, p).MemberID
	d := rbac.Duty{Key: perm, Perms: []string{perm}}
	if ds := rbac.DutiesFor(perm); len(ds) > 0 {
		d = ds[0] // le alternative valgono (release.manage o devsecops.admin)
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*whoCanOut, error) {
		people, err := LoadDutyHolders(r.Context(), tx)
		if err != nil {
			return nil, err
		}
		roles, err := responsibilities.LoadRolesWithPerms(r.Context(), tx)
		if err != nil {
			return nil, err
		}
		holders, grantors := []string{}, []string{}
		total := 0
		for _, h := range people {
			if h.ID == me {
				continue
			}
			if d.Covers(h.Perms) {
				total++
				if len(holders) < whoCanMax {
					holders = append(holders, h.Name)
				}
			}
			if h.Admin && len(grantors) < 3 {
				grantors = append(grantors, h.Name)
			}
		}
		names := []string{}
		for _, ro := range rolesFor(d, roles) {
			names = append(names, ro.Name)
		}
		return &whoCanOut{Perm: perm, Roles: names, Holders: holders, More: total - len(holders), Grantors: grantors}, nil
	})
}

// whoDoesWhatOut è la risposta di «chi fa cosa»; «project_managers» c'è solo col modulo dei progetti acceso
// (il puntatore distingue «assente» da «elenco vuoto»).
type whoDoesWhatOut struct {
	Items           []dutyCoverage                     `json:"items"`
	BlockingGaps    int                                `json:"blocking_gaps"`
	ProjectManagers *[]responsibilities.ProjectManager `json:"project_managers,omitempty"`
}

// whoCanOut dice chi fa oggi un'azione e chi concede il ruolo.
type whoCanOut struct {
	Perm     string   `json:"perm"`
	Roles    []string `json:"roles"`
	Holders  []string `json:"holders"`
	More     int      `json:"more"`
	Grantors []string `json:"grantors"`
}
