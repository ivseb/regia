package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/governance"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Chi sei per Regia» (docs/development/work.md, «Da fare per ruolo»): in testa a «Da fare» la persona
// legge in che veste usa Regia e il prossimo passo. I profili si ricavano dai ruoli che ha davvero:
// ruoli del tenant (RBAC, anche tramite i gruppi), ruoli sugli oggetti (stakeholders, anche tramite i
// gruppi), appartenenza ai team e agli organi. Sola lettura, con i permessi e la RLS di chi chiede.

// Profili, nell'ordine in cui si mostrano (il primo è quello principale). I ruoli specialistici hanno ognuno il suo profilo, con il primo passo e la pagina da cui partire:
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
type bodyRole = governance.BodyRole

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
		out.Roles, out.ObjectRoles, out.Teams, err = admin.MemberRoleKeys(r.Context(), tx, p.MemberID)
		return err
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
	return governance.BodiesOfMember(ctx, tx, memberID)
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
