package privacy

import (
	"bytes"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/privacy"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// privacyHome restituisce la home del DPO, con il quadro del registro dei trattamenti, delle DPIA e delle violazioni. Serve `privacy.read`.
func (s *Server) privacyHome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*privacy.Home, error) {
		return s.Privacy.Home(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// privacyTreatments elenca il registro dei trattamenti, con le basi giuridiche tra cui scegliere; con `archived=1` comprende anche i trattamenti archiviati. Serve `privacy.read`.
func (s *Server) privacyTreatments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Privacy.Treatments(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("archived") == "1")
		return treatmentsResponse{Items: items, LegalBases: legalBases()}, err
	})
}

// treatmentsResponse è l'elenco dei trattamenti con le basi giuridiche tra cui scegliere.
type treatmentsResponse struct {
	Items      []privacy.Treatment `json:"items"`
	LegalBases []legalBase         `json:"legal_bases"`
}

type legalBase struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func legalBases() []legalBase {
	out := make([]legalBase, 0, len(privacy.LegalBases))
	for _, b := range privacy.LegalBases {
		out = append(out, legalBase{Key: b.Key, Name: b.Name})
	}
	return out
}

// privacyTreatment restituisce un trattamento del registro. Serve `privacy.read`.
func (s *Server) privacyTreatment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*privacy.Treatment, error) {
		return s.Privacy.Treatment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// privacyCreateTreatment aggiunge un trattamento al registro. Serve `privacy.write`.
func (s *Server) privacyCreateTreatment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in privacy.TreatmentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*privacy.Treatment, error) {
		return s.Privacy.CreateTreatment(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// privacyUpdateTreatment sostituisce i dati di un trattamento. Serve `privacy.write`.
func (s *Server) privacyUpdateTreatment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in privacy.TreatmentInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*privacy.Treatment, error) {
		return s.Privacy.UpdateTreatment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// privacyDeleteTreatment elimina un trattamento con la sua DPIA. Serve `privacy.write`.
func (s *Server) privacyDeleteTreatment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Privacy.DeleteTreatment(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// privacyCSV scarica il registro dei trattamenti come file CSV. Serve `privacy.read`.
func (s *Server) privacyCSV(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var buf bytes.Buffer
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return s.Privacy.WriteCSV(r.Context(), tx, shared.ActorOf(r, p), &buf)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="registro-trattamenti-`+time.Now().Format(time.DateOnly)+`.csv"`)
	_, _ = w.Write(buf.Bytes())
}

// privacyDPIAs elenca le DPIA, le più recenti per prime. Serve `privacy.read`.
func (s *Server) privacyDPIAs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Privacy.DPIAs(r.Context(), tx, shared.ActorOf(r, p))
		return dpiasResponse{Items: items}, err
	})
}

// dpiasResponse è l'elenco delle DPIA.
type dpiasResponse struct {
	Items []privacy.DPIAItem `json:"items"`
}

// privacyDPIA restituisce la DPIA di un trattamento; se non esiste ancora risponde 404. Serve `privacy.read`.
func (s *Server) privacyDPIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*privacy.DPIA, error) {
		return s.Privacy.DPIA(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// privacySaveDPIA crea o sostituisce il contenuto della DPIA di un trattamento. Una DPIA approvata non si modifica: va prima riaperta. Serve `privacy.write`.
func (s *Server) privacySaveDPIA(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in privacy.DPIAInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*privacy.DPIA, error) {
		return s.Privacy.SaveDPIA(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// privacyDPIATransition fa avanzare o tornare indietro la DPIA di un trattamento (`to`).
// Da bozza a in revisione servono una descrizione e la valutazione dei rischi; da in revisione ad approvata serve il parere del DPO.
func (s *Server) privacyDPIATransition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		To string `json:"to"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*privacy.DPIA, error) {
		return s.Privacy.TransitionDPIA(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.To)
	})
}

// privacyBreaches elenca le violazioni di dati personali segnate dal DPO e gli incidenti da valutare: prima quelle da notificare, per scadenza, poi quelle da valutare; con `all=1` tutti gli incidenti.
// La risposta dice anche le ore per notificare e chi può aprire gli incidenti. Serve `privacy.read`.
func (s *Server) privacyBreaches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Privacy.Breaches(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("all") == "1")
		if err != nil {
			return nil, err
		}
		// Chi apre gli incidenti: la Vista DPO lo nomina a chi non può segnalare da sé.
		managers, err := privacy.IncidentManagers(r.Context(), tx)
		return breachesResponse{Items: items, Hours: privacy.BreachHours, IncidentManagers: managers}, err
	})
}

// breachesResponse è l'elenco delle violazioni con le ore per notificarle e chi può aprire gli incidenti.
type breachesResponse struct {
	Items            []privacy.Breach `json:"items"`
	Hours            int              `json:"hours"`
	IncidentManagers []string         `json:"incident_managers"`
}

// reportBreachInput: l'incidente da aprire e, per la violazione, la nota e i trattamenti coinvolti.
type reportBreachInput struct {
	risk.IncidentInput
	Note         string   `json:"note"`
	TreatmentIDs []string `json:"treatment_ids"`
}

// privacyReportBreach apre un incidente e lo segna come violazione di dati personali nella stessa transazione, con una nota e i trattamenti coinvolti.
// Servono i permessi per segnalare un incidente e `privacy.write`; se ne manca uno non resta niente a metà.
func (s *Server) privacyReportBreach(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reportBreachInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*privacy.Breach, error) {
		actor := shared.ActorOf(r, p)
		x, err := s.Risk.CreateIncident(r.Context(), tx, actor, in.IncidentInput)
		if err != nil {
			return nil, err
		}
		return s.Privacy.SetBreach(r.Context(), tx, actor, x.Element.ID, privacy.BreachInput{Personal: true, Note: in.Note, TreatmentIDs: in.TreatmentIDs})
	})
}

// privacyBreach restituisce una violazione, anche se l'incidente non è ancora segnato come violazione di dati personali. Serve `privacy.read`.
func (s *Server) privacyBreach(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*privacy.Breach, error) {
		return s.Privacy.Breach(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// privacySetBreach segna un incidente come violazione di dati personali, o ne toglie il segno, e ne collega i trattamenti. Serve `privacy.write`.
func (s *Server) privacySetBreach(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in privacy.BreachInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*privacy.Breach, error) {
		return s.Privacy.SetBreach(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// privacyNotifyBreach registra la notifica di una violazione all'autorità di controllo, oppure che non è dovuta (con il motivo), oppure la azzera. Segna anche l'incidente come violazione di dati personali. Serve `privacy.write`.
func (s *Server) privacyNotifyBreach(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in privacy.NotifyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*privacy.Breach, error) {
		return s.Privacy.NotifyBreach(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// privacyFlows restituisce i flussi di dati personali. Serve `privacy.read`.
func (s *Server) privacyFlows(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*privacy.Flows, error) {
		return s.Privacy.Flows(r.Context(), tx, shared.ActorOf(r, p))
	})
}
