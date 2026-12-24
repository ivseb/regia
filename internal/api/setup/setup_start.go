package setup

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demandproject"
	"regia/internal/modules/regulated"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// Scelta di partenza di «Inizia da qui»: chi configura dice come vuole lavorare e il sistema sceglie i modelli,
// li combina nell'ordine giusto e li applica in una transazione sola.
//
//	GET    /api/v1/setup/start?choice=…&finance=…   anteprima: cosa si prepara, senza scrivere
//	POST   /api/v1/setup/start                      applica la scelta
func (s *Server) startRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/start", shared.Can(rbac.TenantAdmin, s.startPreview))
	mux.HandleFunc("POST /api/v1/setup/start", shared.Can(rbac.TenantAdmin, s.startApply))
}

const (
	startRegulated = "regulated" // richieste, progetti e rilasci con controlli
	startStandard  = "standard"  // richieste e progetti, in modo semplice
	startTeam      = "team"      // solo il lavoro di un team
	startEmpty     = "empty"     // da vuoto
)

// financeCatalogs sono le norme di una banca o di un'assicurazione; con DORA tra i cataloghi il modello la lascia accesa.
var financeCatalogs = []string{"dora", "nis2"}

type startInput struct {
	Choice string `json:"choice"`
	// Finance: banca o assicurazione, aggiunge DORA e NIS2.
	Finance bool `json:"finance"`
	setupParams
}

// startModels dà i modelli della scelta, nell'ordine in cui si applicano; ok è falso se la scelta non esiste.
func startModels(in startInput) (models []setupModel, ok bool) {
	var keys []string
	switch in.Choice {
	case startRegulated:
		keys = []string{regulated.ModelKey, demandproject.ModelKey}
	case startStandard:
		keys = []string{demandproject.ModelKey}
	case startTeam:
		keys = []string{personaKey}
	case startEmpty:
	default:
		return nil, false
	}
	if in.Finance && in.Choice != startRegulated && in.Choice != startStandard {
		return nil, false // le norme stanno in un modulo che le altre scelte spengono o non toccano
	}
	for _, k := range keys {
		m, found := setupModelByKey(k)
		if !found {
			return nil, false
		}
		m.Light = in.Choice == startStandard // «in modo semplice»: decide lo sponsor, comitati e uffici si aggiungono dopo
		if in.Finance {
			m.Catalogs = append(slices.Clone(m.Catalogs), financeCatalogs...)
			if !slices.Contains(m.ModulesOn, "grc") {
				m.ModulesOn = append(slices.Clone(m.ModulesOn), "grc")
			}
		}
		models = append(models, m)
	}
	return models, true
}

// startedWith ricava la scelta di partenza dai modelli applicati: più modelli insieme sono una scelta sola.
func startedWith(applied []string, last string, chosen bool) string {
	switch {
	case slices.Contains(applied, regulated.ModelKey):
		return startRegulated
	case slices.Contains(applied, demandproject.ModelKey):
		return startStandard
	case slices.Contains(applied, personaKey):
		return startTeam
	case last == "" && chosen:
		return startEmpty
	}
	return last
}

func startInvalid() error {
	return engine.InvalidCode("validation.setup.start_invalid", "choice", "scelta di partenza non valida")
}

// runStart applica i modelli della scelta uno dopo l'altro; con record li scrive in «Che cosa ha portato».
func (s *Server) runStart(ctx context.Context, tx pgx.Tx, p *auth.Principal, actor engine.Actor, in startInput, models []setupModel, record bool) (*setupPreview, error) {
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return nil, err
	}
	all := []setupItem{}
	for _, m := range models {
		items, err := s.modelItems(ctx, tx, p, actor, m, in.setupParams, lang)
		if err != nil {
			return nil, err
		}
		if record {
			if err := recordModelApplication(ctx, tx, m, p.MemberID, items); err != nil {
				return nil, err
			}
		}
		all = mergeItems(all, items)
	}
	out := &setupPreview{Key: in.Choice, Available: true, Items: all, Applied: record}
	out.New, out.Present = countItems(all)
	if len(models) > 0 {
		if out.Story, err = s.story(ctx, tx, actor); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// mergeItems unisce le voci di due modelli: ciò che il primo crea resta «nuovo» anche se il secondo lo trova già fatto.
func mergeItems(into, items []setupItem) []setupItem {
	for _, it := range items {
		at := slices.IndexFunc(into, func(x setupItem) bool { return x.Kind == it.Kind && x.Key == it.Key })
		if at < 0 {
			into = append(into, it)
			continue
		}
		if it.State == "new" {
			into[at].State = it.State
		}
		into[at].Name = it.Name
	}
	return into
}

// startPreview dice cosa preparerebbe la scelta senza lasciare nulla: la esegue in un punto di salvataggio e lo annulla.
func (s *Server) startPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	in := startInput{Choice: q.Get("choice"), Finance: q.Get("finance") == "true", setupParams: setupParams{BoardKey: q.Get("board_key"), TeamName: q.Get("team_name")}}
	models, ok := startModels(in)
	if !ok {
		s.EngineError(w, r, startInvalid())
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupPreview, error) {
		ctx := r.Context()
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = sp.Rollback(ctx) }()
		return s.runStart(ctx, sp, p, shared.ActorOf(r, p), in, models, false)
	})
}

// startApply applica la scelta e la ricorda, così la pagina passa all'elenco dei passi anche se si parte da vuoto.
func (s *Server) startApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in startInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	models, ok := startModels(in)
	if !ok {
		s.EngineError(w, r, startInvalid())
		return
	}
	defer s.Modules.Forget(p.TenantID)
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*setupPreview, error) {
		ctx := r.Context()
		out, err := s.runStart(ctx, tx, p, shared.ActorOf(r, p), in, models, true)
		if err != nil {
			return nil, err
		}
		if err := setup.SetStepReviewed(ctx, tx, stepStart, p.MemberID, true); err != nil {
			return nil, err
		}
		keys := make([]string, len(models))
		for i, m := range models {
			keys[i] = m.Key
		}
		return out, setupAudit(ctx, tx, r, p, "setup.start.apply", startPayload{Choice: in.Choice, Finance: in.Finance, Models: keys, New: out.New, Present: out.Present})
	})
}
