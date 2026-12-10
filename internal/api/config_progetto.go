package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance"
	"regia/internal/modules/pianodoc"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
)

// Configurazione per oggetto: «Progetto» in sola lettura e indice dei contenuti della Configurazione.
//
//	GET /api/v1/configurazione/progetto    come funziona il progetto qui: fasi e cancelli, documenti, valutazioni,
//	                                       organi, status report, e da quale modello d'avvio viene ogni pezzo
//	GET /api/v1/configurazione/contenuti   indice leggero dei contenuti (regole di «Chi approva», fasi dei modelli
//	                                       di piano, campi, organi, valutazioni, documenti del piano, gate di
//	                                       rilascio) con dove si modificano e chi li gestisce
//
// Entrambe si leggono con element.read (come le pagine di configurazione che riuniscono). Non scrivono nulla:
// le modifiche restano nelle pagine di oggi.

func (s *Server) configProgettoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/configurazione/progetto", inTenant(s.configProgetto))
	mux.HandleFunc("GET /api/v1/configurazione/contenuti", inTenant(s.configContenuti))
}

type progettoReview struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Scope     string `json:"scope"` // project | work_package
	Mandatory bool   `json:"mandatory"`
	Team      string `json:"team"`
	Template  string `json:"template"`
	CanEdit   bool   `json:"can_edit"`
}

type progettoBody struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	KindName string   `json:"kind_name"`
	Where    []string `json:"where"` // gate | change_request
	ByKind   bool     `json:"by_kind"`
	Bookable bool     `json:"bookable"`
	// FromModel: il modello d'avvio che ha portato l'organo (vuoto = creato a mano o prima del registro).
	FromModel string `json:"from_model"`
}

type progettoDocs struct {
	Rows      []pianodoc.Row `json:"rows"`
	GateMode  string         `json:"gate_mode"`
	FromModel string         `json:"from_model"`
}

type progettoView struct {
	DefaultTemplate string                   `json:"default_template"`
	AutoFromRequest bool                     `json:"auto_from_request"`
	ToleranceDays   int                      `json:"tolerance_days"`
	TolerancePct    float64                  `json:"tolerance_budget_pct"`
	Templates       []projects.PlanTemplate  `json:"templates"`
	Roles           []projects.RoleRef       `json:"roles"` // ruoli del progetto: chiave → nome, per autori e approvatori dei documenti
	Gate            []*approval.PolicyDetail `json:"gate"`  // «Cancello di fase» e «Change request» del progetto
	Documents       progettoDocs             `json:"documents"`
	Reviews         []progettoReview         `json:"reviews"`
	ReviewsFrom     string                   `json:"reviews_from_model"`
	Bodies          []progettoBody           `json:"bodies"`
	Report          report.Settings          `json:"report"`
	Models          []string                 `json:"models"` // modelli d'avvio applicati
}

func (s *Server) configProgetto(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*progettoView, error) {
		ctx, a := r.Context(), actorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		out := &progettoView{Templates: []projects.PlanTemplate{}, Roles: []projects.RoleRef{}, Gate: []*approval.PolicyDetail{}, Reviews: []progettoReview{},
			Bodies: []progettoBody{}, Documents: progettoDocs{Rows: []pianodoc.Row{}}, Models: []string{}}
		if s.proj != nil {
			st, err := s.proj.SettingsFor(ctx, tx, a)
			if err != nil {
				return nil, err
			}
			out.Roles = st.AvailableRoles
			out.DefaultTemplate, out.AutoFromRequest, out.ToleranceDays, out.TolerancePct = st.DefaultTemplate, st.AutoFromRequest, st.ToleranceDays, st.ToleranceBudgetPct
			tpls, err := s.proj.PlanTemplates(ctx, tx, a)
			if err != nil {
				return nil, err
			}
			for _, t := range tpls {
				if !t.Archived {
					out.Templates = append(out.Templates, t)
				}
			}
		}
		models, err := appliedModels(ctx, tx)
		if err != nil {
			return nil, err
		}
		out.Models = models
		if s.approvals != nil {
			for _, area := range []string{approval.AreaProjectGate, approval.AreaChangeRequest} {
				list, err := s.approvals.Policies(ctx, tx, a, approval.PolicyFilter{Area: area})
				if err != nil {
					return nil, err
				}
				for _, sum := range list {
					if sum.Area != area {
						continue
					}
					d, err := s.approvals.PolicyByID(ctx, tx, a, sum.ID)
					if err != nil {
						return nil, err
					}
					out.Gate = append(out.Gate, d)
				}
			}
		}
		if s.pdoc != nil {
			pk, err := s.pdoc.Config(ctx, tx, a)
			if err != nil {
				return nil, err
			}
			for _, row := range pk.Rows {
				if !row.Archived {
					out.Documents.Rows = append(out.Documents.Rows, row)
				}
			}
			if pk.Settings != nil {
				out.Documents.GateMode = pk.Settings.GateMode
			}
			if slices.Contains(models, "sdlc_regolato") && len(out.Documents.Rows) > 0 {
				out.Documents.FromModel = "sdlc_regolato"
			}
		}
		if s.reviews != nil {
			types, err := s.reviews.Types(ctx, tx, a)
			if err != nil {
				return nil, err
			}
			for _, t := range types {
				if t.Archived || (t.Scope != "project" && t.Scope != "work_package") {
					continue
				}
				tpl := ""
				if t.Template != nil {
					tpl = *t.Template
				}
				out.Reviews = append(out.Reviews, progettoReview{Key: t.Key, Name: t.Name, Scope: t.Scope, Mandatory: t.Mandatory, Team: t.Team, Template: tpl, CanEdit: t.CanEdit})
			}
			switch {
			case slices.Contains(models, "sdlc_regolato") && len(out.Reviews) > 0:
				out.ReviewsFrom = "sdlc_regolato"
			case slices.Contains(models, "demand_snello") && len(out.Reviews) > 0:
				out.ReviewsFrom = "demand_snello"
			}
		}
		if s.report != nil {
			if out.Report, err = s.report.Settings(ctx, tx, a); err != nil {
				return nil, err
			}
		}
		if s.gov != nil {
			if out.Bodies, err = s.progettoBodies(ctx, tx, a, out.Gate); err != nil {
				return nil, err
			}
		}
		return out, nil
	})
}

// appliedModels: le chiavi dei modelli d'avvio applicati, in ordine di applicazione.
func appliedModels(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select key from avvio_applicazioni where kind = 'modello' order by applied_at`)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if keys == nil {
		keys = []string{}
	}
	return keys, err
}

// progettoBodies: gli organi che le regole del cancello e delle change request nominano, per id o per tipo.
func (s *Server) progettoBodies(ctx context.Context, tx pgx.Tx, a engine.Actor, gate []*approval.PolicyDetail) ([]progettoBody, error) {
	bodies, err := s.gov.Bodies(ctx, tx, a, false)
	if err != nil {
		return nil, err
	}
	origin, err := bodyOrigins(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []progettoBody{}
	idx := map[string]int{}
	add := func(b governance.Body, where string, byKind bool) {
		i, ok := idx[b.ID]
		if !ok {
			i = len(out)
			idx[b.ID] = i
			out = append(out, progettoBody{ID: b.ID, Name: b.Name, KindName: b.KindName, Where: []string{}, ByKind: byKind, Bookable: b.Bookable, FromModel: origin[b.Name]})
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
	rows, err := tx.Query(ctx, `select key, model from avvio_applicazioni where kind = 'organo'`)
	if err != nil {
		return nil, err
	}
	byKey := map[string]string{}
	for rows.Next() {
		var k, m string
		if err := rows.Scan(&k, &m); err != nil {
			rows.Close()
			return nil, err
		}
		byKey[k] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range avvioCatalogo {
		for _, b := range m.Bodies {
			if model, ok := byKey[b.Key]; ok {
				out[b.It], out[b.En] = model, model
			}
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Indice dei contenuti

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

func (s *Server) configContenuti(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		ctx, a := r.Context(), actorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		items := []contenuto{}
		admin := a.Has("tenant.admin")
		if s.approvals != nil {
			list, err := s.approvals.Policies(ctx, tx, a, approval.PolicyFilter{})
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
		}
		if s.proj != nil {
			tpls, err := s.proj.PlanTemplates(ctx, tx, a)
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
		}
		if s.pdoc != nil {
			pk, err := s.pdoc.Config(ctx, tx, a)
			if err != nil {
				return nil, err
			}
			for _, row := range pk.Rows {
				if !row.Archived {
					items = append(items, contenuto{Kind: "document", ID: row.Key, Name: row.Name, Context: row.Phase, CanEdit: admin, Owners: []string{}})
				}
			}
		}
		rows, err := tx.Query(ctx, `select key, name from field_defs where not is_system order by lower(name)`)
		if err != nil {
			return nil, err
		}
		canFields := admin || a.Has("fields.admin")
		for rows.Next() {
			var k, n string
			if err := rows.Scan(&k, &n); err != nil {
				rows.Close()
				return nil, err
			}
			items = append(items, contenuto{Kind: "field", ID: k, Name: n, CanEdit: canFields, Owners: []string{}})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if s.gov != nil {
			bodies, err := s.gov.Bodies(ctx, tx, a, false)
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
		}
		if s.reviews != nil {
			types, err := s.reviews.Types(ctx, tx, a)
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
		}
		// Gate di rilascio per ambiente: la pagina è di chi amministra DevSecOps.
		if admin || a.Has("devsecops.admin") {
			rows, err := tx.Query(ctx, `select id::text, environment from gate_policies order by environment`)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var id, env string
				if err := rows.Scan(&id, &env); err != nil {
					rows.Close()
					return nil, err
				}
				items = append(items, contenuto{Kind: "gate", ID: id, Name: env, CanEdit: true, Owners: []string{}})
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, err
			}
		}
		return map[string]any{"items": items}, nil
	})
}

// ownersOf: i responsabili di un oggetto o di tutta l'area (config_owners), per nome.
func ownersOf(ctx context.Context, tx pgx.Tx, area, kind, key string) ([]string, error) {
	rows, err := tx.Query(ctx, `select coalesce(g.name, m.display_name)
		from config_owners o
		left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
		left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
		where o.area = $1 and ((o.kind = '' and o.key = '') or (o.kind = $2 and o.key = $3))
		order by o.kind = '', lower(coalesce(g.name, m.display_name))`, area, kind, key)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return strings.TrimSpace(n) == "" })
	if names == nil {
		names = []string{}
	}
	return names, nil
}
