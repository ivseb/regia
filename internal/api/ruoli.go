package api

import (
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Chi sei per Regia» (docs/sviluppo/lavoro.md, «Da fare per ruolo»): in testa a «Da fare» la persona
// legge in che veste usa Regia e il prossimo passo. I profili si ricavano dai ruoli che ha davvero:
// ruoli del tenant (RBAC, anche tramite i gruppi), ruoli sugli oggetti (stakeholders, anche tramite i
// gruppi) e appartenenza ai team. Sola lettura, con i permessi e la RLS di chi chiede: niente dati nuovi.

// Profili, nell'ordine in cui si mostrano (il primo è quello principale).
const (
	profAdmin     = "admin"
	profDemand    = "demand_manager"
	profDecider   = "decider"
	profPM        = "project_manager"
	profTeam      = "team"
	profFinance   = "finance"
	profAssurance = "assurance"
	profRequester = "requester"
)

type myProfile struct {
	Profiles    []string `json:"profiles"`
	Roles       []string `json:"roles"`        // chiavi dei ruoli del tenant
	ObjectRoles []string `json:"object_roles"` // chiavi dei ruoli sugli oggetti
	Teams       []string `json:"teams"`        // nomi dei team di cui si fa parte
}

func (s *Server) myProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out := myProfile{Roles: []string{}, ObjectRoles: []string{}, Teams: []string{}}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `
			select
			  coalesce((select array_agg(distinct ro.key order by ro.key)
			            from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
			            where ro.key is not null and (ra.member_id = $1 or ra.group_id in (select member_groups($1)))), '{}'),
			  coalesce((select array_agg(distinct sr.key order by sr.key)
			            from stakeholders sh
			            join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id
			            join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			            where sh.member_id = $1 or sh.group_id in (select member_groups($1))), '{}'),
			  coalesce((select array_agg(distinct t.name order by t.name)
			            from team_members tm join teams t on t.tenant_id = tm.tenant_id and t.id = tm.team_id
			            where tm.member_id = $1), '{}')`, p.MemberID).
			Scan(&out.Roles, &out.ObjectRoles, &out.Teams)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	out.Profiles = profilesOf(p.MemberType, out.Roles, out.ObjectRoles, out.Teams)
	writeJSON(w, http.StatusOK, out)
}

// profilesOf traduce i ruoli in profili. Un ruolo che non dice niente sul lavoro (editor, viewer)
// non dà un profilo: chi ha solo quelli non ha ancora un posto nei processi.
func profilesOf(memberType string, roles, objectRoles, teams []string) []string {
	has := func(list []string, keys ...string) bool {
		return slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(list, k) })
	}
	out := []string{}
	add := func(ok bool, prof string) {
		if ok {
			out = append(out, prof)
		}
	}
	add(has(roles, "tenant_admin"), profAdmin)
	add(has(objectRoles, "demand_manager"), profDemand)
	add(has(objectRoles, "sponsor", "business_owner"), profDecider)
	add(has(objectRoles, "project_manager", "pmo") || has(roles, "portfolio_manager"), profPM)
	add(len(teams) > 0 || has(objectRoles, "team_lead"), profTeam)
	add(has(roles, "finance") || has(objectRoles, "finance"), profFinance)
	add(has(roles, "assessor", "architect", "compliance_officer", "dpo", "risk_manager", "incident_manager", "auditor") || has(objectRoles, "compliance"), profAssurance)
	add(memberType == "requester" || has(roles, "requester") || has(objectRoles, "requester"), profRequester)
	return out
}
