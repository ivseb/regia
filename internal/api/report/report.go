package report

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	collabhttp "regia/internal/api/collab"
	demandhttp "regia/internal/api/demand"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) reportRoutes(mux *http.ServeMux) {
	// Status report.
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/status-reports", shared.InTenant(s.ListStatusReports))
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/status-reports/prefill", shared.InTenant(s.PrefillStatusReport))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/status-reports", shared.InTenant(s.CreateStatusReport))
	mux.HandleFunc("PUT /api/v1/demand/requests/{ref}/status-reports/schedule", shared.InTenant(s.StatusReportSchedule))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/status-reports/ask-update", shared.InTenant(s.AskStatusUpdate))
	mux.HandleFunc("GET /api/v1/status-reports/{id}", shared.InTenant(s.GetStatusReport))
	mux.HandleFunc("PATCH /api/v1/status-reports/{id}", shared.InTenant(s.UpdateStatusReport))
	mux.HandleFunc("DELETE /api/v1/status-reports/{id}", shared.InTenant(s.DeleteStatusReport))
	mux.HandleFunc("POST /api/v1/status-reports/{id}/refresh", shared.InTenant(s.RefreshStatusReport))
	mux.HandleFunc("POST /api/v1/status-reports/{id}/submit", shared.InTenant(s.SubmitStatusReport))
	mux.HandleFunc("POST /api/v1/status-reports/{id}/acknowledge", shared.InTenant(s.AcknowledgeStatusReport))
	mux.HandleFunc("GET /api/v1/status-reports/{id}/compare", shared.InTenant(s.CompareStatusReports))
	mux.HandleFunc("GET /api/v1/status-reports/{id}/export.md", shared.InTenant(s.ExportStatusReport))
	mux.HandleFunc("GET /api/v1/report/settings", shared.InTenant(s.getReportSettings))
	mux.HandleFunc("PUT /api/v1/report/settings", shared.InTenant(s.saveReportSettings))
	// Dashboard di portafoglio.
	mux.HandleFunc("GET /api/v1/dashboard/portfolio", shared.InTenant(s.portfolioDashboard))
	mux.HandleFunc("GET /api/v1/dashboard/portfolio/layout", shared.InTenant(s.dashboardLayout))
	mux.HandleFunc("PUT /api/v1/dashboard/portfolio/layout", shared.InTenant(s.saveDashboardLayout))
	// Portale del richiedente.
	mux.HandleFunc("GET /api/v1/portal", shared.InTenant(s.portal))
	mux.HandleFunc("GET /api/v1/portal/similar", shared.InTenant(s.portalSimilar))
	mux.HandleFunc("GET /api/v1/portal/settings", shared.InTenant(s.portalSettings))
	mux.HandleFunc("PUT /api/v1/portal/settings", shared.InTenant(s.savePortalSettings))
	mux.HandleFunc("POST /api/v1/portal/drafts", shared.InTenant(s.savePortalDraft))
	mux.HandleFunc("PUT /api/v1/portal/drafts/{id}", shared.InTenant(s.savePortalDraft))
	mux.HandleFunc("DELETE /api/v1/portal/drafts/{id}", shared.InTenant(s.deletePortalDraft))
	mux.HandleFunc("POST /api/v1/portal/drafts/{id}/submit", shared.InTenant(s.submitPortalDraft))
	s.portalDraftFileRoutes(mux)
	mux.HandleFunc("GET /api/v1/portal/requests/{ref}", shared.InTenant(s.portalRequest))
	// «Non mi serve più»: il richiedente chiede di chiudere, chi la segue decide.
	mux.HandleFunc("POST /api/v1/portal/requests/{ref}/close-ask", shared.InTenant(s.askRequestClose))
	// «Sollecita»: il richiedente ricorda a chi la segue che aspetta, al massimo una volta al giorno.
	mux.HandleFunc("POST /api/v1/portal/requests/{ref}/nudge", shared.InTenant(s.nudgeRequest))
	mux.HandleFunc("POST /api/v1/portal/closures/{id}/answer", shared.InTenant(s.answerRequestClose))
	mux.HandleFunc("GET /api/v1/portal/requests/{ref}/clarifications", shared.InTenant(s.listClarifications))
	mux.HandleFunc("POST /api/v1/portal/requests/{ref}/clarifications", shared.InTenant(s.askClarification))
	mux.HandleFunc("POST /api/v1/portal/clarifications/{id}/answer", shared.InTenant(s.answerClarification))
	mux.HandleFunc("POST /api/v1/portal/requests/{ref}/return-answer", shared.InTenant(s.answerReturn))
	s.portalCatalogRoutes(mux)
	s.portalEditRoutes(mux)
}

// ListStatusReports elenca in sola lettura i rapporti di avanzamento della richiesta o del progetto indicato.
func (s *Server) ListStatusReports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.List, error) {
		return s.Report.List(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// PrefillStatusReport mostra i dati proposti per la fine del periodo senza salvare un nuovo rapporto.
func (s *Server) PrefillStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.Prefill, error) {
		return s.Report.Preview(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.URL.Query().Get("period_end"))
	})
}

// AskStatusUpdate: «Chiedi un aggiornamento a <PM>» (avviso al PM, con la nota facoltativa).
func (s *Server) AskStatusUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.AskUpdateResult, error) {
		return s.Report.AskUpdate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

// askRequestClose chiede di chiudere la richiesta, con una motivazione.
// Il richiedente può farlo dalla presa in carico in poi.
func (s *Server) askRequestClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.CloseAsk, error) {
		return s.Report.AskClose(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Reason)
	})
}

// nudgeRequest manda un sollecito a chi segue la richiesta, con una nota facoltativa.
func (s *Server) nudgeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.NudgeResult, error) {
		return s.Report.Nudge(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

// answerRequestClose risponde a una richiesta di chiusura: `close` chiude la richiesta, `decline` risponde senza chiuderla.
// Risponde chi segue la richiesta; l'amministratore decide d'ufficio, con la motivazione.
func (s *Server) answerRequestClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Answer string `json:"answer"` // close | decline
		Note   string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (okResponse, error) {
		return okResponse{OK: true}, s.Report.AnswerClose(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Answer, in.Note)
	})
}

// Chiarimenti: chi segue la richiesta chiede, il richiedente risponde dal portale.
func (s *Server) listClarifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.ClarifyView, error) {
		return s.Report.Clarifications(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// askClarification chiede un chiarimento al richiedente.
// Vale in ogni fase aperta della richiesta.
func (s *Server) askClarification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Question string `json:"question"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.Clarification, error) {
		return s.Report.AskClarification(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Question)
	})
}

// answerClarification risponde a un chiarimento chiesto da chi segue la richiesta.
// Risponde il richiedente.
func (s *Server) answerClarification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Answer string `json:"answer"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Clarification, error) {
		return s.Report.AnswerClarification(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Answer)
	})
}

// answerReturn risponde alla domanda per cui la richiesta è tornata in bozza, prima di reinviarla.
// La domanda e la risposta restano sulla richiesta anche dopo il reinvio.
func (s *Server) answerReturn(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Answer string `json:"answer"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.Clarification, error) {
		return s.Report.AnswerReturn(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Answer)
	})
}

// CreateStatusReport crea il rapporto per la data di fine periodo indicata nel corpo e lo restituisce con stato 201.
func (s *Server) CreateStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		PeriodEnd string `json:"period_end"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.Report, error) {
		return s.Report.Create(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.PeriodEnd)
	})
}

// StatusReportSchedule imposta la cadenza dei rapporti di avanzamento e ne restituisce l’elenco aggiornato.
func (s *Server) StatusReportSchedule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.ScheduleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.List, error) {
		return s.Report.SetSchedule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// GetStatusReport legge il rapporto per identificativo nel contesto dell’organizzazione e della persona che lo richiede.
func (s *Server) GetStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.Report, error) {
		return s.Report.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// UpdateStatusReport applica le modifiche parziali al rapporto indicato nel percorso e restituisce la versione aggiornata.
func (s *Server) UpdateStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Report, error) {
		return s.Report.Update(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// DeleteStatusReport chiede al servizio di eliminare il rapporto per conto della persona autenticata e risponde senza corpo in caso di successo.
func (s *Server) DeleteStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Report.Delete(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// RefreshStatusReport chiede al servizio di ricalcolare i dati del rapporto esistente senza richiedere nuovi valori al client.
func (s *Server) RefreshStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Report, error) {
		return s.Report.Refresh(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// SubmitStatusReport invia il rapporto a nome della persona autenticata e restituisce lo stato risultante.
func (s *Server) SubmitStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Report, error) {
		return s.Report.Submit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// AcknowledgeStatusReport registra la presa visione per la persona autenticata e restituisce il rapporto aggiornato.
func (s *Server) AcknowledgeStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.Report, error) {
		return s.Report.Acknowledge(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// CompareStatusReports confronta il rapporto indicato nel percorso con quello selezionato dal parametro with.
func (s *Server) CompareStatusReports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.Comparison, error) {
		return s.Report.Compare(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.URL.Query().Get("with"))
	})
}

// ExportStatusReport: il report in Markdown, da scaricare (il PDF lo fa il browser con la stampa).
func (s *Server) ExportStatusReport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var rep *report.Report
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		rep, err = s.Report.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	name := fmt.Sprintf("status-report-%s-%s.md", collabhttp.AsciiName(rep.ElementKey), rep.PeriodEnd)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(report.Markdown(rep)))
}

// getReportSettings restituisce le impostazioni dei report dell'organizzazione e se la persona le può modificare.
func (s *Server) getReportSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (report.Settings, error) {
		return s.Report.Settings(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// saveReportSettings salva le impostazioni dei report dell'organizzazione.
// Serve governare il portafoglio o amministrare l'organizzazione.
func (s *Server) saveReportSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (report.Settings, error) {
		return s.Report.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// dashboardLag: dopo creazioni e passaggi di fase di richieste il cruscotto resta servibile per
// questo tempo, poi si rinnova in background (nessuno aspetta il ricalcolo, 0,3-1,6 s su 300.000 elementi).
const dashboardLag = 2 * time.Second

// portfolioDashboard restituisce il cruscotto del portafoglio, filtrabile per unità (`unit`), driver (`driver`) e periodo (`from`, `to`).
// Il contenuto dipende dalle unità che la persona può leggere; i dati possono avere un breve ritardo rispetto alle ultime richieste create.
func (s *Server) portfolioDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := report.Filter{Unit: q.Get("unit"), Driver: q.Get("driver"), From: q.Get("from"), To: q.Get("to")}
	actor := shared.ActorOf(r, p)
	// La RLS valuta anche gli incarichi personali sui programmi. Due persone con gli
	// stessi permessi e la stessa classe di riservatezza possono vedere richieste diverse.
	key := strings.Join([]string{"dash", p.TenantID, actor.MemberID, fmt.Sprint(finance.CanRead(actor)), fmt.Sprint(actor.Has("element.read")),
		time.Now().Format(time.DateOnly), f.Key()}, "|")
	// Chi legge solo alcune unità ha un cruscotto suo: il perimetro entra nella chiave.
	if !actor.Has("element.read") {
		key += "|units:" + strings.Join(actor.Units["element.read"], ",")
	}
	// Non in sola lettura: il perimetro si materializza in una tabella temporanea. Costi, budget,
	// report e ogni altra modifica si vedono subito; creazione e passaggi di fase delle richieste
	// (scritture tollerate, vedi notify) con un ritardo di al più dashboardLag.
	s.Cache.ServeMode(s.State, w, r, p, key, false, dashboardLag, true, func(ctx context.Context, tx pgx.Tx) (any, error) {
		return s.Report.Portfolio(ctx, tx, actor, f)
	})
}

// dashboardLayout restituisce i pannelli del cruscotto della persona: quelli salvati, poi i nuovi in coda.
func (s *Server) dashboardLayout(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Report.Layout(r.Context(), tx, shared.ActorOf(r, p))
		return panelsResponse{Panels: items}, err
	})
}

// saveDashboardLayout salva la disposizione dei pannelli del cruscotto della persona.
func (s *Server) saveDashboardLayout(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Panels []report.PanelPref `json:"panels"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Report.SaveLayout(r.Context(), tx, shared.ActorOf(r, p), in.Panels)
		return panelsResponse{Panels: items}, err
	})
}

// portal restituisce la pagina iniziale del portale del richiedente: benvenuto, tipi e voci di catalogo disponibili, unità, bozze e richieste della persona.
func (s *Server) portal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.Portal, error) {
		return s.Report.Portal(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// portalSimilar cerca tra le richieste aperte quelle con parole in comune con il titolo `q`, per evitare duplicati: mostra quelle che la
// persona può leggere e, delle altre, dice soltanto se ce n'è una.
func (s *Server) portalSimilar(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Report.Similar(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("q"))
	})
}

// portalSettings restituisce la configurazione del portale per l'amministratore, con le scelte possibili.
func (s *Server) portalSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.PortalSettings, error) {
		return s.Report.PortalConfig(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// savePortalSettings salva la configurazione del portale.
func (s *Server) savePortalSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.PortalSettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.PortalSettings, error) {
		return s.Report.SavePortalConfig(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// savePortalDraft crea una bozza di richiesta del portale (POST) o ne aggiorna una esistente (PUT).
func (s *Server) savePortalDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.DraftInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.PathValue("id") == "" {
		status = http.StatusCreated
	}
	shared.TenantJSON(s.State, w, r, p, false, status, func(tx pgx.Tx) (*report.Draft, error) {
		return s.Report.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deletePortalDraft elimina una bozza di richiesta del portale.
func (s *Server) deletePortalDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Report.DeleteDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// submitPortalDraft trasforma la bozza in richiesta e la invia.
// Se un cancello lo impedisce, nulla viene salvato e la bozza resta.
func (s *Server) submitPortalDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var el *engine.Element
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		el, err = s.Report.SubmitDraft(r.Context(), tx, shared.ActorOf(r, p), s.Demand, r.PathValue("id"))
		// Il testo finale può differire dalla proposta. La guida conserva la versione
		// condivisa, senza esporre eventuali campi o modifiche riservate del portale.
		if err == nil && el.TypeKey == demand.TypeKey {
			err = report.MarkGuidedDraftPublished(r.Context(), tx, el.ID, r.PathValue("id"), p.MemberID)
		}
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	// Analisi all'invio (se accesa) di una richiesta di business: in background, dopo l'invio.
	(&demandhttp.Server{State: s.State}).StartSubmitAnalysis(r, p, el)
	shared.WriteJSON(w, http.StatusCreated, el)
}

// portalRequest restituisce una richiesta come la vede chi l'ha aperta.
func (s *Server) portalRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.PortalRequest, error) {
		out, err := s.Report.PortalRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		d, err := demand.OutcomeFor(r.Context(), tx, out.ID)
		if d != nil {
			out.Campaign = &report.CampaignResult{Campaign: d.Campaign, Won: d.Inside, AmountCents: d.AmountCents, LaterCents: d.LaterCents, AskedCents: d.AskedCents, Note: d.Note,
				Waits: d.Waits, Approved: d.ApprovedNote != ""}
		}
		return out, err
	})
}
