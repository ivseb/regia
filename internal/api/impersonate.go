package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Simulare un utente (docs/simula-utente.md, auth/impersonate.go): chi amministra l'organizzazione sceglie
// una persona, legge chi è per Regia (ruoli, gruppi, team, organi) ed entra nei suoi panni. Da quel
// momento ogni richiesta è della persona simulata, con i suoi permessi e la sua visibilità, finché
// chi amministra non torna se stesso. L'audit dice sempre chi c'era davvero.

func (s *Server) simulaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/impersonation/people", canSimulate(s.simulaPeople))
	mux.HandleFunc("POST /api/v1/admin/impersonation", canSimulate(s.simulaStart))
	mux.HandleFunc("DELETE /api/v1/admin/impersonation", session(s.simulaStop))
}

// canSimulate: chi amministra l'organizzazione attiva, con la sessione del browser. Durante una
// simulazione passa ancora (auth.Authenticate ha ricontrollato chi c'è dietro): così si cambia
// persona senza tornare prima se stessi.
func canSimulate(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return session(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			writeProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		if !p.CanImpersonate() {
			writeProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.TenantAdmin, map[string]any{"perm": rbac.TenantAdmin})
			return
		}
		h(w, r, p)
	})
}

// personal: operazioni sull'identità di chi è entrato (secondo fattore, token API, consensi OAuth,
// cambio di organizzazione). Chi sta simulando un'altra persona non le fa a suo nome: creerebbe un
// accesso che sopravvive alla simulazione. Per il resto vale session (niente token API).
func personal(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return session(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.Impersonator != nil {
			writeProblem(w, r, http.StatusForbidden, "auth.impersonating", auth.ErrImpersonating.Error())
			return
		}
		h(w, r, p)
	})
}

// personalTenant: personal con un tenant attivo.
func personalTenant(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return personal(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			writeProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		h(w, r, p)
	})
}

// impersonatorView è chi sta simulando, in /me: l'interfaccia mostra la barra «Stai vedendo Regia come…».
type impersonatorView struct {
	ReadOnly    bool   `json:"read_only"`
	MemberID    string `json:"member_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

type simulaRole struct {
	Name     string `json:"name"`
	Key      string `json:"key,omitempty"`
	ViaGroup string `json:"via_group,omitempty"`
	Admin    bool   `json:"admin,omitempty"`
}

type simulaObjectRole struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Elements int    `json:"elements"`
}

type simulaUnit struct {
	Name string `json:"name"`
	Role string `json:"role"` // manager | finance_ref | member
}

// simulaPerson è una persona che si può simulare, con ciò che serve a sceglierla: chi è per Regia
// (i profili di «Da fare»), da dove le arrivano i permessi e dove lavora.
type simulaPerson struct {
	MemberID    string             `json:"member_id"`
	DisplayName string             `json:"display_name"`
	Email       string             `json:"email"`
	MemberType  string             `json:"member_type"`
	Admin       bool               `json:"admin"`
	Profiles    []string           `json:"profiles"`
	Roles       []simulaRole       `json:"roles"`
	ObjectRoles []simulaObjectRole `json:"object_roles"`
	Groups      []string           `json:"groups"`
	Teams       []string           `json:"teams"`
	Bodies      []bodyRole         `json:"bodies"`
	Units       []simulaUnit       `json:"units"`
	Supplier    string             `json:"supplier,omitempty"`
	LastLoginAt *time.Time         `json:"last_login_at"`
	// Current: è la persona che si sta simulando adesso.
	Current bool `json:"current"`
}

const simulaPeopleSQL = `
	select m.id::text, m.display_name, coalesce(nullif(m.email, ''), a.email, ''), m.member_type, a.last_login_at,
	  coalesce((select jsonb_agg(jsonb_build_object('name', r.name, 'key', coalesce(r.key, ''), 'via_group', coalesce(g.name, ''),
	                     'admin', r.permissions && array['*', 'tenant.admin']) order by r.name, g.name)
	            from role_assignments ra
	            join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	            left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
	            where ra.space_id is null and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id)))), '[]'),
	  coalesce((select jsonb_agg(jsonb_build_object('key', q.key, 'name', q.name, 'elements', q.n) order by q.name)
	            from (select sr.key, sr.name, count(distinct sh.element_id) n
	                  from stakeholders sh
	                  join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id
	                  join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null
	                  where sh.member_id = m.id or sh.group_id in (select member_groups(m.id))
	                  group by sr.key, sr.name) q), '[]'),
	  coalesce((select jsonb_agg(g.name order by lower(g.name))
	            from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
	            where gm.member_id = m.id and g.system_kind is null), '[]'),
	  coalesce((select jsonb_agg(t.name order by lower(t.name))
	            from team_members tm join teams t on t.tenant_id = tm.tenant_id and t.id = tm.team_id where tm.member_id = m.id), '[]'),
	  coalesce((select jsonb_agg(jsonb_build_object('id', b.id, 'name', b.name,
	                     'role', case when b.chair_id = m.id then 'chair' when b.secretary_id = m.id then 'secretary' else 'member' end)
	                     order by case when b.chair_id = m.id then 0 when b.secretary_id = m.id then 1 else 2 end, b.name)
	            from governance_bodies b
	            where not b.archived and (b.chair_id = m.id or b.secretary_id = m.id
	               or exists (select 1 from governance_body_members bm where bm.tenant_id = b.tenant_id and bm.body_id = b.id and bm.member_id = m.id)
	               or exists (select 1 from governance_body_groups bg where bg.tenant_id = b.tenant_id and bg.body_id = b.id
	                          and bg.group_id in (select member_groups(m.id))))), '[]'),
	  coalesce((select jsonb_agg(jsonb_build_object('name', u.name, 'role', om.role) order by lower(u.name))
	            from org_unit_members om join org_units u on u.tenant_id = om.tenant_id and u.id = om.org_unit_id
	            where om.member_id = m.id and not u.archived), '[]'),
	  coalesce((select sp.name from supplier_members sm join suppliers sp on sp.tenant_id = sm.tenant_id and sp.id = sm.supplier_id
	            where sm.member_id = m.id), '')
	from members m join accounts a on a.id = m.account_id
	where m.status = 'active' and (m.access_until is null or m.access_until > now()) and m.id <> $1
	order by lower(m.display_name) limit 1000`

// simulaPeople elenca le persone che si possono simulare: attive, con un accesso, tranne chi amministra.
func (s *Server) simulaPeople(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	_, realMember := p.Real()
	items := []simulaPerson{}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), simulaPeopleSQL, realMember)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it simulaPerson
			var roles, objectRoles, groups, teams, bodies, units []byte
			if err := rows.Scan(&it.MemberID, &it.DisplayName, &it.Email, &it.MemberType, &it.LastLoginAt,
				&roles, &objectRoles, &groups, &teams, &bodies, &units, &it.Supplier); err != nil {
				return err
			}
			for dst, raw := range map[any][]byte{&it.Roles: roles, &it.ObjectRoles: objectRoles, &it.Groups: groups,
				&it.Teams: teams, &it.Bodies: bodies, &it.Units: units} {
				if err := json.Unmarshal(raw, dst); err != nil {
					return err
				}
			}
			roleKeys := make([]string, 0, len(it.Roles))
			for _, ro := range it.Roles {
				it.Admin = it.Admin || ro.Admin
				if ro.Key != "" {
					roleKeys = append(roleKeys, ro.Key)
				}
			}
			objectKeys := make([]string, 0, len(it.ObjectRoles))
			for _, ro := range it.ObjectRoles {
				objectKeys = append(objectKeys, ro.Key)
			}
			it.Profiles = profilesOf(it.MemberType, roleKeys, objectKeys, it.Teams, len(it.Bodies) > 0)
			it.Current = p.Impersonator != nil && it.MemberID == p.MemberID
			items = append(items, it)
		}
		return rows.Err()
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) simulaStart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ReadOnly bool   `json:"read_only"`
		MemberID string `json:"member_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := s.auth.StartImpersonation(r.Context(), p, in.MemberID, in.ReadOnly, clientIP(r))
	switch {
	case errors.Is(err, auth.ErrImpersonateForbidden):
		writeProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.TenantAdmin, map[string]any{"perm": rbac.TenantAdmin})
	case errors.Is(err, auth.ErrImpersonateTarget):
		problemField(w, r, http.StatusUnprocessableEntity, "impersonation.target", err.Error(), "member_id")
	case errors.Is(err, auth.ErrImpersonateSelf):
		problemField(w, r, http.StatusUnprocessableEntity, "impersonation.self", err.Error(), "member_id")
	case err != nil:
		s.internal(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// simulaStop chiude la simulazione; senza una simulazione in corso non fa nulla.
func (s *Server) simulaStop(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.auth.StopImpersonation(r.Context(), p, clientIP(r)); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
