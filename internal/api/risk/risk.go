package risk

import (
	"bytes"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) riskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/risk/dashboard", shared.InTenant(s.riskDashboard))
	mux.HandleFunc("GET /api/v1/risks", shared.InTenant(s.listRisks))
	mux.HandleFunc("GET /api/v1/risks.csv", shared.InTenant(s.risksCSV))
	mux.HandleFunc("GET /api/v1/risks/linkable", shared.InTenant(s.linkableRisks))
	mux.HandleFunc("POST /api/v1/risks", shared.InTenant(s.createRisk))
	mux.HandleFunc("GET /api/v1/risks/{ref}", shared.InTenant(s.getRisk))
	mux.HandleFunc("PATCH /api/v1/risks/{ref}", shared.InTenant(s.updateRisk))
	mux.HandleFunc("POST /api/v1/risks/{ref}/links", shared.InTenant(s.linkRisk))
	mux.HandleFunc("DELETE /api/v1/risks/{ref}/links/{target}", shared.InTenant(s.unlinkRisk))
	mux.HandleFunc("POST /api/v1/risks/{ref}/acceptance", shared.InTenant(s.requestAcceptance))

	mux.HandleFunc("GET /api/v1/ict/providers", shared.InTenant(s.listProviders))
	mux.HandleFunc("POST /api/v1/ict/providers", shared.InTenant(s.createProvider))
	mux.HandleFunc("GET /api/v1/ict/providers/{ref}", shared.InTenant(s.getProvider))
	mux.HandleFunc("PATCH /api/v1/ict/providers/{ref}", shared.InTenant(s.updateProvider))
	mux.HandleFunc("POST /api/v1/ict/providers/{ref}/applications", shared.InTenant(s.linkProviderApp))
	mux.HandleFunc("DELETE /api/v1/ict/providers/{ref}/applications/{app}", shared.InTenant(s.unlinkProviderApp))
	mux.HandleFunc("GET /api/v1/ict/applications/{ref}/providers", shared.InTenant(s.applicationProviders))
	mux.HandleFunc("POST /api/v1/ict/providers/{ref}/contracts", shared.InTenant(s.createContract))
	mux.HandleFunc("GET /api/v1/ict/contracts", shared.InTenant(s.listContracts))
	mux.HandleFunc("PATCH /api/v1/ict/contracts/{id}", shared.InTenant(s.updateContract))
	mux.HandleFunc("DELETE /api/v1/ict/contracts/{id}", shared.InTenant(s.deleteContract))
	mux.HandleFunc("GET /api/v1/ict/register.csv", shared.InTenant(s.registerCSV))

	mux.HandleFunc("GET /api/v1/incidents", shared.InTenant(s.listIncidents))
	mux.HandleFunc("POST /api/v1/incidents", shared.InTenant(s.createIncident))
	mux.HandleFunc("GET /api/v1/incidents/{ref}", shared.InTenant(s.getIncident))
	mux.HandleFunc("GET /api/v1/incidents/{ref}/crisis", shared.InTenant(s.incidentCrisis))
	mux.HandleFunc("PATCH /api/v1/incidents/{ref}", shared.InTenant(s.updateIncident))
	mux.HandleFunc("POST /api/v1/incidents/{ref}/links", shared.InTenant(s.linkIncident))
	mux.HandleFunc("DELETE /api/v1/incidents/{ref}/links/{target}", shared.InTenant(s.unlinkIncident))
	mux.HandleFunc("POST /api/v1/incidents/{ref}/events", shared.InTenant(s.addIncidentEvent))
	mux.HandleFunc("POST /api/v1/incidents/{ref}/classify", shared.InTenant(s.classifyIncident))
	mux.HandleFunc("PUT /api/v1/incidents/{ref}/postmortem", shared.InTenant(s.savePostmortem))
	mux.HandleFunc("POST /api/v1/incidents/{ref}/actions", shared.InTenant(s.addCorrectiveAction))
	mux.HandleFunc("GET /api/v1/regulatory-notifications", shared.InTenant(s.openNotifications))
	mux.HandleFunc("PUT /api/v1/regulatory-notifications/{id}/draft", shared.InTenant(s.notificationDraft))
	mux.HandleFunc("GET /api/v1/regulatory-notifications/{id}/drafts", shared.InTenant(s.notificationDrafts))
	mux.HandleFunc("GET /api/v1/regulatory-notifications/{id}/drafts/{version}/export", shared.InTenant(s.notificationDraftExport))
	mux.HandleFunc("POST /api/v1/regulatory-notifications/{id}/submit", shared.InTenant(s.notificationSubmit))
	mux.HandleFunc("POST /api/v1/regulatory-notifications/{id}/not-required", shared.InTenant(s.notificationNotRequired))

	mux.HandleFunc("GET /api/v1/risk-config", shared.InTenant(s.riskConfig))
	mux.HandleFunc("PUT /api/v1/risk-config/matrices/{key}", shared.InTenant(s.saveMatrix))
	mux.HandleFunc("PUT /api/v1/risk-config/settings", shared.InTenant(s.saveRiskSettings))
	mux.HandleFunc("PUT /api/v1/risk-config/acceptance-policy", shared.InTenant(s.saveAcceptancePolicy))
	mux.HandleFunc("PUT /api/v1/risk-config/schemes/{key}", shared.InTenant(s.saveScheme))
	mux.HandleFunc("POST /api/v1/risk-config/schemes/preview", shared.InTenant(s.previewScheme))
	mux.HandleFunc("GET /api/v1/risk-config/export", shared.InTenant(s.exportRiskConfig))
	mux.HandleFunc("POST /api/v1/risk-config/import", shared.InTenant(s.importRiskConfig))
	// Entità del registro, modelli delle notifiche e notifiche volontarie (risk_entities.go).
	s.riskEntityRoutes(mux)
}

// riskDashboard restituisce il cruscotto dei rischi, limitato a ciò che la persona può vedere.
func (s *Server) riskDashboard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.Dashboard, error) {
		return s.Risk.DashboardView(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func riskFilter(r *http.Request) risk.RiskFilter {
	q := r.URL.Query()
	return risk.RiskFilter{Q: q.Get("q"), Phase: q.Get("stage"), Band: q.Get("level"), Treatment: q.Get("treatment"),
		Category: q.Get("category"), Over: q.Get("over_threshold") == "true", Owner: q.Get("owner"), Target: q.Get("linked")}
}

// listRisks elenca i rischi del registro, filtrabili per testo, fase, livello, trattamento, categoria, responsabile, superamento della soglia e collegamento.
func (s *Server) listRisks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.RiskRegister, error) {
		return s.Risk.Risks(r.Context(), tx, shared.ActorOf(r, p), riskFilter(r))
	})
}

func (s *Server) csvDownload(w http.ResponseWriter, r *http.Request, p *auth.Principal, name string, fn func(tx pgx.Tx, buf io.Writer) error) {
	var buf bytes.Buffer
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return fn(tx, &buf) })
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`-`+time.Now().Format(time.DateOnly)+`.csv"`)
	_, _ = w.Write(buf.Bytes())
}

// linkableRisks: la ricerca con cui il project manager trova un rischio da collegare al suo progetto (chiave e titolo).
func (s *Server) linkableRisks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		items, err := s.Risk.LinkableRisks(r.Context(), tx, shared.ActorOf(r, p), q, limit, ids)
		return itemsOf(items), err
	})
}

// risksCSV esporta il registro dei rischi in CSV, con gli stessi filtri dell'elenco.
// Serve il permesso di esportare il registro dei rischi; essere coinvolti in un rischio non basta.
func (s *Server) risksCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.csvDownload(w, r, p, "registro-rischi", func(tx pgx.Tx, buf io.Writer) error {
		// L'esportazione è del registro: serve la lettura dei rischi, non basta esserne coinvolti.
		if !shared.CanExportRiskRegister(shared.ActorOf(r, p)) {
			return engine.ErrForbidden
		}
		reg, err := s.Risk.Risks(r.Context(), tx, shared.ActorOf(r, p), riskFilter(r))
		if err != nil {
			return err
		}
		return reg.WriteCSV(buf)
	})
}

// createRisk crea un rischio nel registro.
func (s *Server) createRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.RiskInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.RiskView, error) {
		return s.Risk.CreateRisk(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getRisk restituisce la scheda di un rischio.
func (s *Server) getRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.RiskView, error) {
		return s.Risk.RiskView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// updateRisk modifica i dati di un rischio.
func (s *Server) updateRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.RiskInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.RiskView, error) {
		return s.Risk.UpdateRisk(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

type targetBody struct {
	Target string `json:"target"`
}

// linkRisk collega il rischio a un altro elemento, indicato in `target`.
func (s *Server) linkRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in targetBody
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.RiskView, error) {
		return s.Risk.LinkRiskRef(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Target)
	})
}

// unlinkRisk rimuove il collegamento tra il rischio e l'elemento indicato.
func (s *Server) unlinkRisk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.RiskView, error) {
		return s.Risk.UnlinkRiskRef(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("target"))
	})
}

// requestAcceptance chiede l'accettazione del rischio residuo fino alla data `until`, con un commento.
// L'accettazione segue la politica di accettazione configurata.
func (s *Server) requestAcceptance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Until   string `json:"until"`
		Comment string `json:"comment"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.RiskView, error) {
		return s.Risk.RequestAcceptance(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Until, in.Comment)
	})
}

// listProviders elenca i fornitori ICT, con ricerca testuale e filtro sui soli critici.
// Con `ids` restringe l'elenco alle voci indicate, per leggere i nomi già scelti in un selettore.
func (s *Server) listProviders(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		q, limit, ids := shared.SearchParams(r)
		items, err := s.Risk.Providers(r.Context(), tx, shared.ActorOf(r, p), q, r.URL.Query().Get("critical") == "true")
		if err != nil {
			return nil, err
		}
		// ids restringe a quelle voci (per leggere i nomi già scelti in un selettore); limit taglia l'elenco.
		if len(ids) > 0 {
			keep := items[:0:0]
			for _, it := range items {
				if slices.Contains(ids, it.ID) {
					keep = append(keep, it)
				}
			}
			items = keep
		}
		if limit > 0 && len(items) > limit {
			items = items[:limit]
		}
		return itemsOf(items), nil
	})
}

// createProvider crea un fornitore ICT.
func (s *Server) createProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.ProviderInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.ProviderView, error) {
		return s.Risk.CreateProvider(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getProvider restituisce la scheda di un fornitore ICT.
func (s *Server) getProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.ProviderView, error) {
		return s.Risk.ProviderView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// applicationProviders: i fornitori ICT di un'applicazione, per la sua scheda.
func (s *Server) applicationProviders(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.AppProviders, error) {
		return s.Risk.ApplicationProviders(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// updateProvider modifica i dati di un fornitore ICT.
func (s *Server) updateProvider(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.ProviderInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.ProviderView, error) {
		return s.Risk.UpdateProvider(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// linkProviderApp collega un'applicazione al fornitore ICT.
func (s *Server) linkProviderApp(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Application string `json:"application"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.ProviderView, error) {
		return s.Risk.LinkApplication(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Application)
	})
}

// unlinkProviderApp scollega un'applicazione dal fornitore ICT e restituisce la scheda aggiornata.
func (s *Server) unlinkProviderApp(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.ProviderView, error) {
		a := shared.ActorOf(r, p)
		if err := s.Risk.UnlinkApplication(r.Context(), tx, a, r.PathValue("ref"), r.PathValue("app")); err != nil {
			return nil, err
		}
		return s.Risk.ProviderView(r.Context(), tx, a, r.PathValue("ref"))
	})
}

// createContract registra un contratto di un fornitore ICT.
func (s *Server) createContract(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.ContractInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Contract, error) {
		return s.Risk.SaveContract(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), "", in)
	})
}

// listContracts elenca i contratti dei fornitori ICT; con `expiring=true` solo quelli in scadenza.
func (s *Server) listContracts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Risk.Contracts(r.Context(), tx, shared.ActorOf(r, p), "", r.URL.Query().Get("expiring") == "true")
		return itemsOf(items), err
	})
}

// updateContract modifica un contratto di un fornitore ICT.
func (s *Server) updateContract(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.ContractInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Contract, error) {
		return s.Risk.SaveContract(r.Context(), tx, shared.ActorOf(r, p), "", r.PathValue("id"), in)
	})
}

// deleteContract elimina un contratto di un fornitore ICT.
func (s *Server) deleteContract(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Risk.DeleteContract(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// registerCSV esporta in CSV il registro delle informazioni sui fornitori ICT.
// Le colonne si scelgono con `columns` (separate da virgola) e il livello di dettaglio con `grain`.
func (s *Server) registerCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var cols []string
	if v := strings.TrimSpace(r.URL.Query().Get("columns")); v != "" {
		cols = strings.Split(v, ",")
	}
	s.csvDownload(w, r, p, "registro-informazioni", func(tx pgx.Tx, buf io.Writer) error {
		return s.Risk.RegisterExport(r.Context(), tx, shared.ActorOf(r, p), buf, cols, r.URL.Query().Get("grain"))
	})
}

// listIncidents elenca gli incidenti, filtrabili per testo, solo aperti e solo gravi.
// Senza il permesso di lettura degli incidenti l'elenco contiene solo quelli in cui la persona è coinvolta e la risposta lo segnala con `partial`.
func (s *Server) listIncidents(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, more, err := s.Risk.Incidents(r.Context(), tx, shared.ActorOf(r, p), q.Get("q"), q.Get("open") == "true", q.Get("severe") == "true")
		// partial: senza la lettura degli incidenti l'elenco ha solo quelli in cui la persona è coinvolta.
		return incidentListResponse{Items: items, More: more, Partial: !engine.CanReadType(shared.ActorOf(r, p), risk.IncidentType)}, err
	})
}

// createIncident apre un incidente.
func (s *Server) createIncident(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.IncidentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.CreateIncident(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// getIncident restituisce la scheda di un incidente.
func (s *Server) getIncident(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.IncidentView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// incidentCrisis restituisce la vista di crisi di un incidente, con ciò che serve per gestirlo mentre è in corso.
func (s *Server) incidentCrisis(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.CrisisView, error) {
		return s.Risk.Crisis(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// updateIncident modifica i dati di un incidente.
func (s *Server) updateIncident(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.IncidentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.UpdateIncident(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// linkIncident collega l'incidente a un altro elemento, indicato in `target`.
func (s *Server) linkIncident(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in targetBody
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.LinkIncident(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Target, false)
	})
}

// unlinkIncident rimuove il collegamento tra l'incidente e l'elemento indicato.
func (s *Server) unlinkIncident(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.LinkIncident(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("target"), true)
	})
}

// addIncidentEvent aggiunge una voce alla cronologia dell'incidente, con data, tipo e testo.
func (s *Server) addIncidentEvent(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		At   string `json:"at"`
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.AddEvent(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.At, in.Kind, in.Text)
	})
}

// classifyIncident classifica la gravità dell'incidente secondo lo schema di classificazione.
// Con `dry_run=true` calcola l'esito senza salvarlo.
func (s *Server) classifyIncident(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	dry := r.URL.Query().Get("dry_run") == "true"
	shared.TenantJSON(s.State, w, r, p, dry, http.StatusOK, func(tx pgx.Tx) (*risk.Classification, error) {
		return s.Risk.Classify(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), dry)
	})
}

// savePostmortem salva l'analisi a posteriori (postmortem) dell'incidente.
func (s *Server) savePostmortem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.Postmortem
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.SavePostmortem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// addCorrectiveAction aggiunge un'azione correttiva all'incidente.
func (s *Server) addCorrectiveAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.ActionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.IncidentView, error) {
		return s.Risk.AddAction(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// openNotifications elenca le notifiche alle autorità ancora aperte che la persona può gestire.
func (s *Server) openNotifications(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Risk.OpenNotificationsFor(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOf(items), err
	})
}

// notificationDraft salva la bozza di una notifica all'autorità; ogni salvataggio crea una nuova versione della bozza.
func (s *Server) notificationDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.NotificationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// notificationSubmit invia la notifica all'autorità con il contenuto indicato.
func (s *Server) notificationSubmit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.NotificationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.Submit(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// notificationNotRequired chiude la notifica come non dovuta, con la motivazione indicata.
func (s *Server) notificationNotRequired(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.NotificationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.NotRequired(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// riskConfig restituisce la configurazione del registro dei rischi: matrici, impostazioni, politica di accettazione e schemi di classificazione.
func (s *Server) riskConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.Config, error) {
		return s.Risk.GetConfig(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// saveMatrix propone la modifica di una matrice di rischio, identificata da `key`.
// La modifica passa dal flusso delle modifiche alla configurazione.
func (s *Server) saveMatrix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.Matrix
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.Key = r.PathValue("key")
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VRiskMatrix, in.Key, in, http.StatusOK)
}

// saveRiskSettings salva le impostazioni del registro dei rischi.
func (s *Server) saveRiskSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Settings, error) {
		return s.Risk.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// saveAcceptancePolicy propone la modifica della politica di accettazione del rischio.
// La modifica passa dal flusso delle modifiche alla configurazione.
func (s *Server) saveAcceptancePolicy(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Rules []approval.Rule `json:"rules"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VRiskAcceptance, "", in, http.StatusOK)
}

// saveScheme salva uno schema di classificazione degli incidenti, identificato da `key`.
func (s *Server) saveScheme(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.Scheme
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	in.Key = r.PathValue("key")
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Scheme, error) {
		return s.Risk.SaveScheme(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// previewScheme calcola l'esito di uno schema di classificazione su un incidente senza salvare nulla.
// La risposta indica con `valid` se lo schema è valido.
func (s *Server) previewScheme(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Scheme   risk.Scheme `json:"scheme"`
		Incident string      `json:"incident"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		res, err := s.Risk.PreviewScheme(r.Context(), tx, shared.ActorOf(r, p), in.Scheme, in.Incident)
		return schemePreviewResponse{Result: res, Valid: err == nil}, err
	})
}

// exportRiskConfig esporta la configurazione dei rischi come pacchetto da importare in un'altra organizzazione.
func (s *Server) exportRiskConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.Package, error) {
		return s.Risk.Export(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// importRiskConfig importa un pacchetto di configurazione dei rischi (fino a 2 MiB) e ne restituisce l'esito.
func (s *Server) importRiskConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_body", "corpo non leggibile")
		return
	}
	pkg, err := risk.ParsePackage(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.ImportResult, error) {
		return s.Risk.Import(r.Context(), tx, shared.ActorOf(r, p), pkg)
	})
}
