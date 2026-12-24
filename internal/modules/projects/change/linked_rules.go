package change

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/modules"
)

// Regole tra richiesta e progetto (docs/development/automations.md, «Elementi collegati»).
//
// Il legame tra una richiesta e il suo progetto (project_requests) è un dato, e le regole del
// processo possono usarlo senza codice:
//
//   - eventi «linked:enter:<fase | significato:x | categoria:x>» sull'elemento: scattano quando
//     un elemento collegato (il progetto della richiesta, la richiesta d'origine del progetto)
//     entra in quella fase (engine/linked.go);
//   - azione create_project, sulla richiesta: ne fa il progetto (come la creazione manuale e
//     quella automatica); non fa nulla se il progetto c'è già;
//   - azione register_in_portfolio, sul progetto nato senza richiesta: crea a ritroso la
//     richiesta d'origine, la collega e la lascia nella fase iniziale;
//   - set_linked_phase (azione del motore) porta gli elementi collegati in una fase;
//   - il fatto planned_cost del progetto, per confrontarlo con approved_budget.
//
// Senza regole che li usino non cambia nulla: il comportamento di prima (projectMoved,
// requestMoved) resta com'è.

const (
	// ActionCreateProject: dalla richiesta nasce il progetto.
	ActionCreateProject = "create_project"
	// ActionRegisterInPortfolio: dal progetto senza richiesta nasce la richiesta d'origine.
	ActionRegisterInPortfolio = "register_in_portfolio"
	// FactPlannedCost: il costo pianificato del progetto, in euro.
	FactPlannedCost = "planned_cost"
	// FactStartedProjects: quanti progetti nati dalla richiesta sono partiti (in esecuzione, in chiusura o chiusi).
	FactStartedProjects = "started_projects"
	// FactOpenProjects: quanti progetti nati dalla richiesta non sono né chiusi né annullati.
	FactOpenProjects = "open_projects"
	// FactCancelledProjects: quanti progetti nati dalla richiesta sono stati annullati.
	FactCancelledProjects = "canceled_projects"
)

// RetroRequest è la richiesta d'origine che nasce a ritroso da un progetto.
type RetroRequest struct {
	Title       string
	Description string
	UnitID      string // unità richiedente; vuoto = nessuna
	SponsorID   string // membro sponsor; vuoto = nessuno
}

// RetroRequestFunc crea una richiesta (il modulo della domanda, che questo pacchetto non conosce).
type RetroRequestFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RetroRequest) (*engine.Element, error)

// RegisterLinkedRules registra sul motore il legame richiesta-progetto per le regole, le due
// azioni e il fatto del costo pianificato. createRequest può essere nil: senza, register_in_portfolio
// non si registra.
func (s *Service) RegisterLinkedRules(createRequest RetroRequestFunc) {
	eng := s.Eng
	eng.LinkedElements(core.RequestType, func(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
		return itemssql.New(tx).LinkedProjects(ctx, el.ID)
	})
	eng.LinkedElements(core.TypeProject, func(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
		return itemssql.New(tx).LinkedRequests(ctx, el.ID)
	})

	eng.DescribeAction(engine.ActionSchema{Kind: ActionCreateProject, Name: "Crea il progetto dalla richiesta",
		Description: "Sulla richiesta: la fa diventare un progetto, con i dati, i ruoli e gli impatti come per la creazione a mano. " +
			"Se la richiesta ha già un progetto, o non è ancora approvata, non fa nulla.",
		Fields: []engine.ActionField{}})
	eng.Action(ActionCreateProject, s.actionCreateProject)

	eng.Facts(core.TypeProject, s.plannedCostFact)
	eng.DescribeFacts(core.TypeProject, engine.FactInfo{Key: FactPlannedCost,
		Name: "Costo pianificato del progetto (euro: la somma delle stime di costo delle sue parti)", Kind: "number", Example: "50000"})

	eng.Facts(core.TypeProject, s.PartsToAcceptFact)
	eng.DescribeFacts(core.TypeProject, engine.FactInfo{Key: plan.FactPartsToAccept,
		Name: "Parti del progetto che la loro area non ha ancora accettato", Kind: "number", Example: "0"})

	eng.Facts(core.RequestType, s.startedProjectsFact)
	eng.FactModule(core.RequestType, modules.Projects, FactStartedProjects, FactOpenProjects, FactCancelledProjects)
	eng.ActionModule(modules.Projects, ActionCreateProject)
	eng.ActionModule(modules.Demand, ActionRegisterInPortfolio)
	eng.DescribeFacts(core.RequestType, engine.FactInfo{Key: FactStartedProjects,
		Name: "Progetti della richiesta già partiti (in esecuzione, in chiusura o chiusi)", Kind: "number", Example: "1"},
		engine.FactInfo{Key: FactOpenProjects, Name: "Progetti della richiesta ancora aperti (né chiusi né annullati)", Kind: "number", Example: "0"},
		engine.FactInfo{Key: FactCancelledProjects, Name: "Progetti della richiesta annullati", Kind: "number", Example: "0"})

	if createRequest == nil {
		return
	}
	eng.DescribeAction(engine.ActionSchema{Kind: ActionRegisterInPortfolio, Name: "Registra il progetto nel portafoglio",
		Description: "Sul progetto nato senza richiesta: crea la richiesta d'origine (titolo e descrizione del progetto, stessa unità e stesso sponsor se ci sono), " +
			"la collega al progetto e la lascia nella fase iniziale. Se il progetto ha già una richiesta, non fa nulla.",
		Fields: []engine.ActionField{}})
	eng.Action(ActionRegisterInPortfolio, func(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
		return s.actionRegisterInPortfolio(ctx, tx, actor, el, createRequest)
	})
}

// plannedCostFact: la somma delle stime di costo degli impatti (non annullati) delle richieste
// d'origine, in euro. Senza stime il fatto manca: «planned_cost: assente».
func (s *Service) plannedCostFact(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	// Ogni parte conta con la stima scritta da chi la segue; se manca, con quella dell'area toccata da cui nasce.
	// Le aree toccate che non sono ancora una parte del progetto contano con la loro stima.
	cents, err := itemssql.New(tx).PlannedCost(ctx, el.ID)
	if err != nil {
		return err
	}
	if cents != nil {
		f.Set(FactPlannedCost, float64(*cents)/100)
	}
	return nil
}

// startedProjectsFact: quanti progetti nati dalla richiesta sono già partiti, e quanti sono ancora aperti. Servono
// ai cancelli che lasciano andare la richiesta in esecuzione, e poi chiuderla, solo insieme al suo progetto.
func (s *Service) startedProjectsFact(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	ids, err := itemssql.New(tx).ExistingProjects(ctx, el.ID)
	if err != nil {
		return err
	}
	n, open, cancelled := 0, 0, 0
	for _, id := range ids {
		m, cat, err := s.Eng.MeaningOfElement(ctx, tx, id)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if m == engine.MeaningExecution || m == engine.MeaningClosure || cat == "done" {
			n++
		}
		if cat != "done" && cat != "cancelled" {
			open++
		}
		if cat == "cancelled" {
			cancelled++
		}
	}
	f.Set(FactStartedProjects, float64(n))
	f.Set(FactOpenProjects, float64(open))
	f.Set(FactCancelledProjects, float64(cancelled))
	return nil
}

func (s *Service) actionCreateProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != core.RequestType {
		return "create_project vale solo sulle richieste", nil
	}
	if ok, err := core.Installed(ctx, tx); err != nil || !ok {
		return "", core.FirstErr(err, engine.ErrNoEffect)
	}
	// Un progetto annullato non conta: la richiesta che rientra in portafoglio ne fa nascere uno nuovo (fromRequest).
	has, err := itemssql.New(tx).HasActiveProject(ctx, el.ID)
	if err != nil {
		return "", err
	}
	if has {
		return "", engine.ErrNoEffect
	}
	ok, err := plan.RequestApproved(ctx, tx, el)
	if err != nil {
		return "", err
	}
	if !ok {
		return "la richiesta non è ancora approvata: progetto non creato", nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	proj, created, err := s.FromRequestElement(ctx, sp, core.SysActor(actor), el, "")
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return "progetto non creato: " + ve.Error(), nil
		}
		return "", err
	}
	if err := sp.Commit(ctx); err != nil {
		return "", err
	}
	if !created {
		return "", engine.ErrNoEffect
	}
	return "creato il progetto " + proj.Key, nil
}

func (s *Service) actionRegisterInPortfolio(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, create RetroRequestFunc) (string, error) {
	if el.TypeKey != core.TypeProject {
		return "register_in_portfolio vale solo sui progetti", nil
	}
	has, err := itemssql.New(tx).HasRequest(ctx, el.ID)
	if err != nil {
		return "", err
	}
	if has {
		return "", engine.ErrNoEffect
	}
	// Stessa unità e stesso sponsor del progetto, se ci sono.
	roles, err := itemssql.New(tx).SponsorAndUnit(ctx, &el.ID)
	if err != nil {
		return "", err
	}
	in := RetroRequest{Title: el.Title, Description: el.BodyText}
	if roles.SponsorID != nil {
		in.SponsorID = *roles.SponsorID
	}
	if roles.UnitID != nil {
		in.UnitID = *roles.UnitID
	}
	sys := core.SysActor(actor)
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	req, err := create(ctx, sp, sys, in)
	if err == nil {
		err = itemssql.New(sp).LinkRequest(ctx, itemssql.LinkRequestParams{ProjectID: el.ID, RequestID: req.ID})
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if errors.As(err, &ve) || errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			return "richiesta non creata: " + err.Error(), nil
		}
		return "", err
	}
	if err := sp.Commit(ctx); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "project", "created", RetroProjectActivity{Project: el.Key, Retro: true}, nil); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "project", "request", RetroRequestActivity{Request: req.Key}, nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("creata la richiesta d'origine %s", req.Key), nil
}

// RetroProjectActivity è il contenuto dell'evento di storia del progetto per un collegamento fatto a posteriori.
type RetroProjectActivity struct {
	Project string `json:"project"`
	Retro   bool   `json:"retro"`
}

// RetroRequestActivity è il contenuto dell'evento di storia della richiesta per un collegamento fatto a posteriori.
type RetroRequestActivity struct {
	Request string `json:"request"`
}
