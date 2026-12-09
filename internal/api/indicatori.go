package api

import (
	"context"
	"net/http"
	"sort"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
	"regia/internal/modules/sectest"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Indicatori configurabili e monitoraggio per eccezione (ondata 5, C15, piano §4.13). Il catalogo delle misure e il
// calcolo stanno in internal/modules/report (indicator*.go, measures*.go); qui si collegano le misure che dipendono
// da altri moduli (vulnerabilità, progetti), le rotte e il compositore dell'ordine del giorno degli organi di
// monitoraggio. Per aggiungere una misura da un altro modulo basta una chiamata a s.report.RegisterMeasure in
// indicatoriMisure.
func (s *Server) indicatoriInit(mux *http.ServeMux) {
	if s.eng == nil || s.report == nil {
		return
	}
	s.indicatoriMisure()
	mux.HandleFunc("GET /api/v1/indicators", inTenant(s.listIndicators))
	mux.HandleFunc("POST /api/v1/indicators", inTenant(s.createIndicator))
	mux.HandleFunc("GET /api/v1/indicators/catalog", inTenant(s.indicatorCatalog))
	mux.HandleFunc("GET /api/v1/indicators/summary", inTenant(s.indicatorSummary))
	mux.HandleFunc("POST /api/v1/indicators/starter", inTenant(s.addIndicatorStarter))
	mux.HandleFunc("GET /api/v1/indicators/quality-settings", inTenant(s.getQualitySettings))
	mux.HandleFunc("PUT /api/v1/indicators/quality-settings", inTenant(s.putQualitySettings))
	mux.HandleFunc("GET /api/v1/indicators/{id}", inTenant(s.getIndicator))
	mux.HandleFunc("PATCH /api/v1/indicators/{id}", inTenant(s.updateIndicator))
	mux.HandleFunc("DELETE /api/v1/indicators/{id}", inTenant(s.deleteIndicator))
	mux.HandleFunc("POST /api/v1/indicators/{id}/compute", inTenant(s.computeIndicator))
	mux.HandleFunc("GET /api/v1/monitoring", inTenant(s.monitoring))
	if s.gov != nil && s.proj != nil {
		s.gov.Compose(s.composeMonitoring)
	}
}

// systemActor è chi conta per gli indicatori: l'organizzazione intera, non ciò che vede una persona.
var systemActor = engine.Actor{Permissions: []string{"*"}}

// indicatoriMisure registra le misure che dipendono da altri moduli.
func (s *Server) indicatoriMisure() {
	s.report.RegisterMeasure(report.Measure{
		Name: "vulnerabilita_aperte", Stock: true,
		Params: []report.MeasureParam{{Key: "gravita", Kind: report.ParamEnumList, Options: []string{"critical", "high", "medium", "low"}}},
		Run: func(ctx context.Context, tx pgx.Tx, env report.MeasureEnv, p map[string]any) (report.MeasureResult, error) {
			st, err := devsecops.OpenVulnerabilityStats(ctx, tx, report.PList(p, "gravita"), env.Now)
			if err != nil {
				return report.MeasureResult{}, err
			}
			return report.MeasureResult{Count: float64(st.Count), Avg: st.AvgDays, Max: st.MaxDays}, nil
		},
	})
	s.report.RegisterMeasure(report.Measure{
		Name: "progetti_fuori_tolleranza", Stock: true,
		Params: []report.MeasureParam{
			{Key: "ambiti", Kind: report.ParamEnumList, Options: []string{"schedule", "budget", "scope", "quality"}},
			{Key: "tutti", Kind: report.ParamBool},
		},
		Run: func(ctx context.Context, tx pgx.Tx, _ report.MeasureEnv, p map[string]any) (report.MeasureResult, error) {
			pf, err := s.proj.Portfolio(ctx, tx, systemActor, false)
			if err != nil {
				return report.MeasureResult{}, err
			}
			if report.MeasureBool(p, "tutti") {
				return report.MeasureResult{Count: float64(len(pf.Projects))}, nil
			}
			only := map[string]bool{}
			for _, a := range report.PList(p, "ambiti") {
				only[a] = true
			}
			n := 0
			for _, pr := range pf.Projects {
				for _, a := range pr.Signals.OutOfTolerance() {
					if len(only) == 0 || only[a] {
						n++
						break
					}
				}
			}
			return report.MeasureResult{Count: float64(n)}, nil
		},
	})
	// Test di sicurezza periodici (ondata 4, C9): le coppie applicazione e tipo di test scadute; con «richiedenti»
	// tutte quelle che hanno una ripetizione configurata, il denominatore; con «mai_fatti» anche quelle mai eseguite.
	s.report.RegisterMeasure(report.Measure{
		Name: "test_sicurezza_scaduti", Stock: true,
		Params: []report.MeasureParam{
			{Key: "tipi", Kind: report.ParamEnumList, Options: sectest.Kinds},
			{Key: "richiedenti", Kind: report.ParamBool},
			{Key: "mai_fatti", Kind: report.ParamBool},
		},
		Run: func(ctx context.Context, tx pgx.Tx, _ report.MeasureEnv, p map[string]any) (report.MeasureResult, error) {
			if s.sec == nil {
				return report.MeasureResult{}, nil
			}
			c, err := s.sec.CountDue(ctx, tx, report.PList(p, "tipi"))
			if err != nil {
				return report.MeasureResult{}, err
			}
			switch {
			case report.MeasureBool(p, "richiedenti"):
				return report.MeasureResult{Count: float64(c.Required)}, nil
			case report.MeasureBool(p, "mai_fatti"):
				return report.MeasureResult{Count: float64(c.Overdue + c.Never)}, nil
			}
			return report.MeasureResult{Count: float64(c.Overdue)}, nil
		},
	})
}

// ---------------------------------------------------------------------------
// Indicatori

func (s *Server) listIndicators(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		items, err := s.report.Indicators(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		have := map[string]bool{}
		for _, it := range items {
			have[it.Key] = true
		}
		missing := 0
		for _, k := range report.StarterKeys() {
			if !have[k] {
				missing++
			}
		}
		return map[string]any{"items": nonNil(items), "can_configure": report.CanConfigureIndicators(a), "starter_missing": missing}, nil
	})
}

func nonNil(l []*report.IndicatorView) []*report.IndicatorView {
	if l == nil {
		return []*report.IndicatorView{}
	}
	return l
}

func (s *Server) getIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.report.GetIndicator(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) createIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.IndicatorInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.report.CreateIndicator(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) updateIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.IndicatorInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.report.UpdateIndicator(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deleteIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.report.DeleteIndicator(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) computeIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.report.Compute(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) addIndicatorStarter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		added, err := s.report.AddStarter(r.Context(), tx, actorOf(r, p))
		if added == nil {
			added = []string{}
		}
		return map[string]any{"added": added, "skipped": len(report.StarterKeys()) - len(added)}, err
	})
}

// indicatorSummary: quanti indicatori sono fuori soglia, per la riga del cruscotto.
func (s *Server) indicatorSummary(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.report.Indicators(r.Context(), tx, actorOf(r, p))
		if err != nil {
			return nil, err
		}
		out := map[string]int{"alert": 0, "warn": 0, "ok": 0, "nodata": 0, "total": 0}
		for _, it := range items {
			if !it.Enabled {
				continue
			}
			st := "nodata"
			if it.Current != nil {
				st = it.Current.Status
			}
			out[st]++
			out["total"]++
		}
		return map[string]any{"alert": out["alert"], "warn": out["warn"], "ok": out["ok"], "nodata": out["nodata"], "total": out["total"], "off_threshold": out["alert"] + out["warn"]}, nil
	})
}

// indicatorCatalog: le misure con i parametri dichiarati e ciò che l'editor deve proporre (tipi di valutazione, campi).
func (s *Server) indicatorCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		type measure struct {
			Name      string                `json:"name"`
			Params    []report.MeasureParam `json:"params"`
			Breakdown bool                  `json:"breakdown"`
			Stock     bool                  `json:"stock"`
		}
		var ms []measure
		for _, m := range s.report.Measures() {
			params := m.Params
			if params == nil {
				params = []report.MeasureParam{}
			}
			ms = append(ms, measure{Name: m.Name, Params: params, Breakdown: m.Breakdown, Stock: m.Stock})
		}
		type choice struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		}
		rows, err := tx.Query(r.Context(), `select key, name from review_types where not archived order by name`)
		if err != nil {
			return nil, err
		}
		reviewTypes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (choice, error) {
			var c choice
			return c, r.Scan(&c.Key, &c.Name)
		})
		if err != nil {
			return nil, err
		}
		rows, err = tx.Query(r.Context(), `select key, name from field_defs where data_type in ('enum','state','string','boolean') and not is_multi order by name`)
		if err != nil {
			return nil, err
		}
		fields, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (choice, error) {
			var c choice
			return c, r.Scan(&c.Key, &c.Name)
		})
		if err != nil {
			return nil, err
		}
		sort.SliceStable(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
		return map[string]any{
			"measures": ms, "review_types": reviewTypes, "fields": fields,
			"aggregates": []string{"ratio", "count", "avg", "max"}, "units": []string{"percent", "count", "days"},
			"periods":    []string{"month", "quarter", "year", "rolling_30", "rolling_90", "now"},
			"directions": []string{"higher_better", "lower_better"},
		}, nil
	})
}

// ---------------------------------------------------------------------------
// Soglia del semaforo di qualità

func (s *Server) getQualitySettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		n, err := projects.QualityThreshold(r.Context(), tx)
		return map[string]any{"quality_blockers_max": n, "can_configure": report.CanConfigureIndicators(a)}, err
	})
}

func (s *Server) putQualitySettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Max int `json:"quality_blockers_max"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		if err := projects.SetQualityThreshold(r.Context(), tx, a, in.Max); err != nil {
			return nil, err
		}
		err := audit.Append(r.Context(), tx, audit.Event{Action: "report.indicator.quality", EntityType: "project_settings",
			ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: map[string]any{"quality_blockers_max": in.Max}})
		return map[string]any{"quality_blockers_max": in.Max, "can_configure": true}, err
	})
}

// ---------------------------------------------------------------------------
// Monitoraggio per eccezione

type monitoringProject struct {
	projects.PortfolioProject
	// Out: gli ambiti fuori tolleranza (schedule, budget, scope, quality).
	Out []string `json:"out"`
}

// monitoring: in alto gli indicatori fuori soglia; sotto i progetti fuori tolleranza con il motivo; infine speso e
// previsto dei progetti che hanno un budget visibile a chi legge.
func (s *Server) monitoring(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		all, err := s.report.Indicators(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		out := []*report.IndicatorView{}
		for _, it := range all {
			if it.Enabled && it.Current != nil && (it.Current.Status == "alert" || it.Current.Status == "warn") {
				out = append(out, it)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Current.Status == "alert" && out[j].Current.Status != "alert" })
		pf, err := s.proj.Portfolio(r.Context(), tx, a, false)
		if err != nil {
			return nil, err
		}
		pr, budgets := []monitoringProject{}, []projects.PortfolioProject{}
		for _, row := range pf.Projects {
			if o := row.Signals.OutOfTolerance(); len(o) > 0 {
				pr = append(pr, monitoringProject{PortfolioProject: row, Out: o})
			}
			if row.Budget != nil {
				budgets = append(budgets, row)
			}
		}
		sort.SliceStable(pr, func(i, j int) bool { return len(pr[i].Out) > len(pr[j].Out) })
		return map[string]any{"indicators": out, "projects": pr, "budgets": budgets, "projects_total": len(pf.Projects)}, nil
	})
}

// composeMonitoring: gli organi di tipo «monitoring» (per esempio la riunione di avanzamento) ricevono alla
// convocazione i progetti fuori tolleranza come punti «per informazione». Un progetto già tra i punti ancora aperti
// di un'altra seduta dello stesso organo non si ripete; nella stessa seduta lo evita l'iscrizione.
func (s *Server) composeMonitoring(ctx context.Context, tx pgx.Tx, _ engine.Actor, c governance.ComposeContext) ([]governance.AgendaPoint, error) {
	if c.BodyKind != "monitoring" {
		return nil, nil
	}
	pf, err := s.proj.Portfolio(ctx, tx, systemActor, false)
	if err != nil {
		return nil, err
	}
	var out []governance.AgendaPoint
	for _, row := range pf.Projects {
		if len(row.Signals.OutOfTolerance()) == 0 {
			continue
		}
		var pending bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
			where i.element_id::text = $1 and i.outcome is null and m.body_id::text = $2 and m.id::text <> $3 and m.status in ('planned', 'convened'))`,
			row.ID, c.BodyID, c.MeetingID).Scan(&pending); err != nil {
			return nil, err
		}
		if !pending {
			out = append(out, governance.AgendaPoint{ElementID: row.ID, Purpose: governance.PurposeInfo})
		}
	}
	return out, nil
}
