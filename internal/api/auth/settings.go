package auth

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	devsecopshttp "regia/internal/api/devsecops"
	"regia/internal/api/shared"
	todohttp "regia/internal/api/todo"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/assignments"
	"regia/internal/modules/continuity"
	"regia/internal/modules/demand"
	"regia/internal/modules/discovery"
	"regia/internal/modules/risk"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/tenant"
)

// menuProfile è il profilo di menu legato al ruolo: «auditor» (revisore) per chi ha il ruolo
// auditor, direttamente o da un gruppo, e non può scrivere; chiunque abbia anche un ruolo di
// scrittura vede il menu intero. Vuoto = menu normale.
func (s *Server) menuProfile(ctx context.Context, p *auth.Principal) string {
	if p.TenantID == "" || p.Can(rbac.ElementWrite) || slices.Contains(p.Permissions, rbac.All) {
		return ""
	}
	var has bool
	err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		has, err = tenant.HasAuditorRole(ctx, tx, p.MemberID)
		return err
	})
	if err != nil {
		s.Log.Warn("profilo di menu non disponibile", "error", err, "request_id", shared.RequestID(ctx))
		return ""
	}
	if has {
		return "auditor"
	}
	return ""
}

// decorateMe aggiunge a /me i moduli accesi e il profilo di menu.
func (s *Server) decorateMe(ctx context.Context, p *auth.Principal, out *me) {
	s.decorateOtherTenants(ctx, p, out)
	if out.Active == nil {
		return
	}
	on := map[string]bool{}
	for _, m := range shared.ModuleDefs {
		on[m.Key] = true
	}
	if off, err := s.ModulesOff(ctx, p.TenantID); err != nil {
		s.Log.Warn("moduli del tenant non disponibili", "error", err, "request_id", shared.RequestID(ctx))
	} else {
		for k := range off {
			on[k] = false
		}
	}
	out.Active.Modules = on
	out.Active.MenuProfile = s.menuProfile(ctx, p)
	out.Active.Config = []engine.ConfigMineArea{}
	if err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if out.Active.CVEOnly, out.Active.CVEFeatures, err = shared.CveFocus(ctx, tx, p); err != nil {
			return err
		}
		if on["discovery"] && p.MemberID != "" && p.TokenID == "" {
			if out.Active.Discovery, err = usesDiscovery(ctx, tx, p); err != nil {
				return err
			}
		}
		return loadMemberResponsibilities(ctx, tx, p, out.Active)
	}); err != nil {
		s.Log.Warn("organi della persona non disponibili", "error", err, "request_id", shared.RequestID(ctx))
	}
	if !p.Can(rbac.TenantAdmin) {
		err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
			mine, err := engine.ConfigOf(ctx, tx, engine.Actor{AccountID: p.AccountID, MemberID: p.MemberID, Permissions: p.Permissions})
			if err == nil {
				out.Active.Config = mine.Areas
			}
			return err
		})
		if err != nil {
			s.Log.Warn("aree di configurazione non disponibili", "error", err, "request_id", shared.RequestID(ctx))
		}
	}
}

// usesDiscovery dice se mostrare Discovery: chi può crearne una, ne ha una sua o partecipa a quella di altri.
func usesDiscovery(ctx context.Context, tx pgx.Tx, p *auth.Principal) (bool, error) {
	requests := false
	if p.MemberType == "standard" {
		var err error
		if requests, err = demand.CanOpenRequests(ctx, tx, engine.Actor{MemberID: p.MemberID, Permissions: p.Permissions, Units: p.UnitPermissions}); err != nil {
			return false, err
		}
	}
	return discovery.HasAccess(ctx, tx, p.MemberID, p.Can(rbac.TenantAdmin), requests)
}

func loadMemberResponsibilities(ctx context.Context, tx pgx.Tx, p *auth.Principal, active *activeTenant) error {
	var err error
	if active.Committees, err = todohttp.SitsInBody(ctx, tx, p.MemberID); err != nil {
		return err
	}
	// Solo per chi non legge i registri: agli altri la voce di menu c'è già.
	if p.Can(rbac.ElementRead) && !(p.Can(rbac.RiskRead) && p.Can(rbac.IncidentRead)) && p.MemberID != "" {
		active.OwnRisks, err = risk.HasOwnRegisterItems(ctx, tx, p.MemberID)
		if err != nil {
			return err
		}
	}
	// Il referente di un team segue le vulnerabilità del team anche senza leggerle tutte.
	if p.Can(rbac.ElementRead) && !p.Can(rbac.VulnRead) && p.MemberID != "" {
		if active.LeadsTeam, err = architecture.LeadsTeam(ctx, tx, p.MemberID); err != nil {
			return err
		}
	}
	if p.MemberID != "" && !p.Can(rbac.TenantAdmin) {
		if active.LedUnitKinds, err = assignments.LedUnitKinds(ctx, tx, p.MemberID); err != nil {
			return err
		}
		active.ManagesUnits = len(active.LedUnitKinds) > 0
	}
	a := engine.Actor{MemberID: p.MemberID, Permissions: p.Permissions, Units: p.UnitPermissions}
	if active.OwnerUnits, err = demand.OwnerUnitsOf(ctx, tx, p.MemberID); err != nil {
		return err
	}
	active.RequestUnits, err = demand.RequestUnits(ctx, tx, a)
	return err
}

// getModules elenca i moduli dell'organizzazione e se sono attivi.
func (s *Server) getModules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := shared.ReadModules(r.Context(), tx)
		return modulesBody{Items: items}, err
	})
}

// setModules attiva o disattiva moduli dell'organizzazione (mappa `modules` da chiave a vero/falso).
// Serve essere amministratore dell'organizzazione; un modulo sconosciuto dà 422. Accendere certi moduli (continuità, gestione dei test) ne prepara anche la configurazione.
func (s *Server) setModules(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Modules map[string]bool `json:"modules"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	for k := range in.Modules {
		if _, ok := shared.ModuleByKey(k); !ok {
			shared.ValidationProblem(w, r, "modules."+k, "modulo sconosciuto: "+k)
			return
		}
	}
	defer s.Modules.Forget(p.TenantID)
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		keys := make([]string, 0, len(in.Modules))
		for k := range in.Modules {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			if err := tenant.SetModule(ctx, tx, k, in.Modules[k], p.MemberID); err != nil {
				return nil, err
			}
		}
		// Accendere la continuità la prepara anche (tipi, processi, configurazione): un passo solo.
		if in.Modules["continuity"] {
			if err := continuity.Provision(ctx, tx, p.MemberID); err != nil {
				return nil, err
			}
		}
		// Anche la gestione dei test si prepara quando si accende.
		if in.Modules["testing"] {
			if err := testmgmt.Provision(ctx, tx, p.MemberID); err != nil {
				return nil, err
			}
		}
		if len(keys) > 0 {
			if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "tenant.modules.update", EntityType: "tenant", EntityID: p.TenantID,
				ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)}, in); err != nil {
				return nil, err
			}
		}
		items, err := shared.ReadModules(ctx, tx)
		return modulesBody{Items: items}, err
	})
}

// moduleRoutes registra le rotte dei moduli (chiamata da Handler).
func (s *Server) moduleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tenant/cve-profile", shared.Can(rbac.TenantAdmin, (&devsecopshttp.Server{State: s.State}).GetCVEProfile))
	mux.HandleFunc("PUT /api/v1/tenant/cve-profile", shared.Can(rbac.TenantAdmin, (&devsecopshttp.Server{State: s.State}).SetCVEProfile))
	mux.HandleFunc("POST /api/v1/tenant/cve-gaps/{id}", shared.Can(rbac.TenantAdmin, (&devsecopshttp.Server{State: s.State}).CheckCVEGap))
	mux.HandleFunc("GET /api/v1/tenant/modules", shared.InTenant(s.getModules))
	mux.HandleFunc("PUT /api/v1/tenant/modules", shared.Can(rbac.TenantAdmin, s.setModules))
}

// decorateOtherTenants aggiunge a /me, per il superamministratore, le organizzazioni attive di cui
// non fa parte: le vede nel selettore e ci entra d'ufficio.
func (s *Server) decorateOtherTenants(ctx context.Context, p *auth.Principal, out *me) {
	if !p.IsPlatformAdmin {
		return
	}
	all, err := tenant.ActiveTenants(ctx, s.DB)
	if err != nil {
		s.Log.Warn("organizzazioni dell'istanza non disponibili", "error", err, "request_id", shared.RequestID(ctx))
		return
	}
	mine := map[string]bool{}
	for _, m := range p.Tenants {
		mine[m.TenantID] = true
	}
	for _, t := range all {
		if !mine[t.TenantID] {
			out.OtherTenants = append(out.OtherTenants, t)
		}
	}
}
