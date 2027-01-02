package architecture

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/architecture"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) eaRoutes(mux *http.ServeMux) {
	const base = "/api/v1/architecture"
	mux.HandleFunc("GET "+base+"/settings", shared.InTenant(s.eaSettings))
	mux.HandleFunc("PUT "+base+"/settings", shared.InTenant(s.eaUpdateSettings))
	mux.HandleFunc("GET "+base+"/capabilities", shared.InTenant(s.eaCapabilities))
	mux.HandleFunc("POST "+base+"/capabilities", shared.InTenant(s.eaCreateCapability))
	mux.HandleFunc("PATCH "+base+"/capabilities/{ref}", shared.InTenant(s.eaUpdateCapability))
	mux.HandleFunc("POST "+base+"/capabilities/{ref}/links", shared.InTenant(s.eaLinkCapability))
	mux.HandleFunc("DELETE "+base+"/capabilities/{ref}/links/{element}", shared.InTenant(s.eaUnlinkCapability))
	mux.HandleFunc("GET "+base+"/relation-types", shared.InTenant(s.eaRelationTypes))
	mux.HandleFunc("POST "+base+"/relation-types", shared.InTenant(s.eaCreateRelationType))
	mux.HandleFunc("PATCH "+base+"/relation-types/{key}", shared.InTenant(s.eaUpdateRelationType))
	mux.HandleFunc("GET "+base+"/relations", shared.InTenant(s.eaRelations))
	mux.HandleFunc("POST "+base+"/relations", shared.InTenant(s.eaCreateRelation))
	mux.HandleFunc("PATCH "+base+"/relations/{id}", shared.InTenant(s.eaUpdateRelation))
	mux.HandleFunc("DELETE "+base+"/relations/{id}", shared.InTenant(s.eaDeleteRelation))
	mux.HandleFunc("GET "+base+"/graph", shared.InTenant(s.eaGraph))
	mux.HandleFunc("GET "+base+"/landscape", shared.InTenant(s.eaLandscape))
	mux.HandleFunc("GET "+base+"/impact/{ref}", shared.InTenant(s.eaImpact))
	mux.HandleFunc("GET "+base+"/profile/{ref}", shared.InTenant(s.eaProfile))
	mux.HandleFunc("PUT "+base+"/applications/{ref}/time", shared.InTenant(s.eaSetTime))
	mux.HandleFunc("PUT "+base+"/applications/{ref}/technologies", shared.InTenant(s.eaSetTechnologies))
	mux.HandleFunc("GET "+base+"/technologies", shared.InTenant(s.eaTechnologies))
	mux.HandleFunc("POST "+base+"/technologies", shared.InTenant(s.eaSaveTechnology))
	mux.HandleFunc("PATCH "+base+"/technologies/{id}", shared.InTenant(s.eaSaveTechnology))
	mux.HandleFunc("DELETE "+base+"/technologies/{id}", shared.InTenant(s.eaDeleteTechnology))
	mux.HandleFunc("GET "+base+"/rationalization", shared.InTenant(s.eaRationalization))
	mux.HandleFunc("GET "+base+"/related-diagrams/{ref}", shared.InTenant(s.relatedDiagrams))
	mux.HandleFunc("POST "+base+"/diagrams/{id}/actions", shared.InTenant(s.diagramAction))
	mux.HandleFunc("GET "+base+"/diagrams", shared.InTenant(s.eaDiagrams))
	mux.HandleFunc("POST "+base+"/diagrams", shared.InTenant(s.eaCreateDiagram))
	mux.HandleFunc("POST "+base+"/diagrams/c4", shared.InTenant(s.eaGenerateC4))
	mux.HandleFunc("GET "+base+"/diagrams/{id}", shared.InTenant(s.eaDiagram))
	mux.HandleFunc("PUT "+base+"/diagrams/{id}", shared.InTenant(s.eaUpdateDiagram))
	mux.HandleFunc("DELETE "+base+"/diagrams/{id}", shared.InTenant(s.eaDeleteDiagram))
	mux.HandleFunc("GET "+base+"/catalog/export", shared.InTenant(s.eaExport))
	mux.HandleFunc("POST "+base+"/catalog/import", shared.InTenant(s.eaImport))
}

// eaSettings restituisce le impostazioni dell'architettura aziendale.
func (s *Server) eaSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Settings, error) {
		return s.Architecture.Settings(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// eaUpdateSettings salva le impostazioni dell'architettura aziendale.
func (s *Server) eaUpdateSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.Settings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Settings, error) {
		return s.Architecture.UpdateSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// eaCapabilities elenca le capacità di business, con livello e percorso dalla radice.
func (s *Server) eaCapabilities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.Capabilities(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[architecture.Capability]{Items: items}, err
	})
}

// eaCreateCapability crea una capacità di business.
func (s *Server) eaCreateCapability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.CapabilityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Capability, error) {
		return s.Architecture.CreateCapability(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// eaUpdateCapability modifica una capacità di business.
func (s *Server) eaUpdateCapability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.CapabilityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Capability, error) {
		return s.Architecture.UpdateCapability(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// eaLinkCapability collega un elemento a una capacità di business.
func (s *Server) eaLinkCapability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in linkCapabilityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.LinkCapability(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.ElementID)
	})
}

// eaUnlinkCapability scollega un elemento da una capacità di business.
func (s *Server) eaUnlinkCapability(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.UnlinkCapability(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("element"))
	})
}

// eaRelationTypes elenca i tipi di relazione tra elementi dell'architettura.
func (s *Server) eaRelationTypes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.RelationTypes(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[architecture.RelationType]{Items: items}, err
	})
}

// eaCreateRelationType crea un tipo di relazione tra elementi dell'architettura.
func (s *Server) eaCreateRelationType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.RelationTypeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.RelationType, error) {
		return s.Architecture.CreateRelationType(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// eaUpdateRelationType modifica un tipo di relazione, identificato da `key`.
func (s *Server) eaUpdateRelationType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.RelationTypeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.RelationType, error) {
		return s.Architecture.UpdateRelationType(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

// eaRelations elenca le relazioni tra elementi, filtrabili per categoria, elemento e testo; `scope` dà solo quelle fra applicazioni, asset e capability (`architecture`) o solo le altre (`work`).
// L'elenco è paginato (al più 5000 voci) e indica con `more` se ce ne sono altre.
func (s *Server) eaRelations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		limit, offset := shared.PageParams(r)
		if limit == 0 || limit > 5000 {
			limit = 5000
		}
		items, err := s.Architecture.RelationsPage(r.Context(), tx, shared.ActorOf(r, p), architecture.RelationQuery{
			Category: q.Get("category"), Element: q.Get("element"), Text: q.Get("q"), Scope: q.Get("scope"), Limit: limit + 1, Offset: offset})
		more := len(items) > limit
		if more {
			items = items[:limit]
		}
		return pageResponse[architecture.Relation]{Items: items, More: more}, err
	})
}

// eaCreateRelation crea una relazione tra due elementi dell'architettura.
func (s *Server) eaCreateRelation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.RelationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.Relation, error) {
		return s.Architecture.CreateRelation(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// eaUpdateRelation modifica gli attributi di una relazione; gli attributi ammessi dipendono dal tipo di relazione.
func (s *Server) eaUpdateRelation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Gli attributi dipendono dallo schema del tipo di relazione, quindi restano una mappa.
	var in struct {
		Attrs map[string]any `json:"attrs"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.Relation, error) {
		return s.Architecture.UpdateRelation(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Attrs)
	})
}

// eaDeleteRelation elimina una relazione tra elementi.
func (s *Server) eaDeleteRelation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.DeleteRelation(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// eaGraph restituisce il grafo delle relazioni tra gli elementi dell'architettura.
func (s *Server) eaGraph(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Graph, error) {
		return s.Architecture.Graph(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// eaLandscape descrive le applicazioni della mappa: che cosa fanno, con quali tecnologie e chi ne risponde.
func (s *Server) eaLandscape(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.Landscape(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[architecture.LandscapeApp]{Items: items}, err
	})
}

// eaImpact: ?direction=dependents|dependencies&depth=N&format=csv
func (s *Server) eaImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	depth, _ := strconv.Atoi(q.Get("depth"))
	var res *architecture.ImpactResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		res, err = s.Architecture.Impact(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), q.Get("direction"), depth)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if q.Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="impatto-`+res.Root.Key+`-`+time.Now().Format(time.DateOnly)+`.csv"`)
		_, _ = w.Write(architecture.ImpactCSV(res))
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// eaProfile restituisce il profilo di architettura di un elemento (id o chiave).
func (s *Server) eaProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Profile, error) {
		return s.Architecture.Profile(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// eaSetTime imposta la valutazione TIME (tollerare, investire, migrare, eliminare) di un'applicazione.
func (s *Server) eaSetTime(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.TimeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.SetTime(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// eaSetTechnologies imposta l'elenco delle tecnologie usate da un'applicazione, sostituendo quello precedente.
func (s *Server) eaSetTechnologies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in setTechnologiesInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if in.IDs == nil {
		in.IDs = []string{}
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.SetTechnologies(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.IDs)
	})
}

// eaTechnologies elenca le tecnologie del catalogo.
func (s *Server) eaTechnologies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.Technologies(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[architecture.Technology]{Items: items}, err
	})
}

// eaSaveTechnology crea una tecnologia (POST) o ne modifica una esistente (PATCH).
func (s *Server) eaSaveTechnology(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.TechnologyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	shared.TenantJSON(s.State, w, r, p, false, status, func(tx pgx.Tx) (*architecture.Technology, error) {
		return s.Architecture.SaveTechnology(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// eaDeleteTechnology elimina una tecnologia dal catalogo.
func (s *Server) eaDeleteTechnology(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.DeleteTechnology(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// eaRationalization restituisce l'analisi di razionalizzazione del parco applicativo.
func (s *Server) eaRationalization(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.Rationalization, error) {
		return s.Architecture.Rationalization(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// eaDiagrams elenca i diagrammi di architettura.
func (s *Server) eaDiagrams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.Diagrams(r.Context(), tx, shared.ActorOf(r, p))
		return itemsResponse[architecture.Diagram]{Items: items}, err
	})
}

// eaDiagram restituisce un diagramma di architettura con i suoi elementi.
func (s *Server) eaDiagram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*architecture.DiagramView, error) {
		return s.Architecture.DiagramView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// eaCreateDiagram crea un diagramma di architettura.
func (s *Server) eaCreateDiagram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.DiagramInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*architecture.DiagramView, error) {
		return s.Architecture.CreateDiagram(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// eaGenerateC4 genera (o riapre, se esiste già) il diagramma C4 di un'applicazione o di un asset.
func (s *Server) eaGenerateC4(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.C4Input
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.DiagramView, error) {
		v, _, err := s.Architecture.GenerateC4(r.Context(), tx, shared.ActorOf(r, p), in)
		return v, err
	})
}

// eaUpdateDiagram sostituisce il contenuto di un diagramma di architettura.
func (s *Server) eaUpdateDiagram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.DiagramInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.DiagramView, error) {
		return s.Architecture.UpdateDiagram(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// eaDeleteDiagram elimina un diagramma di architettura.
func (s *Server) eaDeleteDiagram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Architecture.DeleteDiagram(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// eaExport: ?format=json (catalogo completo) oppure ?format=csv&what=capabilities|dependencies
func (s *Server) eaExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	var body []byte
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if q.Get("format") == "csv" {
			var err error
			body, err = s.Architecture.ExportCSV(r.Context(), tx, shared.ActorOf(r, p), q.Get("what"))
			return err
		}
		b, err := s.Architecture.ExportCatalog(r.Context(), tx, shared.ActorOf(r, p))
		if err != nil {
			return err
		}
		body, err = json.MarshalIndent(b, "", "  ")
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	day := time.Now().Format(time.DateOnly)
	if q.Get("format") == "csv" {
		name := "capability"
		if q.Get("what") == "dependencies" {
			name = "dipendenze"
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`-`+day+`.csv"`)
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="architettura-`+day+`.json"`)
	}
	_, _ = w.Write(body)
}

// eaImport importa elementi e relazioni del catalogo di architettura.
// Con `dry_run=true` restituisce il rapporto dell'importazione senza salvare nulla.
func (s *Server) eaImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.EAImportInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	dry := r.URL.Query().Get("dry_run") == "true"
	var rep *architecture.EAImportReport
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		rep, err = s.Architecture.ImportCatalog(r.Context(), tx, shared.ActorOf(r, p), in, dry)
		return err
	})
	if err != nil && !(errors.Is(err, architecture.ErrDryRun) && rep != nil) {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, rep)
}

// relatedDiagrams elenca i diagrammi che contengono l'elemento indicato (id o chiave).
// Serve il permesso di lettura del catalogo.
func (s *Server) relatedDiagrams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Architecture.RelatedDiagrams(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemsResponse[architecture.Diagram]{Items: items}, err
	})
}

// diagramAction esegue un'azione su un diagramma salvato: collegare o scollegare un elemento, ripristinare una revisione, promuovere una proposta in applicazione o in relazione.
// `version` deve essere quella corrente del diagramma; restituisce il diagramma aggiornato.
func (s *Server) diagramAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in architecture.DiagramAction
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*architecture.DiagramView, error) {
		return s.Architecture.ActOnDiagram(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}
