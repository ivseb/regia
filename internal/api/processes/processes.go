package processes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// listProcesses elenca i processi dell'organizzazione con le versioni, i controlli e i tipi di azione disponibili.
// Per ogni processo `can_edit` dice se la persona lo può modificare.
func (s *Server) listProcesses(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out []engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.ListProcesses(r.Context(), tx, shared.ActorOf(r, p))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, processListResponse{Items: out, Checks: s.Engine.GuardNames(), Actions: s.Engine.ActionKinds()})
}

// getProcess restituisce un processo con la definizione corrente e la bozza.
func (s *Server) getProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.GetProcess(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// getProcessVersion restituisce la definizione di una versione di un processo, per numero.
// Un numero non valido dà 400.
func (s *Server) getProcessVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid", "numero di versione non valido")
		return
	}
	var out *engine.Workflow
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.VersionDefinition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// createProcess crea un processo con una prima bozza, vuota o copiata.
func (s *Server) createProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.ProcessInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CreateProcess(r.Context(), tx, shared.ActorOf(r, p), in, nil)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, out)
}

// updateProcess modifica i dati di un processo.
func (s *Server) updateProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.ProcessInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.UpdateProcess(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// saveDraft salva la bozza di un processo: la definizione e le note.
func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in saveDraftInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.SaveDraftWith(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Definition, in.Notes, in.Changes)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// applyChanges mette in vigore dati, blocchi e legami di un elemento quando il percorso non cambia.
func (s *Server) applyChanges(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.VersionChanges
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Engine.ApplyChanges(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// elementLinks elenca i legami tra gli elementi dei moduli accesi, con le scelte dell'organizzazione.
func (s *Server) elementLinks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out []engine.LinkState
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if err := engine.RequireAnyConfigureArea(r.Context(), tx, shared.ActorOf(r, p), engine.AreaProcesses); err != nil {
			return err
		}
		var err error
		out, err = s.Engine.Links(r.Context(), tx)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, elementLinksResponse{Items: out})
}

// discardDraft scarta la bozza di un processo.
func (s *Server) discardDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Engine.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// publishProcess pubblica la bozza di un processo come nuova versione.
// Se la bozza ha passi di approvazione e chi pubblica non amministra, la pubblicazione va ai quattro occhi come modifica alla configurazione.
func (s *Server) publishProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var body configurationhttp.PublishBody
	if !shared.DecodeJSON(w, r, &body) {
		return
	}
	in, err := body.Input()
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	_ = in
	// Una bozza con passi di approvazione, se chi pubblica non amministra, va ai quattro occhi.
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VProcessPublish, r.PathValue("ref"), body, http.StatusOK)
}

// exportProcess scarica un processo come pacchetto JSON.
// `version` sceglie la versione; senza, esporta la corrente (o la bozza se non ce n'è una corrente).
func (s *Server) exportProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, _ := strconv.Atoi(r.URL.Query().Get("version"))
	var out *engine.Bundle
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.Export(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-v%d.json"`, out.Key, out.Version))
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

// importProcess importa un pacchetto JSON di un processo e restituisce il processo con gli eventuali problemi.
// Con `publish=true` lo pubblica subito.
func (s *Server) importProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var raw json.RawMessage
	if !shared.DecodeJSON(w, r, &raw) {
		return
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	publish := r.URL.Query().Get("publish") == "true"
	var out *engine.ProcessInfo
	var problems []engine.Problem
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, problems, err = s.Engine.Import(r.Context(), tx, shared.ActorOf(r, p), b, publish)
		return err
	})
	if err != nil {
		(&configurationhttp.Server{State: s.State}).ProblemsError(w, r, err, problems)
		return
	}
	shared.WriteJSON(w, http.StatusOK, importProcessResponse{Process: out, Problems: problems})
}

// previewMigration mostra che cosa succederebbe migrando gli elementi alla versione di arrivo, senza spostare nulla.
func (s *Server) previewMigration(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.MigrationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.MigrationPlan
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.PreviewMigration(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// migrateProcess sposta gli elementi sulla versione di arrivo.
// Si rifiuta se qualche fase non ha corrispondenza: va indicata nella mappa delle fasi. Ogni elemento migrato ha una voce nella storia.
func (s *Server) migrateProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.MigrationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.MigrationPlan
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.Migrate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// checkCondition analizza una condizione e, se si indica un elemento, la valuta sui dati di quell'elemento.
// Un errore di sintassi non è un errore HTTP: la risposta ha `ok` falso e il messaggio in `error`.
func (s *Server) checkCondition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in checkConditionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ConditionCheck
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CheckCondition(r.Context(), tx, shared.ActorOf(r, p), in.Condition, in.Element)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
