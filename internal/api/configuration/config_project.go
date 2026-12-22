package configuration

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	setuphttp "regia/internal/api/setup"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/docplan"
	"regia/internal/modules/governance"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
)

func (s *Server) projectConfigRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/settings/project", shared.InTenant(s.projectConfig))
	mux.HandleFunc("GET /api/v1/settings/contents", shared.InTenant(s.configContents))
}

type projectReview struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Scope     string `json:"scope"` // project | work_package
	Mandatory bool   `json:"mandatory"`
	Team      string `json:"team"`
	Template  string `json:"template"`
	CanEdit   bool   `json:"can_edit"`
}

type projectBody struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	KindName string   `json:"kind_name"`
	Where    []string `json:"where"` // gate | change_request
	ByKind   bool     `json:"by_kind"`
	Bookable bool     `json:"bookable"`
	// FromModel: il modello d'avvio che ha portato l'organo (vuoto = creato a mano o prima del registro).
	FromModel string `json:"from_model"`
}

type projectDocs struct {
	Rows      []docplan.Row `json:"rows"`
	GateMode  string        `json:"gate_mode"`
	FromModel string        `json:"from_model"`
}

type projectView struct {
	DefaultTemplate string                   `json:"default_template"`
	AutoFromRequest bool                     `json:"auto_from_request"`
	ToleranceDays   int                      `json:"tolerance_days"`
	TolerancePct    float64                  `json:"tolerance_budget_pct"`
	Templates       []projects.PlanTemplate  `json:"templates"`
	Roles           []projects.RoleRef       `json:"roles"` // ruoli del progetto: chiave → nome, per autori e approvatori dei documenti
	Gate            []*approval.PolicyDetail `json:"gate"`  // «Cancello di fase» e «Change request» del progetto
	Documents       projectDocs              `json:"documents"`
	Reviews         []projectReview          `json:"reviews"`
	ReviewsFrom     string                   `json:"reviews_from_model"`
	Bodies          []projectBody            `json:"bodies"`
	Report          report.Settings          `json:"report"`
	Models          []string                 `json:"models"` // modelli d'avvio applicati
}

// projectConfig restituisce la configurazione dei progetti: modelli di piano, ruoli, cancelli di fase e change request, documenti, valutazioni, organi, rapporto e modelli d'avvio applicati. Serve `element.read`.
func (s *Server) projectConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projectView, error) {
		ctx, a := r.Context(), shared.ActorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		out := &projectView{Templates: []projects.PlanTemplate{}, Roles: []projects.RoleRef{}, Gate: []*approval.PolicyDetail{}, Reviews: []projectReview{},
			Bodies: []projectBody{}, Documents: projectDocs{Rows: []docplan.Row{}}, Models: []string{}}
		if err := s.fillProjectSettings(ctx, tx, a, out); err != nil {
			return nil, err
		}
		models, err := appliedModels(ctx, tx)
		if err != nil {
			return nil, err
		}
		out.Models = models
		if err := s.fillProjectGate(ctx, tx, a, out); err != nil {
			return nil, err
		}
		if err := s.fillProjectDocuments(ctx, tx, a, out, models); err != nil {
			return nil, err
		}
		if err := s.fillProjectReviews(ctx, tx, a, out, models); err != nil {
			return nil, err
		}
		if s.Report != nil {
			if out.Report, err = s.Report.Settings(ctx, tx, a); err != nil {
				return nil, err
			}
		}
		if s.GovernanceService != nil {
			if out.Bodies, err = s.projectBodies(ctx, tx, a, out.Gate); err != nil {
				return nil, err
			}
		}
		return out, nil
	})
}

// fillProjectSettings riempie ruoli, impostazioni e modelli di piano non archiviati del progetto.
func (s *Server) fillProjectSettings(ctx context.Context, tx pgx.Tx, a engine.Actor, out *projectView) error {
	if s.Projects == nil {
		return nil
	}
	st, err := s.Projects.SettingsFor(ctx, tx, a)
	if err != nil {
		return err
	}
	out.Roles = st.AvailableRoles
	out.DefaultTemplate, out.AutoFromRequest, out.ToleranceDays, out.TolerancePct = st.DefaultTemplate, st.AutoFromRequest, st.ToleranceDays, st.ToleranceBudgetPct
	tpls, err := s.Projects.PlanTemplates(ctx, tx, a)
	if err != nil {
		return err
	}
	for _, t := range tpls {
		if !t.Archived {
			out.Templates = append(out.Templates, t)
		}
	}
	return nil
}

// fillProjectGate riempie le politiche del cancello di fase e delle change request.
func (s *Server) fillProjectGate(ctx context.Context, tx pgx.Tx, a engine.Actor, out *projectView) error {
	if s.Approvals == nil {
		return nil
	}
	for _, area := range []string{approval.AreaProjectGate, approval.AreaChangeRequest} {
		list, err := s.Approvals.Policies(ctx, tx, a, approval.PolicyFilter{Area: area})
		if err != nil {
			return err
		}
		for _, sum := range list {
			if sum.Area != area {
				continue
			}
			d, err := s.Approvals.PolicyByID(ctx, tx, a, sum.ID)
			if err != nil {
				return err
			}
			out.Gate = append(out.Gate, d)
		}
	}
	return nil
}

// fillProjectDocuments riempie il piano dei documenti e l'origine dal modello regolato.
func (s *Server) fillProjectDocuments(ctx context.Context, tx pgx.Tx, a engine.Actor, out *projectView, models []string) error {
	if s.DocumentPlan == nil {
		return nil
	}
	pk, err := s.DocumentPlan.Config(ctx, tx, a)
	if err != nil {
		return err
	}
	for _, row := range pk.Rows {
		if !row.Archived {
			out.Documents.Rows = append(out.Documents.Rows, row)
		}
	}
	if pk.Settings != nil {
		out.Documents.GateMode = pk.Settings.GateMode
	}
	if slices.Contains(models, "regulated_sdlc") && len(out.Documents.Rows) > 0 {
		out.Documents.FromModel = "regulated_sdlc"
	}
	return nil
}

// fillProjectReviews riempie le valutazioni di progetto e di work package e il modello da cui vengono.
func (s *Server) fillProjectReviews(ctx context.Context, tx pgx.Tx, a engine.Actor, out *projectView, models []string) error {
	if s.Reviews == nil {
		return nil
	}
	types, err := s.Reviews.Types(ctx, tx, a)
	if err != nil {
		return err
	}
	for _, t := range types {
		if t.Archived || (t.Scope != "project" && t.Scope != "work_package") {
			continue
		}
		tpl := ""
		if t.Template != nil {
			tpl = *t.Template
		}
		out.Reviews = append(out.Reviews, projectReview{Key: t.Key, Name: t.Name, Scope: t.Scope, Mandatory: t.Mandatory, Team: t.Unit, Template: tpl, CanEdit: t.CanEdit})
	}
	switch {
	case slices.Contains(models, "regulated_sdlc") && len(out.Reviews) > 0:
		out.ReviewsFrom = "regulated_sdlc"
	case slices.Contains(models, "lean_demand") && len(out.Reviews) > 0:
		out.ReviewsFrom = "lean_demand"
	}
	return nil
}

// appliedModels: le chiavi dei modelli d'avvio applicati, in ordine di applicazione.
func appliedModels(ctx context.Context, tx pgx.Tx) ([]string, error) {
	keys, err := setup.AppliedModelKeysByDate(ctx, tx)
	if keys == nil {
		keys = []string{}
	}
	return keys, err
}

// projectBodies: gli organi che le regole del cancello e delle change request nominano, per id o per tipo.
func (s *Server) projectBodies(ctx context.Context, tx pgx.Tx, a engine.Actor, gate []*approval.PolicyDetail) ([]projectBody, error) {
	bodies, err := s.GovernanceService.Bodies(ctx, tx, a, false)
	if err != nil {
		return nil, err
	}
	origin, err := bodyOrigins(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []projectBody{}
	idx := map[string]int{}
	add := func(b governance.Body, where string, byKind bool) {
		i, ok := idx[b.ID]
		if !ok {
			i = len(out)
			idx[b.ID] = i
			out = append(out, projectBody{ID: b.ID, Name: b.Name, KindName: b.KindName, Where: []string{}, ByKind: byKind, Bookable: b.Bookable, FromModel: origin[b.Name]})
		}
		if !slices.Contains(out[i].Where, where) {
			out[i].Where = append(out[i].Where, where)
		}
	}
	for _, d := range gate {
		where := "gate"
		if d.Area == approval.AreaChangeRequest {
			where = "change_request"
		}
		for _, rule := range d.Rules.Rules {
			for _, st := range rule.Steps {
				for _, ap := range st.Approvers {
					if ap.Body == "" {
						continue
					}
					for _, b := range bodies {
						if b.ID == ap.Body {
							add(b, where, false)
							break
						}
					}
					if !engine.IsUUID(ap.Body) {
						// Per tipo: decide il primo organo non archiviato di quel tipo.
						for _, b := range bodies {
							if b.Kind == ap.Body {
								add(b, where, true)
								break
							}
						}
					}
				}
			}
		}
	}
	return out, nil
}

// bodyOrigins: nome dell'organo → modello d'avvio che lo ha portato (dal registro delle applicazioni).
func bodyOrigins(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	byKey, err := setup.BodyModels(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range setuphttp.SetupCatalogItem {
		for _, b := range m.Bodies {
			if model, ok := byKey[b.Key]; ok {
				out[b.It], out[b.En] = model, model
			}
		}
	}
	return out, nil
}

// contenuto è una voce dell'indice: cosa è, dove sta e chi lo gestisce. Il filtro per parole lo fa l'interfaccia,
// che conosce anche le etichette tradotte («cancello» trova la regola dei cancelli di fase).
type contenuto struct {
	Kind    string `json:"kind"` // policy | phase | field | body | review | document | gate
	ID      string `json:"id"`
	Name    string `json:"name"`
	Context string `json:"context"` // il resto della frase: modello di piano, tipo, ambiente…
	// Area: l'area della politica (chi.approva.area.*), per scriverne il nome.
	Area string `json:"area,omitempty"`
	// Hash: ancora nella pagina di arrivo, quando c'è.
	Hash    string   `json:"hash,omitempty"`
	CanEdit bool     `json:"can_edit"`
	Owners  []string `json:"owners"`
}

// configContents elenca i contenuti configurabili dell'organizzazione (politiche di approvazione, fasi, documenti, campi, organi, valutazioni, cancelli di rilascio), con i loro responsabili e se chi chiama può modificarli. Serve `element.read`.
func (s *Server) configContents(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), shared.ActorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		items := []contenuto{}
		admin := a.Has("tenant.admin")
		steps := []func() error{
			func() (err error) { items, err = s.policyContents(ctx, tx, a, items); return },
			func() (err error) { items, err = s.phaseContents(ctx, tx, a, admin, items); return },
			func() (err error) { items, err = s.documentContents(ctx, tx, a, admin, items); return },
			func() (err error) { items, err = fieldContents(ctx, tx, admin || a.Has("fields.admin"), items); return },
			func() (err error) { items, err = s.bodyContents(ctx, tx, a, items); return },
			func() (err error) { items, err = s.reviewContents(ctx, tx, a, items); return },
			func() (err error) {
				items, err = gateContents(ctx, tx, admin || a.Has("devsecops.admin"), items)
				return
			},
		}
		for _, step := range steps {
			if err := step(); err != nil {
				return nil, err
			}
		}
		return itemsOut[contenuto]{Items: items}, nil
	})
}

// policyContents aggiunge le politiche di approvazione, con i loro responsabili.
func (s *Server) policyContents(ctx context.Context, tx pgx.Tx, a engine.Actor, items []contenuto) ([]contenuto, error) {
	if s.Approvals == nil {
		return items, nil
	}
	list, err := s.Approvals.Policies(ctx, tx, a, approval.PolicyFilter{})
	if err != nil {
		return nil, err
	}
	for _, pol := range list {
		owners := []string{}
		for _, m := range pol.ManagedBy {
			owners = append(owners, m.Name)
		}
		items = append(items, contenuto{Kind: "policy", ID: pol.ID, Name: pol.Name, Area: pol.Area, Context: pol.Stage, Hash: "chi-approva-" + pol.ID, CanEdit: pol.CanEdit, Owners: owners})
	}
	return items, nil
}

// phaseContents aggiunge le fasi dei modelli di piano non archiviati.
func (s *Server) phaseContents(ctx context.Context, tx pgx.Tx, a engine.Actor, admin bool, items []contenuto) ([]contenuto, error) {
	if s.Projects == nil {
		return items, nil
	}
	tpls, err := s.Projects.PlanTemplates(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	for _, t := range tpls {
		if t.Archived {
			continue
		}
		for _, ph := range t.Phases {
			items = append(items, contenuto{Kind: "phase", ID: t.Key + "/" + ph.Name, Name: ph.Name, Context: t.Name, CanEdit: admin && !t.System, Owners: []string{}})
		}
	}
	return items, nil
}

// documentContents aggiunge i documenti del piano non archiviati.
func (s *Server) documentContents(ctx context.Context, tx pgx.Tx, a engine.Actor, admin bool, items []contenuto) ([]contenuto, error) {
	if s.DocumentPlan == nil {
		return items, nil
	}
	pk, err := s.DocumentPlan.Config(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	for _, row := range pk.Rows {
		if !row.Archived {
			items = append(items, contenuto{Kind: "document", ID: row.Key, Name: row.Name, Context: row.Phase, CanEdit: admin, Owners: []string{}})
		}
	}
	return items, nil
}

// fieldContents aggiunge i campi personalizzati.
func fieldContents(ctx context.Context, tx pgx.Tx, canFields bool, items []contenuto) ([]contenuto, error) {
	fields, err := engine.CustomFieldNames(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		items = append(items, contenuto{Kind: "field", ID: f.Key, Name: f.Name, CanEdit: canFields, Owners: []string{}})
	}
	return items, nil
}

// bodyContents aggiunge gli organi di governo, con i loro responsabili.
func (s *Server) bodyContents(ctx context.Context, tx pgx.Tx, a engine.Actor, items []contenuto) ([]contenuto, error) {
	if s.GovernanceService == nil {
		return items, nil
	}
	bodies, err := s.GovernanceService.Bodies(ctx, tx, a, false)
	if err != nil {
		return nil, err
	}
	for _, b := range bodies {
		owners, err := ownersOf(ctx, tx, "governance", "governance_body", b.ID)
		if err != nil {
			return nil, err
		}
		items = append(items, contenuto{Kind: "body", ID: b.ID, Name: b.Name, Context: b.KindName, CanEdit: b.CanEdit, Owners: owners})
	}
	return items, nil
}

// reviewContents aggiunge i tipi di valutazione non archiviati, con i loro responsabili.
func (s *Server) reviewContents(ctx context.Context, tx pgx.Tx, a engine.Actor, items []contenuto) ([]contenuto, error) {
	if s.Reviews == nil {
		return items, nil
	}
	types, err := s.Reviews.Types(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		if t.Archived {
			continue
		}
		owners, err := ownersOf(ctx, tx, "reviews", "review_type", t.Key)
		if err != nil {
			return nil, err
		}
		items = append(items, contenuto{Kind: "review", ID: t.Key, Name: t.Name, Context: t.Scope, CanEdit: t.CanEdit, Owners: owners})
	}
	return items, nil
}

// gateContents aggiunge i gate di rilascio per ambiente: la pagina è di chi amministra DevSecOps.
func gateContents(ctx context.Context, tx pgx.Tx, allowed bool, items []contenuto) ([]contenuto, error) {
	if !allowed {
		return items, nil
	}
	gates, err := devsecops.GateEnvironments(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, g := range gates {
		items = append(items, contenuto{Kind: "gate", ID: g.ID, Name: g.Environment, CanEdit: true, Owners: []string{}})
	}
	return items, nil
}

// ownersOf: i responsabili di un oggetto o di tutta l'area (incarichi di gestore), per nome.
func ownersOf(ctx context.Context, tx pgx.Tx, area, kind, key string) ([]string, error) {
	return engine.ConfigOwnerLabels(ctx, tx, area, kind, key)
}
