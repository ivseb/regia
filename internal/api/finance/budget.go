package finance

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/unitcontents"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// BudgetJSON apre la transazione con il membro che agisce e risponde in JSON.
func BudgetJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly, Finance: p.Can(rbac.FinanceRead), Member: p.MemberID}, func(tx pgx.Tx) error {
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

func (s *Server) budgetRoutes(mux *http.ServeMux) {
	// Organizzazione
	mux.HandleFunc("GET /api/v1/org/units", shared.InTenant(s.orgUnits))
	mux.HandleFunc("POST /api/v1/org/units", shared.InTenant(s.createOrgNode))
	mux.HandleFunc("PATCH /api/v1/org/units/{id}", shared.InTenant(s.updateOrgUnit))
	mux.HandleFunc("POST /api/v1/org/units/{id}/move", shared.InTenant(s.moveOrgUnit))
	mux.HandleFunc("GET /api/v1/org/units/{id}/contents", shared.InTenant(s.orgUnitContents))
	mux.HandleFunc("GET /api/v1/org/units/{id}/members", shared.InTenant(s.orgUnitMembers))
	mux.HandleFunc("PUT /api/v1/org/units/{id}/members/{member}", shared.InTenant(s.setOrgMember))
	mux.HandleFunc("DELETE /api/v1/org/units/{id}/members/{member}", shared.InTenant(s.removeOrgMember))
	mux.HandleFunc("GET /api/v1/org/people", shared.InTenant(s.orgPeople))
	mux.HandleFunc("POST /api/v1/org/import/preview", shared.InTenant(s.orgImportPreview))
	mux.HandleFunc("POST /api/v1/org/import/confirm", shared.InTenant(s.orgImportConfirm))

	// Budget
	mux.HandleFunc("GET /api/v1/budget/settings", shared.InTenant(s.getBudgetSettings))
	mux.HandleFunc("PUT /api/v1/budget/settings", shared.InTenant(s.putBudgetSettings))
	mux.HandleFunc("GET /api/v1/budget/periods", shared.InTenant(shared.InternalOnly(s.listPeriods)))
	mux.HandleFunc("POST /api/v1/budget/fiscal-years/{id}/periods", shared.InTenant(s.generatePeriods))
	mux.HandleFunc("POST /api/v1/budget/periods/{id}/open", shared.InTenant(s.openPeriod))
	mux.HandleFunc("POST /api/v1/budget/periods/{id}/root", shared.InTenant(s.periodRoot))
	mux.HandleFunc("PUT /api/v1/budget/periods/{id}/areas", shared.InTenant(s.saveAreas))
	mux.HandleFunc("GET /api/v1/budget/periods/{id}/close-preview", shared.InTenant(s.closePreview))
	mux.HandleFunc("POST /api/v1/budget/periods/{id}/start-closing", shared.InTenant(s.startClosing))
	mux.HandleFunc("POST /api/v1/budget/periods/{id}/close", shared.InTenant(s.closePeriod))
	mux.HandleFunc("POST /api/v1/budget/periods/{id}/undo-close", shared.InTenant(s.undoClose))
	mux.HandleFunc("GET /api/v1/budget/periods/{id}/closures", shared.InTenant(s.listClosures))
	mux.HandleFunc("GET /api/v1/budget/tree", shared.InTenant(shared.InternalOnly(s.budgetTree)))
	mux.HandleFunc("POST /api/v1/budget/allocations", shared.InTenant(s.createAllocation))
	mux.HandleFunc("GET /api/v1/budget/allocations/{id}", shared.InTenant(s.getAllocation))
	mux.HandleFunc("PATCH /api/v1/budget/allocations/{id}", shared.InTenant(s.patchAllocation))
	mux.HandleFunc("PUT /api/v1/budget/allocations/{id}/amount", shared.InTenant(s.setAllocationAmount))
	mux.HandleFunc("POST /api/v1/budget/allocations/{id}/ask", shared.InTenant(s.askMoney))
	mux.HandleFunc("GET /api/v1/budget/allocations/{id}/movements", shared.InTenant(s.allocationMovements))
	mux.HandleFunc("GET /api/v1/budget/transfers", shared.InTenant(s.listAllocTransfers))
	mux.HandleFunc("POST /api/v1/budget/transfers", shared.InTenant(s.createAllocTransfer))
	mux.HandleFunc("GET /api/v1/budget/element-allocations", shared.InTenant(s.elementAllocations))
	mux.HandleFunc("PUT /api/v1/finance/budgets/{id}/allocation", shared.Can(rbac.FinanceRead, s.linkBudgetAllocation))
	s.fundRoutes(mux)           // fondi per i progetti, periodi di sblocco e promesse (funds.go)
	s.approvedAmountRoutes(mux) // importo approvato diverso dal presentato (budget_amount.go)
}

// orgUnits elenca le unità organizzative, filtrabili per testo e per archiviate. A un richiedente del portale restituisce solo id, codice e nome.
func (s *Server) orgUnits(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.OrgUnits(r.Context(), tx, q.Get("q"), limit, q.Get("archived") == "1")
		if err == nil && shared.PortalOnly(p) {
			// Al richiedente servono i nomi delle unità, non i responsabili né quante persone hanno.
			names := make([]shared.NameOnly, len(items))
			for i, u := range items {
				names[i] = shared.NameOnly{ID: u.ID, Code: u.Code, Name: u.Name}
			}
			return listOf(names), nil
		}
		return listOf(items), err
	})
}

// createOrgNode crea un'unità organizzativa.
func (s *Server) createOrgNode(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.OrgUnitInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.OrgUnit, error) {
		return s.Finance.CreateOrgUnit(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateOrgUnit modifica i dati di un'unità organizzativa.
func (s *Server) updateOrgUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.OrgUnitInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.OrgUnit, error) {
		return s.Finance.UpdateOrgUnit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// moveOrgUnit sposta un'unità organizzativa sotto un nuovo padre.
func (s *Server) moveOrgUnit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ParentID string `json:"parent_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.OrgUnit, error) {
		return s.Finance.MoveOrgUnit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.ParentID)
	})
}

// orgUnitContents dice che cosa contiene un'unità (unità sotto, lavoro aperto, budget), da leggere prima di archiviarla.
func (s *Server) orgUnitContents(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*unitcontents.Contents, error) {
		return unitcontents.Load(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// orgUnitMembers elenca i membri di un'unità organizzativa con il loro ruolo.
func (s *Server) orgUnitMembers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.OrgUnitMembers(r.Context(), tx, r.PathValue("id"))
		return listOf(items), err
	})
}

// setOrgMember assegna a una persona un ruolo in un'unità organizzativa e restituisce l'elenco aggiornato dei membri.
func (s *Server) setOrgMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Role string `json:"role"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if err := s.Finance.SetOrgMember(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("member"), in.Role); err != nil {
			return nil, err
		}
		items, err := s.Finance.OrgUnitMembers(r.Context(), tx, r.PathValue("id"))
		return listOf(items), err
	})
}

// removeOrgMember toglie una persona da un'unità organizzativa.
func (s *Server) removeOrgMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Finance.RemoveOrgMember(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("member"))
	})
}

// orgPeople cerca le persone da assegnare alle unità organizzative.
func (s *Server) orgPeople(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	// Come GET /members: chi usa solo il portale non sfoglia persone, email e reparti.
	if shared.PortalOnly(p) {
		shared.WriteProblem(w, r, http.StatusForbidden, "auth.portal_only", "questa pagina non fa parte del portale")
		return
	}
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.People(r.Context(), tx, q.Get("q"), limit)
		return listOf(items), err
	})
}

type orgImportBody struct {
	CSV       string `json:"csv"`
	Delimiter string `json:"delimiter"`
	SHA256    string `json:"sha256"`
}

// orgImportPreview mostra l'esito di un'importazione CSV dell'organizzazione senza salvare nulla.
func (s *Server) orgImportPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in orgImportBody
	if !shared.DecodeJSONLimit(w, r, &in, maxImportBody) {
		return
	}
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.OrgImportReport, error) {
		return s.Finance.ImportOrg(r.Context(), tx, shared.ActorOf(r, p), in.CSV, in.Delimiter, "", false)
	})
}

// orgImportConfirm importa da CSV l'organizzazione; serve l'impronta SHA-256 del file mostrato in anteprima.
func (s *Server) orgImportConfirm(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in orgImportBody
	if !shared.DecodeJSONLimit(w, r, &in, maxImportBody) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.OrgImportReport, error) {
		return s.Finance.ImportOrg(r.Context(), tx, shared.ActorOf(r, p), in.CSV, in.Delimiter, in.SHA256, true)
	})
}

// getBudgetSettings restituisce le impostazioni del budget gerarchico dell'organizzazione.
func (s *Server) getBudgetSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (finance.BudgetSettings, error) {
		return finance.GetBudgetSettings(r.Context(), tx)
	})
}

// putBudgetSettings aggiorna le impostazioni del budget gerarchico.
func (s *Server) putBudgetSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.BudgetSettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (finance.BudgetSettings, error) {
		return s.Finance.UpdateBudgetSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// listPeriods elenca i periodi di budget, anche di un solo anno fiscale.
func (s *Server) listPeriods(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Periods(r.Context(), tx, r.URL.Query().Get("fiscal_year_id"))
		return listOf(items), err
	})
}

// generatePeriods crea i periodi di un anno fiscale con la granularità indicata e restituisce l'elenco dei periodi.
func (s *Server) generatePeriods(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Granularity string `json:"granularity"`
	}
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.EnsurePeriods(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Granularity)
		return listOf(items), err
	})
}

// openPeriod apre un periodo di budget.
func (s *Server) openPeriod(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Period, error) {
		return s.Finance.OpenPeriod(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// periodRoot crea o aggiorna l'allocazione radice di un periodo di budget.
func (s *Server) periodRoot(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.RootInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.PeriodID = r.PathValue("id")
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Node, error) {
		return s.Finance.EnsureRoot(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// saveAreas salva insieme il budget dell'anno e gli importi delle aree; se richiesto li assegna e avvisa chi le guida.
func (s *Server) saveAreas(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.AreasInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.PeriodID = r.PathValue("id")
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.AreasResult, error) {
		return s.Finance.SaveAreas(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// askMoney chiede altri soldi per un'area a chi sta sopra di lei.
func (s *Server) askMoney(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.AskInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.AllocTransfer, error) {
		return s.Finance.AskMoney(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// closePreview mostra che cosa comporta la chiusura di un periodo, senza chiuderlo.
func (s *Server) closePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.ClosurePreview, error) {
		return s.Finance.ClosePreview(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// startClosing avvia la chiusura di un periodo di budget.
func (s *Server) startClosing(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Period, error) {
		return s.Finance.StartClosing(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// closePeriod chiude un periodo di budget e ne registra la chiusura.
func (s *Server) closePeriod(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.CloseInput
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Closure, error) {
		return s.Finance.ClosePeriod(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// undoClose riapre un periodo di budget chiuso.
func (s *Server) undoClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Period, error) {
		return s.Finance.UndoClose(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listClosures elenca le chiusure registrate per un periodo di budget.
func (s *Server) listClosures(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Closures(r.Context(), tx, r.PathValue("id"))
		return listOf(items), err
	})
}

// budgetTree restituisce l'albero delle allocazioni di un periodo, con l'elenco dei periodi. Senza periodo indicato restituisce solo i periodi.
func (s *Server) budgetTree(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := shared.LangCtx(r.Context(), tx, p)
		pid := r.URL.Query().Get("period_id")
		per, err := s.Finance.Periods(ctx, tx, "")
		if err != nil {
			return nil, err
		}
		if pid == "" {
			return emptyBudgetTree{Periods: per, Items: []struct{}{}}, nil
		}
		items, err := s.Finance.Tree(ctx, tx, shared.ActorOf(r, p), pid)
		if err != nil {
			return nil, err
		}
		year, err := s.Finance.YearOfPeriod(ctx, tx, shared.ActorOf(r, p), pid)
		if err != nil {
			return nil, err
		}
		return budgetTreeResponse{Periods: per, PeriodID: pid, Items: items, Year: year}, nil
	})
}

// createAllocation crea un'allocazione di budget.
func (s *Server) createAllocation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.NodeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.Node, error) {
		return s.Finance.CreateNode(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getAllocation restituisce un'allocazione di budget.
func (s *Server) getAllocation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*finance.Node, error) {
		return s.Finance.Node(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// patchAllocation modifica i dati di un'allocazione di budget.
func (s *Server) patchAllocation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.NodePatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Node, error) {
		return s.Finance.PatchNode(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// setAllocationAmount imposta l'importo di un'allocazione con una motivazione e restituisce anche l'allocazione padre aggiornata, se visibile a chi chiama.
func (s *Server) setAllocationAmount(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		AmountCents int64  `json:"amount_cents"`
		Reason      string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		n, err := s.Finance.SetAmount(r.Context(), tx, a, r.PathValue("id"), in.AmountCents, in.Reason)
		if err != nil {
			return nil, err
		}
		// Il padre mostra subito la nuova riserva (modifica in linea).
		var parent *finance.Node
		if n.ParentID != nil {
			if parent, err = s.Finance.Node(r.Context(), tx, a, *n.ParentID); err != nil {
				parent = nil // il padre può non essere visibile a chi modifica
			}
		}
		return amountChange{Node: n, Parent: parent}, nil
	})
}

// allocationMovements elenca i movimenti di un'allocazione di budget.
func (s *Server) allocationMovements(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.Movements(shared.LangCtx(r.Context(), tx, p), tx, r.PathValue("id"))
		return listOf(items), err
	})
}

// listAllocTransfers elenca i trasferimenti tra allocazioni, filtrabili per periodo.
func (s *Server) listAllocTransfers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Finance.AllocTransfers(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.URL.Query().Get("period_id"))
		return listOf(items), err
	})
}

// createAllocTransfer trasferisce un importo da un'allocazione a un'altra.
func (s *Server) createAllocTransfer(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in finance.AllocTransferInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*finance.AllocTransfer, error) {
		return s.Finance.CreateAllocTransfer(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// elementAllocations elenca le allocazioni collegate a un elemento, filtrabili per anno fiscale e budget.
func (s *Server) elementAllocations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	BudgetJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q := r.URL.Query()
		return s.Finance.ElementAllocations(shared.LangCtx(r.Context(), tx, p), tx, finance.ElementAllocationQuery{Element: q.Get("element_id"), FiscalYear: q.Get("fiscal_year_id"), BudgetID: q.Get("budget_id")})
	})
}

// linkBudgetAllocation collega un budget a un'allocazione, o lo scollega se l'allocazione non è indicata, e restituisce il budget aggiornato.
func (s *Server) linkBudgetAllocation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		AllocationID *string `json:"allocation_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.Budget, error) {
		a := shared.ActorOf(r, p)
		if err := s.Finance.SetBudgetAllocation(r.Context(), tx, a, r.PathValue("id"), in.AllocationID); err != nil {
			return nil, err
		}
		return s.Finance.Budget(r.Context(), tx, a, r.PathValue("id"))
	})
}
