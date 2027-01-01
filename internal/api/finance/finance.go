package finance

import (
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/importprofile"
	"regia/internal/modules/finance/registries"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

func (s *Server) financeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/finance", shared.InTenant(s.requestFinance))
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/budget", shared.InTenant(s.requestBudget))
	mux.HandleFunc("PUT /api/v1/demand/requests/{ref}/budget", shared.InTenant(s.saveRequestBudget))
	mux.HandleFunc("DELETE /api/v1/demand/requests/{ref}/budget", shared.InTenant(s.deleteRequestBudget))
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/ev", shared.InTenant(s.getProjectEV))
	mux.HandleFunc("PUT /api/v1/demand/requests/{ref}/ev", shared.InTenant(s.saveProjectEV))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/ev/snapshots", shared.InTenant(s.takeEVSnapshot))

	fr := func(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return shared.Can(rbac.FinanceRead, h)
	}
	mux.HandleFunc("GET /api/v1/finance/overview", fr(s.financeOverview))
	mux.HandleFunc("PUT /api/v1/finance/settings", fr(s.financeSettings))
	mux.HandleFunc("POST /api/v1/finance/fiscal-years", fr(s.saveFiscalYear))
	mux.HandleFunc("PATCH /api/v1/finance/fiscal-years/{id}", fr(s.saveFiscalYear))
	mux.HandleFunc("POST /api/v1/finance/categories", fr(s.saveCategory))
	mux.HandleFunc("PATCH /api/v1/finance/categories/{id}", fr(s.saveCategory))
	mux.HandleFunc("POST /api/v1/finance/funding-sources", fr(s.createFundingSource))
	mux.HandleFunc("PATCH /api/v1/finance/funding-sources/{id}", fr(s.updateFundingSource))
	mux.HandleFunc("GET /api/v1/finance/exchange-rates", fr(s.listExchangeRates))
	mux.HandleFunc("PUT /api/v1/finance/exchange-rates", fr(s.setExchangeRate))
	mux.HandleFunc("DELETE /api/v1/finance/exchange-rates/{currency}/{valid_on}", fr(s.deleteExchangeRate))

	mux.HandleFunc("GET /api/v1/finance/budgets", fr(s.listBudgets))
	mux.HandleFunc("POST /api/v1/finance/budgets", fr(s.createBudget))
	mux.HandleFunc("GET /api/v1/finance/budgets/{id}", fr(s.getBudget))
	mux.HandleFunc("PUT /api/v1/finance/budgets/{id}/lines", fr(s.saveBudgetLines))
	mux.HandleFunc("POST /api/v1/finance/budgets/{id}/submit", fr(s.submitBudget))
	mux.HandleFunc("DELETE /api/v1/finance/budgets/{id}", fr(s.deleteBudget))
	mux.HandleFunc("GET /api/v1/finance/transfers", fr(s.listTransfers))
	mux.HandleFunc("POST /api/v1/finance/transfers", fr(s.createTransfer))
	mux.HandleFunc("POST /api/v1/finance/transfers/preview", fr(s.previewTransfer))

	mux.HandleFunc("GET /api/v1/finance/works", fr(s.listWorks))
	mux.HandleFunc("GET /api/v1/finance/costs", fr(s.listCosts))
	mux.HandleFunc("POST /api/v1/finance/costs", fr(s.createCost))
	mux.HandleFunc("PUT /api/v1/finance/costs/{id}", fr(s.updateCost))
	mux.HandleFunc("PUT /api/v1/finance/costs/{id}/closed", fr(s.setOrderClosed))
	mux.HandleFunc("DELETE /api/v1/finance/costs/{id}", fr(s.deleteCost))
	mux.HandleFunc("GET /api/v1/finance/work-logs", fr(s.listWorkLogs))
	mux.HandleFunc("POST /api/v1/finance/work-logs", fr(s.createWorkLog))
	mux.HandleFunc("DELETE /api/v1/finance/work-logs/{id}", fr(s.deleteWorkLog))
	mux.HandleFunc("POST /api/v1/finance/work-logs/recompute", fr(s.recomputeWorkLogs))
	mux.HandleFunc("GET /api/v1/finance/work-logs/recompute", fr(s.previewRecompute))
	mux.HandleFunc("GET /api/v1/finance/rates", fr(s.listRates))
	mux.HandleFunc("POST /api/v1/finance/rates", fr(s.saveRate))
	mux.HandleFunc("PATCH /api/v1/finance/rates/{id}", fr(s.saveRate))
	mux.HandleFunc("DELETE /api/v1/finance/rates/{id}", fr(s.deleteRate))

	mux.HandleFunc("GET /api/v1/finance/import-profiles", fr(s.listImportProfiles))
	mux.HandleFunc("POST /api/v1/finance/import-profiles", fr(s.saveImportProfile))
	mux.HandleFunc("PUT /api/v1/finance/import-profiles/{id}", fr(s.saveImportProfile))
	mux.HandleFunc("DELETE /api/v1/finance/import-profiles/{id}", fr(s.deleteImportProfile))
	mux.HandleFunc("GET /api/v1/finance/imports", fr(s.listImports))
	mux.HandleFunc("GET /api/v1/finance/imports/{id}", fr(s.getImport))
	mux.HandleFunc("POST /api/v1/finance/imports", fr(s.previewImport))
	mux.HandleFunc("POST /api/v1/finance/imports/sheet", fr(s.readSheet))
	mux.HandleFunc("POST /api/v1/finance/imports/{id}/confirm", fr(s.confirmImport))
	mux.HandleFunc("POST /api/v1/finance/imports/{id}/rollback", fr(s.rollbackImport))

	mux.HandleFunc("GET /api/v1/finance/projects", fr(s.listEVProjects))
}

// financeJSON è tenantJSON con app.finance attivo: si usa solo dietro fr (finance.read).
func financeJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	if !p.Can(rbac.FinanceRead) { // difesa in profondità: le rotte sono già dietro fr
		// Parametro di traduzione dell'errore: chiavi e valori dipendono dal messaggio, quindi una mappa.
		shared.WriteProblemParams(w, r, http.StatusForbidden, "auth.forbidden", "permesso mancante: "+rbac.FinanceRead, map[string]any{"perm": rbac.FinanceRead})
		return
	}
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly, Finance: true}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	shared.WriteJSON(w, status, out)
}

// maxImportBody: un CSV di costi può superare il limite generale dei corpi JSON.
const maxImportBody = 16 << 20

// decodeLargeJSON è decodeJSON con un limite più alto (import CSV).
func decodeLargeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return shared.DecodeJSONLimit(w, r, dst, maxImportBody)
}

// getProjectEV restituisce i dati di valore guadagnato (EV) del progetto di una richiesta.
func (s *Server) getProjectEV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.Project, error) {
		if err := s.requireMoneyVisible(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref")); err != nil {
			return nil, err
		}
		return s.Finance.Project(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// saveProjectEV salva i dati di valore guadagnato (EV) del progetto di una richiesta.
func (s *Server) saveProjectEV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.ProjectInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Project, error) {
		return s.Finance.SaveProject(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// takeEVSnapshot registra un'istantanea del valore guadagnato (EV) del progetto di una richiesta.
func (s *Server) takeEVSnapshot(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.SnapshotInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Project, error) {
		return s.Finance.TakeSnapshot(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

type financeOverview struct {
	Settings       finance.Settings           `json:"settings"`
	FiscalYears    []finance.FiscalYear       `json:"fiscal_years"`
	Categories     []finance.Category         `json:"categories"`
	FundingSources []registries.FundingSource `json:"funding_sources"`
	ImportFields   map[string]string          `json:"import_fields"`
	CanWrite       bool                       `json:"can_write"`
	// Budget gerarchico: impostazioni del tenant e periodi.
	BudgetSettings finance.BudgetSettings `json:"budget_settings"`
	Periods        []finance.Period       `json:"periods"`
}

// financeOverview restituisce il quadro della finanza: impostazioni, anni fiscali, categorie, fonti di finanziamento, campi di importazione, periodi di budget e se chi chiama può scrivere.
func (s *Server) financeOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*financeOverview, error) {
		ctx := r.Context()
		out := &financeOverview{ImportFields: finance.ImportFieldsFor(finance.TargetCosts), CanWrite: p.Can(rbac.FinanceWrite)}
		var err error
		if out.Settings, err = finance.GetSettings(ctx, tx); err != nil {
			return nil, err
		}
		if out.FiscalYears, err = s.Finance.FiscalYears(ctx, tx); err != nil {
			return nil, err
		}
		if out.Categories, err = s.Finance.Categories(ctx, tx); err != nil {
			return nil, err
		}
		if out.FundingSources, err = registries.FundingSources(ctx, tx); err != nil {
			return nil, err
		}
		if out.BudgetSettings, err = finance.GetBudgetSettings(ctx, tx); err != nil {
			return nil, err
		}
		out.Periods, err = s.Finance.Periods(ctx, tx, "")
		return out, err
	})
}

// financeSettings aggiorna le impostazioni della finanza.
func (s *Server) financeSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (finance.Settings, error) {
		return s.Finance.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// saveFiscalYear crea un anno fiscale (senza id nel percorso) o ne modifica uno esistente.
func (s *Server) saveFiscalYear(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.FiscalYearInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.PathValue("id") == "" {
		status = http.StatusCreated
	}
	financeJSON(s, w, r, p, false, status, func(tx pgx.Tx) (*finance.FiscalYear, error) {
		return s.Finance.SaveFiscalYear(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// saveCategory crea una categoria di costo (senza id nel percorso) o ne modifica una esistente.
func (s *Server) saveCategory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in registries.CategoryInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.PathValue("id") == "" {
		status = http.StatusCreated
	}
	financeJSON(s, w, r, p, false, status, func(tx pgx.Tx) (*finance.Category, error) {
		return registries.SaveCategory(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// createFundingSource crea una fonte di finanziamento con nome e codice.
func (s *Server) createFundingSource(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*registries.FundingSource, error) {
		return registries.CreateFundingSource(r.Context(), tx, shared.ActorOf(r, p), in.Name, in.Code)
	})
}

// updateFundingSource rinomina o disattiva una fonte di finanziamento.
func (s *Server) updateFundingSource(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in registries.FundingSourcePatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*registries.FundingSource, error) {
		return registries.UpdateFundingSource(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// listExchangeRates elenca i tassi di cambio, filtrabili per valuta.
func (s *Server) listExchangeRates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := registries.ExchangeRates(r.Context(), tx, r.URL.Query().Get("currency"))
		return listOf(items), err
	})
}

// setExchangeRate imposta un tasso di cambio.
func (s *Server) setExchangeRate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in registries.ExchangeRate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*registries.ExchangeRate, error) {
		return registries.SetExchangeRate(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// deleteExchangeRate toglie un tasso di cambio non ancora usato da nessun costo.
func (s *Server) deleteExchangeRate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, registries.DeleteExchangeRate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("currency"), r.PathValue("valid_on"))
	})
}

// listBudgets elenca i budget, filtrabili per anno fiscale ed elemento. Per impostazione predefinita restituisce solo le versioni correnti; con all=true anche le precedenti.
func (s *Server) listBudgets(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		f := finance.BudgetFilter{FiscalYearID: q.Get("fiscal_year"), CurrentOnly: q.Get("all") != "true"}
		if ref := q.Get("element"); ref != "" {
			el, err := s.Engine.Get(r.Context(), tx, shared.ActorOf(r, p), ref)
			if err != nil {
				return nil, err
			}
			f.ElementID = el.ID
		}
		items, err := s.Finance.Budgets(r.Context(), tx, f)
		return listOf(items), err
	})
}

// createBudget crea un budget in bozza.
func (s *Server) createBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.BudgetInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.Budget, error) {
		return s.Finance.CreateBudget(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getBudget restituisce un budget con le sue righe.
func (s *Server) getBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.Budget, error) {
		return s.Finance.Budget(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// saveBudgetLines sostituisce le righe di un budget, con una nota facoltativa, e restituisce il budget aggiornato.
func (s *Server) saveBudgetLines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note  *string             `json:"note"`
		Lines []finance.LineInput `json:"lines"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Budget, error) {
		return s.Finance.SaveLines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note, in.Lines)
	})
}

// submitBudget presenta un budget per l'approvazione.
func (s *Server) submitBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Budget, error) {
		return s.Finance.Submit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// deleteBudget elimina un budget ancora in bozza.
func (s *Server) deleteBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Finance.DeleteDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listTransfers elenca i trasferimenti di budget, filtrabili per anno fiscale.
func (s *Server) listTransfers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Transfers(r.Context(), tx, r.URL.Query().Get("fiscal_year"))
		return listOf(items), err
	})
}

// createTransfer registra un trasferimento di budget.
func (s *Server) createTransfer(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.TransferInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.Transfer, error) {
		return s.Finance.CreateTransfer(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// listCosts elenca le voci di costo con filtri per elemento, categoria, tipo, origine, periodo e testo; i risultati sono a pagine con cursore.
func (s *Server) listCosts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	f := finance.CostFilter{Element: q.Get("element"), CategoryID: q.Get("category"), Kind: q.Get("kind"), Source: q.Get("source"),
		From: q.Get("from"), To: q.Get("to"), Text: q.Get("q"), Cursor: q.Get("cursor"), Limit: limit, View: q.Get("view")}
	if v := q.Get("orders"); v != "" {
		f.OrderIDs = strings.Split(v, ",")
	}
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.CostPage, error) {
		return s.Finance.Costs(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// listWorks restituisce i soldi dell'esercizio (?fiscal_year=, quello di oggi se manca) e di ogni lavoro; con ?element= solo il suo.
func (s *Server) listWorks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.YearMoney, error) {
		return s.Finance.YearMoneyOf(r.Context(), tx, shared.ActorOf(r, p), q.Get("fiscal_year"), q.Get("element"))
	})
}

// createCost registra una voce di costo.
func (s *Server) createCost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.CostInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.CostEntry, error) {
		return s.Finance.CreateCost(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateCost corregge una voce di costo.
func (s *Server) updateCost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.CostInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.CostEntry, error) {
		return s.Finance.UpdateCost(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// orderClosedInput chiude o riapre un ordine.
type orderClosedInput struct {
	Closed bool `json:"closed"`
}

// setOrderClosed chiude un ordine che non riceverà altre fatture, o lo riapre.
func (s *Server) setOrderClosed(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in orderClosedInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.CostEntry, error) {
		return s.Finance.SetOrderClosed(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Closed)
	})
}

// deleteCost elimina una voce di costo.
func (s *Server) deleteCost(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Finance.DeleteCost(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listWorkLogs elenca le ore registrate, filtrabili per elemento, persona e periodo.
func (s *Server) listWorkLogs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := finance.WorkLogFilter{Element: q.Get("element"), MemberID: q.Get("member"), From: q.Get("from"), To: q.Get("to")}
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.WorkLogs(r.Context(), tx, shared.ActorOf(r, p), f)
		return listOf(items), err
	})
}

// createWorkLog registra ore di lavoro.
func (s *Server) createWorkLog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.WorkLogInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.WorkLog, error) {
		return s.Finance.CreateWorkLog(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// deleteWorkLog elimina una registrazione di ore.
func (s *Server) deleteWorkLog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Finance.DeleteWorkLog(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// recomputeWorkLogs ricalcola il costo delle ore registrate con le tariffe in vigore.
func (s *Server) recomputeWorkLogs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (finance.RecomputeResult, error) {
		return s.Finance.Recompute(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// previewRecompute dice che cosa cambierebbe ricalcolando i costi delle ore o, con without_rate, eliminando quella tariffa.
func (s *Server) previewRecompute(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.RecostPreview, error) {
		return s.Finance.PreviewRecompute(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("without_rate"))
	})
}

// listRates elenca le tariffe.
func (s *Server) listRates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Rates(r.Context(), tx, shared.ActorOf(r, p))
		return listOf(items), err
	})
}

// saveRate crea una tariffa (senza id nel percorso) o ne modifica una esistente.
func (s *Server) saveRate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.RateInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.PathValue("id") == "" {
		status = http.StatusCreated
	}
	financeJSON(s, w, r, p, false, status, func(tx pgx.Tx) (*finance.Rate, error) {
		return s.Finance.SaveRate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deleteRate elimina una tariffa.
func (s *Server) deleteRate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Finance.DeleteRate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listImportProfiles elenca i profili di importazione per i costi o, con target=work_logs, per le ore, insieme ai campi importabili.
func (s *Server) listImportProfiles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		target := r.URL.Query().Get("target") // vuoto = costi; work_logs = ore
		items, err := importprofile.List(r.Context(), tx, target)
		if err != nil {
			return nil, err
		}
		return profileList{Items: items, Fields: finance.ImportFieldsFor(target)}, nil
	})
}

// saveImportProfile crea un profilo di importazione (senza id nel percorso) o ne sostituisce uno esistente.
func (s *Server) saveImportProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in importprofile.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.PathValue("id") == "" {
		status = http.StatusCreated
	}
	financeJSON(s, w, r, p, false, status, func(tx pgx.Tx) (*importprofile.Profile, error) {
		return importprofile.Save(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deleteImportProfile elimina un profilo di importazione.
func (s *Server) deleteImportProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, importprofile.Delete(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listImports elenca le importazioni eseguite, filtrabili per destinazione.
func (s *Server) listImports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Runs(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("target"))
		return listOf(items), err
	})
}

// getImport restituisce il dettaglio di un'importazione.
func (s *Server) getImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.Run, error) {
		return s.Finance.RunDetail(r.Context(), tx, r.PathValue("id"))
	})
}

// previewImport carica un file da importare e ne restituisce l'anteprima; nulla viene scritto finché non si conferma.
func (s *Server) previewImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.ImportInput
	if !decodeLargeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.Run, error) {
		return s.Finance.Preview(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// confirmImport conferma un'importazione dopo l'anteprima.
func (s *Server) confirmImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.ConfirmInput
	if !decodeLargeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Run, error) {
		return s.Finance.Confirm(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// rollbackImport annulla un'importazione già confermata.
func (s *Server) rollbackImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Run, error) {
		return s.Finance.Rollback(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listEVProjects elenca i progetti con i dati di valore guadagnato (EV).
func (s *Server) listEVProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Projects(r.Context(), tx, shared.ActorOf(r, p))
		return listOf(items), err
	})
}

// previewTransfer mostra l'effetto di un trasferimento di budget senza registrarlo.
func (s *Server) previewTransfer(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.TransferInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	financeJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Finance.PreviewTransfer(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}
