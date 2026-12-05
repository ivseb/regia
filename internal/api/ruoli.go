package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Chi sei per Regia» (docs/sviluppo/lavoro.md, «Da fare per ruolo»): in testa a «Da fare» la persona
// legge in che veste usa Regia e il prossimo passo. I profili si ricavano dai ruoli che ha davvero:
// ruoli del tenant (RBAC, anche tramite i gruppi), ruoli sugli oggetti (stakeholders, anche tramite i
// gruppi), appartenenza ai team e agli organi. Sola lettura, con i permessi e la RLS di chi chiede.

// Profili, nell'ordine in cui si mostrano (il primo è quello principale). Dalla verifica per compiti
// i ruoli specialistici hanno ognuno il suo profilo, con il primo passo e la pagina da cui partire:
// prima erano tutti «Sicurezza e conformità», che mandava alle valutazioni anche chi non ne compila.
const (
	profAdmin      = "admin"
	profDemand     = "demand_manager"
	profDecider    = "decider"
	profPM         = "project_manager"
	profTeam       = "team"
	profFinance    = "finance"
	profCommittee  = "committee" // presidente, segretario o membro di un organo (Bodies)
	profRisk       = "risk"
	profCompliance = "compliance"
	profDPO        = "dpo"
	profAuditor    = "auditor"
	profArchitect  = "architect"
	profTester     = "tester"
	profContinuity = "continuity"
	profSecurity   = "security"
	profIncident   = "incident"
	profKnowledge  = "knowledge"
	profAssurance  = "assurance" // valutatore: compila ed esamina le valutazioni del suo gruppo
	profRequester  = "requester"
	profRelease    = "release" // release manager: pianifica i rilasci e ne tiene gli elementi
)

// bodyRole è il posto della persona in un organo: chair (presidente), secretary o member.
type bodyRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type myProfile struct {
	Profiles    []string   `json:"profiles"`
	Roles       []string   `json:"roles"`        // chiavi dei ruoli del tenant
	ObjectRoles []string   `json:"object_roles"` // chiavi dei ruoli sugli oggetti
	Teams       []string   `json:"teams"`        // nomi dei team di cui si fa parte
	Bodies      []bodyRole `json:"bodies"`       // organi in cui si siede, dal posto più alto
}

func (s *Server) myProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out := myProfile{Roles: []string{}, ObjectRoles: []string{}, Teams: []string{}, Bodies: []bodyRole{}}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		var err error
		if out.Bodies, err = bodiesOf(r.Context(), tx, p.MemberID); err != nil {
			return err
		}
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
	out.Profiles = profilesOf(p.MemberType, out.Roles, out.ObjectRoles, out.Teams, len(out.Bodies) > 0)
	writeJSON(w, http.StatusOK, out)
}

// bodiesOf: gli organi attivi in cui il membro siede (anche tramite un gruppo), con il posto più alto,
// dal presidente al membro e poi per nome.
func bodiesOf(ctx context.Context, tx pgx.Tx, memberID string) ([]bodyRole, error) {
	if memberID == "" {
		return []bodyRole{}, nil
	}
	rows, err := tx.Query(ctx, `select b.id::text, b.name,
		       case when b.chair_id = $1 then 'chair' when b.secretary_id = $1 then 'secretary' else 'member' end
		from governance_bodies b
		where not b.archived and (b.chair_id = $1 or b.secretary_id = $1
		   or exists (select 1 from governance_body_members bm where bm.tenant_id = b.tenant_id and bm.body_id = b.id and bm.member_id = $1)
		   or exists (select 1 from governance_body_groups bg where bg.tenant_id = b.tenant_id and bg.body_id = b.id and bg.group_id in (select member_groups($1))))
		order by case when b.chair_id = $1 then 0 when b.secretary_id = $1 then 1 else 2 end, b.name`, memberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[bodyRole])
	if out == nil {
		out = []bodyRole{}
	}
	return out, err
}

// profilesOf traduce i ruoli in profili. Un ruolo che non dice niente sul lavoro (editor, viewer)
// non dà un profilo: chi ha solo quelli non ha ancora un posto nei processi.
func profilesOf(memberType string, roles, objectRoles, teams []string, inBody bool) []string {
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
	add(inBody, profCommittee)
	add(has(roles, "risk_manager") || has(objectRoles, "risk_owner", "risk_committee"), profRisk)
	add(has(roles, "compliance_officer") || has(objectRoles, "grc_reviewer"), profCompliance)
	add(has(roles, "dpo"), profDPO)
	add(has(roles, "auditor") || memberType == "auditor", profAuditor)
	add(has(roles, "architect"), profArchitect)
	add(has(roles, "tester", "test_manager"), profTester)
	add(has(roles, "continuity_manager"), profContinuity)
	add(has(roles, "security_ops", "devsecops_admin"), profSecurity)
	add(has(roles, "release_manager"), profRelease)
	add(has(roles, "incident_manager") || has(objectRoles, "incident_lead"), profIncident)
	add(has(objectRoles, "doc_reviewer", "doc_approver"), profKnowledge)
	add(has(roles, "assessor") || has(objectRoles, "compliance"), profAssurance)
	add(memberType == "requester" || has(roles, "requester") || has(objectRoles, "requester"), profRequester)
	return out
}
