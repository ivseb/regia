package profile

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/governance"
	"regia/internal/modules/risk"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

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

// BodyRole è il posto della persona in un organo: chair (presidente), secretary o member.
type BodyRole = governance.BodyRole

type myProfile struct {
	Profiles    []string   `json:"profiles"`
	Roles       []string   `json:"roles"`        // chiavi dei ruoli del tenant
	ObjectRoles []string   `json:"object_roles"` // chiavi dei ruoli sugli oggetti
	Teams       []string   `json:"teams"`        // nomi dei team di cui si fa parte
	Bodies      []BodyRole `json:"bodies"`       // organi in cui si siede, dal posto più alto
	Areas       []string   `json:"areas"`        // aree del menu che riguardano la persona (rbac.MenuAreas)
}

// MyProfile ricava i profili della persona dai ruoli generali e sui singoli oggetti, dai team e dagli incarichi negli organi attivi.
func (s *Server) MyProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out := myProfile{Roles: []string{}, ObjectRoles: []string{}, Teams: []string{}, Bodies: []BodyRole{}}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		var err error
		if out.Bodies, err = BodiesOf(r.Context(), tx, p.MemberID); err != nil {
			return err
		}
		if out.Roles, out.ObjectRoles, out.Teams, err = admin.MemberRoleKeys(r.Context(), tx, p.MemberID); err != nil {
			return err
		}
		out.Areas, err = menuAreas(r.Context(), tx, p, out.Bodies)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	out.Profiles = ProfilesOf(p.MemberType, out.Roles, out.ObjectRoles, out.Teams, len(out.Bodies) > 0)
	shared.WriteJSON(w, http.StatusOK, out)
}

// WorkAreas dice quali aree riguardano la persona: le stesse del suo menu.
func WorkAreas(ctx context.Context, tx pgx.Tx, p *auth.Principal) ([]string, error) {
	bodies, err := BodiesOf(ctx, tx, p.MemberID)
	if err != nil {
		return nil, err
	}
	return menuAreas(ctx, tx, p, bodies)
}

// menuAreas dice quali aree del menu riguardano la persona, da ruoli, team e organi.
func menuAreas(ctx context.Context, tx pgx.Tx, p *auth.Principal, bodies []BodyRole) ([]string, error) {
	person := rbac.MenuPerson{Everything: p.Can(rbac.TenantAdmin)}
	if person.Everything || p.MemberID == "" {
		return rbac.MenuAreasOf(person), nil
	}
	var err error
	if person.Roles, person.Team, err = admin.MenuRoles(ctx, tx, p.MemberID); err != nil {
		return nil, err
	}
	for _, b := range bodies {
		person.BodyKinds = append(person.BodyKinds, b.Kind)
	}
	if person.OwnsRisks, err = risk.HasOwnRegisterItems(ctx, tx, p.MemberID); err != nil {
		return nil, err
	}
	return rbac.MenuAreasOf(person), nil
}

// BodiesOf: gli organi attivi in cui il membro siede (anche tramite un gruppo), con il posto più alto,
// dal presidente al membro e poi per nome.
func BodiesOf(ctx context.Context, tx pgx.Tx, memberID string) ([]BodyRole, error) {
	if memberID == "" {
		return []BodyRole{}, nil
	}
	return governance.BodiesOfMember(ctx, tx, memberID)
}

// ProfilesOf traduce i ruoli in profili. Un ruolo che non dice niente sul lavoro (editor, viewer)
// non dà un profilo: chi ha solo quelli non ha ancora un posto nei processi.
func ProfilesOf(memberType string, roles, objectRoles, teams []string, inBody bool) []string {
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
	add(has(roles, "auditor"), profAuditor)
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
