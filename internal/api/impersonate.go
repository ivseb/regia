package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Simulare un utente (docs/impersonate-user.md, auth/impersonate.go): chi amministra l'organizzazione sceglie
// una persona, legge chi è per Regia (ruoli, gruppi, team, organi) ed entra nei suoi panni. Da quel
// momento ogni richiesta è della persona simulata, con i suoi permessi e la sua visibilità, finché
// chi amministra non torna se stesso. L'audit dice sempre chi c'era davvero.

func (s *Server) simulateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/impersonation/people", canSimulate(s.simulatePeople))
	mux.HandleFunc("POST /api/v1/admin/impersonation", canSimulate(s.simulateStart))
	mux.HandleFunc("DELETE /api/v1/admin/impersonation", session(s.simulateStop))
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

type simulateRole struct {
	Name     string `json:"name"`
	Key      string `json:"key,omitempty"`
	ViaGroup string `json:"via_group,omitempty"`
	Admin    bool   `json:"admin,omitempty"`
}

type simulateObjectRole struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Elements int    `json:"elements"`
}

type simulateUnit struct {
	Name string `json:"name"`
	Role string `json:"role"` // manager | finance_ref | member
}

// simulatePerson è una persona che si può simulare, con ciò che serve a sceglierla: chi è per Regia
// (i profili di «Da fare»), da dove le arrivano i permessi e dove lavora.
type simulatePerson struct {
	MemberID    string               `json:"member_id"`
	DisplayName string               `json:"display_name"`
	Email       string               `json:"email"`
	MemberType  string               `json:"member_type"`
	Admin       bool                 `json:"admin"`
	Profiles    []string             `json:"profiles"`
	Roles       []simulateRole       `json:"roles"`
	ObjectRoles []simulateObjectRole `json:"object_roles"`
	Groups      []string             `json:"groups"`
	Teams       []string             `json:"teams"`
	Bodies      []bodyRole           `json:"bodies"`
	Units       []simulateUnit       `json:"units"`
	Supplier    string               `json:"supplier,omitempty"`
	LastLoginAt *time.Time           `json:"last_login_at"`
	// Current: è la persona che si sta simulando adesso.
	Current bool `json:"current"`
}

// simulatePeople elenca le persone che si possono simulare: attive, con un accesso, tranne chi amministra.
func (s *Server) simulatePeople(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	_, realMember := p.Real()
	items := []simulatePerson{}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := admin.SimulablePeople(r.Context(), tx, realMember)
		if err != nil {
			return err
		}
		for _, row := range rows {
			it := simulatePerson{MemberID: row.MemberID, DisplayName: row.DisplayName, Email: row.Email, MemberType: row.MemberType,
				Supplier: row.Supplier, LastLoginAt: row.LastLoginAt}
			for dst, raw := range map[any][]byte{&it.Roles: row.Roles, &it.ObjectRoles: row.ObjectRoles, &it.Groups: row.Groups,
				&it.Teams: row.Teams, &it.Bodies: row.Bodies, &it.Units: row.Units} {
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
		return nil
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) simulateStart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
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

// simulateStop chiude la simulazione; senza una simulazione in corso non fa nulla.
func (s *Server) simulateStop(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.auth.StopImpersonation(r.Context(), p, clientIP(r)); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
