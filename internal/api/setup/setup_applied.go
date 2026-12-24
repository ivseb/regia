package setup

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
	"regia/internal/platform/tenant"
)

type setupProcess struct {
	Key      string     `json:"key"`
	Name     string     `json:"name"`
	Type     string     `json:"type"`
	TypeName string     `json:"type_name"`
	Version  int        `json:"version"`
	State    string     `json:"state"` // original | modified | unknown
	Archived bool       `json:"archived"`
	HasDraft bool       `json:"has_draft"`
	Restored *time.Time `json:"restored_at"`
	// Model: il modello che ha portato il processo, se il registro lo dice (A4); vuoto = non si sa, non si inventa.
	Model string `json:"model"`
}

type setupCatalog = setup.StarterCatalog

type setupAppliedModel = setup.AppliedModel

type setupBodyRow struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Model: il modello che ha portato l'organo.
	Model string `json:"model"`
}

type setupApplied struct {
	Models    []setupAppliedModel  `json:"models"`
	Processes []setupProcess       `json:"processes"`
	Catalogs  []setupCatalog       `json:"catalogs"`
	Bodies    []setupBodyRow       `json:"bodies"`
	Modules   []shared.ModuleState `json:"modules"`
}

// defKey è la definizione di un processo in forma confrontabile: senza le etichette per lingua,
// che sono solo visualizzazione.
func defKey(w *engine.Workflow) string {
	if w == nil {
		return ""
	}
	c := *w
	c.Phases = make([]engine.Phase, len(w.Phases))
	for i, ph := range w.Phases {
		ph.Labels = nil
		c.Phases[i] = ph
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// baseline è il processo come l'ha lasciato l'ultima partenza, alla nascita o con un modello applicato dopo: un modello che
// adatta un processo non è una modifica da ripristinare, altrimenti «Ripristina» disferebbe la scelta. Le versioni create dalla stessa
// transazione (creazione del tenant, «tenant provision» o applicazione di un modello) hanno lo stesso
// created_at, perché now() è quello d'inizio transazione. L'ultima di quelle è il pacchetto di partenza
// con le integrazioni dei moduli (gate delle valutazioni e dei requisiti, regole) già dentro: è ciò a
// cui si torna, non il file nudo. 0 = nessuna versione pubblicata.
func baseline(ctx context.Context, tx pgx.Tx, processKey string) (int, error) {
	return setup.ProcessBaselineVersion(ctx, tx, processKey)
}

// originalOf è la definizione di partenza di un processo (nil se non c'è una versione di riferimento).
func (s *Server) originalOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*engine.Workflow, error) {
	n, err := baseline(ctx, tx, key)
	if err != nil || n == 0 {
		return nil, err
	}
	return s.Engine.VersionDefinition(ctx, tx, actor, key, n)
}

func (s *Server) starterBundle(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*engine.Bundle, error) {
	cat, err := s.Engine.Catalog(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range cat.Starters {
		if cat.Starters[i].Key == key {
			b := cat.Starters[i]
			return &b, nil
		}
	}
	return nil, engine.ErrNotFound
}

// setupApplied restituisce che cosa è stato applicato in organizzazione: modelli, processi, cataloghi di partenza, organi e moduli.
func (s *Server) setupApplied(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*setupApplied, error) {
		return s.readApplied(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) readApplied(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*setupApplied, error) {
	out := &setupApplied{Models: []setupAppliedModel{}, Processes: []setupProcess{}, Catalogs: []setupCatalog{}, Bodies: []setupBodyRow{}}
	var err error
	if out.Models, err = setup.AppliedModels(ctx, tx); err != nil {
		return nil, err
	}
	if out.Models == nil {
		out.Models = []setupAppliedModel{}
	}

	cat, err := s.Engine.Catalog(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	restored, err := setup.RestoredProcesses(ctx, tx)
	if err != nil {
		return nil, err
	}
	// A4: da quale modello viene ogni processo, dove il registro lo sa. Le righe «ripristino» non dicono da dove viene.
	carried, err := setup.ProcessModels(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, st := range cat.Starters {
		row, ok, err := s.appliedProcessRow(ctx, tx, actor, st.Key, carried, restored)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Processes = append(out.Processes, row)
		}
	}

	if out.Catalogs, err = setup.StarterCatalogs(ctx, tx); err != nil {
		return nil, err
	}
	if out.Catalogs == nil {
		out.Catalogs = []setupCatalog{}
	}

	if err := appendAppliedBodies(ctx, tx, out); err != nil {
		return nil, err
	}
	out.Modules, err = shared.ReadModules(ctx, tx)
	return out, err
}

// appliedProcessRow descrive un processo di partenza e dice se è cambiato rispetto all'originale; ok è falso se il processo non esiste più.
func (s *Server) appliedProcessRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, carried map[string]string, restored map[string]time.Time) (setupProcess, bool, error) {
	info, err := s.Engine.GetProcess(ctx, tx, actor, key)
	if errors.Is(err, engine.ErrNotFound) {
		return setupProcess{}, false, nil
	}
	if err != nil {
		return setupProcess{}, false, err
	}
	row := setupProcess{Key: key, Name: info.Name, Type: info.TypeKey, TypeName: info.TypeName, State: "modified", Archived: info.Archived, HasDraft: info.Draft != nil, Model: carried[key]}
	for _, v := range info.Versions {
		if v.Status == "published" {
			row.Version = v.Number
		}
	}
	orig, err := s.originalOf(ctx, tx, actor, key)
	if err != nil {
		return setupProcess{}, false, err
	}
	switch {
	case orig == nil:
		row.State = "unknown"
	case info.Current != nil && defKey(info.Current) == defKey(orig):
		row.State = "original"
	}
	if at, ok := restored[key]; ok {
		row.Restored = &at
	}
	return row, true, nil
}

// appendAppliedBodies aggiunge gli organi che i modelli hanno creato.
func appendAppliedBodies(ctx context.Context, tx pgx.Tx, out *setupApplied) error {
	for _, m := range SetupCatalogItem {
		for _, b := range m.Bodies {
			key, name, model, err := setup.AppliedBody(ctx, tx, b.Key, []string{b.It, b.En}, m.Key)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			out.Bodies = append(out.Bodies, setupBodyRow{Key: key, Name: name, Model: model})
		}
	}
	return nil
}

type setupRestorePreview struct {
	Key      string           `json:"key"`
	Name     string           `json:"name"`
	Modified bool             `json:"modified"`
	Version  int              `json:"version"`
	HasDraft bool             `json:"has_draft"`
	Elements int              `json:"elements"`
	Current  *engine.Workflow `json:"current"`
	Original *engine.Workflow `json:"original"`
}

func (s *Server) restoreContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*setupRestorePreview, error) {
	if _, err := s.starterBundle(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	info, err := s.Engine.GetProcess(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	orig, err := s.originalOf(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if orig == nil {
		return nil, engine.InvalidCode("validation.setup.restore_invalid", "key", "non c'è una versione di partenza a cui tornare")
	}
	out := &setupRestorePreview{Key: key, Name: info.Name, HasDraft: info.Draft != nil, Current: info.Current, Original: orig}
	for _, v := range info.Versions {
		if v.Status == "published" {
			out.Version, out.Elements = v.Number, v.Elements
		}
	}
	out.Modified = info.Current == nil || defKey(info.Current) != defKey(orig)
	return out, nil
}

// setupRestorePreview mostra che cosa cambierebbe riportando un processo al pacchetto di partenza: versione attuale e versione originale.
// Risponde con errore se non c'è una versione di partenza a cui tornare.
func (s *Server) setupRestorePreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*setupRestorePreview, error) {
		return s.restoreContext(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
	})
}

// setupRestore riporta un processo al pacchetto di partenza pubblicando una nuova versione.
// from_version è la versione mostrata dall'anteprima: se nel frattempo qualcuno ha pubblicato la richiesta è respinta per conflitto; se il processo è già quello di partenza non fa nulla e lo segnala. Restituisce lo stato aggiornato di ciò che è applicato.
func (s *Server) setupRestore(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		// FromVersion è la versione che l'anteprima mostrava: se nel frattempo qualcuno ha pubblicato, si ferma.
		FromVersion int `json:"from_version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupApplied, error) {
		ctx := r.Context()
		actor := shared.ActorOf(r, p)
		key := r.PathValue("key")
		prev, err := s.restoreContext(ctx, tx, actor, key)
		if err != nil {
			return nil, err
		}
		if in.FromVersion != prev.Version {
			return nil, engine.ErrConflict
		}
		if !prev.Modified {
			return nil, engine.InvalidCode("validation.setup.nothing_to_restore", "key", "il processo è già quello di partenza")
		}
		raw, err := json.Marshal(prev.Original)
		if err != nil {
			return nil, err
		}
		const notes = "Ripristino del pacchetto di partenza"
		if _, err := s.Engine.SaveDraft(ctx, tx, actor, key, raw, notes); err != nil {
			return nil, err
		}
		if _, problems, err := s.Engine.Publish(ctx, tx, actor, key, notes); err != nil {
			if engine.HasErrors(problems) {
				return nil, engine.InvalidCode("validation.setup.restore_invalid", "key", "il pacchetto di partenza non è compatibile con i dati attuali: %s", problems[0].Msg)
			}
			return nil, err
		}
		if err := setup.RecordProcessRestore(ctx, tx, key, p.MemberID); err != nil {
			return nil, err
		}
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return nil, err
		}
		if err := tenant.Localize(ctx, tx, lang); err != nil {
			return nil, err
		}
		if err := setupAudit(ctx, tx, r, p, "setup.process.restore", processRestorePayload{Process: key, FromVersion: in.FromVersion}); err != nil {
			return nil, err
		}
		return s.readApplied(ctx, tx, actor)
	})
}

// setupVerify: una persona conferma di aver verificato i testi di un catalogo di partenza.
func (s *Server) setupVerify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupApplied, error) {
		ctx := r.Context()
		key := r.PathValue("key")
		ok, err := setup.StarterFrameworkExists(ctx, tx, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrNotFound
		}
		if err := setup.RecordCatalogVerified(ctx, tx, key, p.MemberID); err != nil {
			return nil, err
		}
		if err := setupAudit(ctx, tx, r, p, "setup.catalog.verify", catalogVerifyPayload{Catalog: key}); err != nil {
			return nil, err
		}
		return s.readApplied(ctx, tx, shared.ActorOf(r, p))
	})
}
