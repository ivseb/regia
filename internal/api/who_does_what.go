package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
// persona o con un gruppo, e i responsabili di un'area intera (auth.AreaPermission). Un ruolo con
// «*» non conta: è l'amministratore. Le implicazioni (rbac.Expand) valgono come al login.
func (s *Server) chiFaCosaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/responsibilities", adminOnly(s.responsibilities))
	mux.HandleFunc("POST /api/v1/admin/responsibilities", adminOnly(s.responsibilities))
	mux.HandleFunc("GET /api/v1/admin/who-does-what", adminOnly(s.chiFaCosa))
	mux.HandleFunc("GET /api/v1/who-can", can(rbac.ElementRead, s.chiPuo))
}

// Le persone, i ruoli e i responsabili di progetto sono letti dal modulo.
type (
	dutyHolder     = responsibilities.DutyHolder
	dutyRole       = responsibilities.DutyRole
	projectManager = responsibilities.ProjectManager
)

var loadDutyHolders = responsibilities.LoadDutyHolders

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

func holdersFor(d rbac.Duty, people []dutyHolder) []dutyPerson {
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

// dutiesCoverage calcola «Chi fa cosa» per l'organizzazione corrente.
func dutiesCoverage(ctx context.Context, tx pgx.Tx, off map[string]bool) ([]dutyCoverage, error) {
	people, err := loadDutyHolders(ctx, tx)
	if err != nil {
		return nil, err
	}
	return dutiesCoverageOf(ctx, tx, off, people)
}

// dutiesCoverageOf: come dutiesCoverage, con le persone già lette.
func dutiesCoverageOf(ctx context.Context, tx pgx.Tx, off map[string]bool, people []dutyHolder) ([]dutyCoverage, error) {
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

// blockingGaps conta le azioni che fermano il lavoro di un modulo acceso: nessuno le può fare.
func blockingGaps(items []dutyCoverage) int {
	n := 0
	for _, c := range items {
		if c.Gap() && c.Level == rbac.DutyBlocking {
			n++
		}
	}
	return n
}

// nobodyHasOwn: nessuna persona attiva ha di suo il permesso (l'amministratore non conta). Per le code
// di «Da fare» che vanno solo a chi ha il permesso proprio: se non c'è nessuno, vanno all'amministratore.
func nobodyHasOwn(people []dutyHolder, perm string) bool {
	for _, h := range people {
		if slices.Contains(h.Perms, perm) {
			return false
		}
	}
	return true
}

func (s *Server) chiFaCosa(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	off, err := s.modulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		items, err := dutiesCoverage(r.Context(), tx, off)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"items": items, "blocking_gaps": blockingGaps(items)}
		// «Guidare un progetto» non è un permesso ma un ruolo sull'oggetto: lo si mostra solo col modulo acceso.
		if !off["projects"] {
			pm, err := responsibilities.ProjectManagers(r.Context(), tx)
			if err != nil {
				return nil, err
			}
			out["project_managers"] = pm
		}
		return out, nil
	})
}

// chiPuoMax: quanti nomi dire a chi chiede (chi fa l'azione, chi concede il ruolo).
const chiPuoMax = 5

// chiPuo risponde a chi si trova davanti un'azione che non può fare: chi la fa oggi (al massimo cinque
// nomi, escluso chi chiede), con quali ruoli, e chi concede il ruolo (gli amministratori).
func (s *Server) chiPuo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	perm := r.URL.Query().Get("perm")
	if perm == "" || !rbac.Assignable(perm) || perm == rbac.TenantAdmin {
		writeProblem(w, r, http.StatusBadRequest, "validation.chi_puo.perm", "permesso sconosciuto")
		return
	}
	me := actorOf(r, p).MemberID
	d := rbac.Duty{Key: perm, Perms: []string{perm}}
	if ds := rbac.DutiesFor(perm); len(ds) > 0 {
		d = ds[0] // le alternative valgono (release.manage o devsecops.admin)
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		people, err := loadDutyHolders(r.Context(), tx)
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
				if len(holders) < chiPuoMax {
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
		return map[string]any{"perm": perm, "roles": names, "holders": holders, "more": total - len(holders), "grantors": grantors}, nil
	})
}

// actorAdmin: chi guarda amministra l'organizzazione (anche con «*»).
func actorAdmin(a engine.Actor) bool { return a.Has(rbac.TenantAdmin) }
