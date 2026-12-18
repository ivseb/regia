package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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

// dutyHolder è una persona attiva con i permessi che ha di suo (senza «*»).
type dutyHolder struct {
	ID    string
	Name  string
	Perms []string
	Admin bool
}

// loadDutyHolders legge le persone attive con i loro permessi propri, già espansi.
func loadDutyHolders(ctx context.Context, tx pgx.Tx) ([]dutyHolder, error) {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		select m.id::text, m.display_name,
		  coalesce((select array_agg(distinct p) from (
		    select unnest(r.permissions) p from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		    where ra.space_id is null and not (r.permissions && array['*']) and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id)))
		    union all
		    select 'area:' || co.area from config_owners co
		    where co.kind = '' and (co.member_id = m.id or co.group_id in (select member_groups(m.id)))) x), '{}'),
		  exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		    where ra.space_id is null and r.permissions && array['*', 'tenant.admin'] and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
		from members m
		where m.status = 'active' and m.member_type <> 'supplier'
		order by lower(m.display_name)`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (dutyHolder, error) {
		var h dutyHolder
		var raw []string
		err := r.Scan(&h.ID, &h.Name, &raw, &h.Admin)
		perms := make([]string, 0, len(raw))
		for _, p := range raw {
			if area, ok := strings.CutPrefix(p, "area:"); ok {
				p = auth.AreaPermission(area)
			}
			if p != "" {
				perms = append(perms, p)
			}
		}
		h.Perms = rules.Permissions(perms)
		return h, err
	})
	return out, err
}

// dutyRole è un ruolo dell'organizzazione che permette un'azione (mai quello con «*»).
type dutyRole struct {
	ID   string `json:"id"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

type roleWithPerms struct {
	dutyRole
	perms []string
}

func loadRolesWithPerms(ctx context.Context, tx pgx.Tx) ([]roleWithPerms, error) {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select id::text, coalesce(key, ''), name, permissions from roles
		where not (permissions && array['*']) order by (key is null), name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (roleWithPerms, error) {
		var x roleWithPerms
		err := r.Scan(&x.ID, &x.Key, &x.Name, &x.perms)
		x.perms = rules.Permissions(x.perms)
		return x, err
	})
}

func rolesFor(d rbac.Duty, roles []roleWithPerms) []dutyRole {
	out := []dutyRole{}
	for _, r := range roles {
		if d.Covers(r.perms) {
			out = append(out, r.dutyRole)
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
	roles, err := loadRolesWithPerms(ctx, tx)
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
			pm, err := projectManagers(r.Context(), tx)
			if err != nil {
				return nil, err
			}
			out["project_managers"] = pm
		}
		return out, nil
	})
}

// projectManager è una persona attiva che guida almeno un progetto aperto.
type projectManager struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Projects int    `json:"projects"`
}

// projectManagers: chi ha il ruolo project_manager su progetti aperti (non chiusi né annullati, non
// bozze), di persona o con un gruppo, con quanti progetti guida. Il ruolo si dà sul progetto, non
// nell'organizzazione: per questo non sta in rbac.Duties.
func projectManagers(ctx context.Context, tx pgx.Tx) ([]projectManager, error) {
	rows, err := tx.Query(ctx, `
		select m.id::text, m.display_name, count(distinct e.id)
		from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
		join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and not e.is_draft
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join members m on m.tenant_id = sh.tenant_id and m.status = 'active' and m.member_type <> 'supplier'
		  and (m.id = sh.member_id or sh.group_id in (select member_groups(m.id)))
		where coalesce(o.category, '') not in ('done', 'cancelled')
		group by m.id, m.display_name
		order by lower(m.display_name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (projectManager, error) {
		var x projectManager
		err := r.Scan(&x.ID, &x.Name, &x.Projects)
		return x, err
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
		roles, err := loadRolesWithPerms(r.Context(), tx)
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
