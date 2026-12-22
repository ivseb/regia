package requirements

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Gate di rilascio per le pipeline (devsecops.md §3.5)

// GateImpact è un impatto valutato dal gate di rilascio.
type GateImpact struct {
	Impact     string  `json:"impact"`
	ImpactTtl  string  `json:"impact_title"`
	Request    string  `json:"request"`
	RequestTtl string  `json:"request_title"`
	Phase      string  `json:"phase"`
	Summary    Summary `json:"summary"`
}

// GateApplication è l'applicazione di cui il gate valuta il rilascio.
type GateApplication struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Code  string `json:"code"`
	Title string `json:"title"`
}

// GateResult è la risposta del gate di rilascio.
type GateResult struct {
	Allowed     bool            `json:"allowed"`
	Application GateApplication `json:"application"`
	Impacts     []GateImpact    `json:"impacts"`
	Reasons     []string        `json:"reasons"`
	CheckedAt   time.Time       `json:"checked_at"`
}

// ReleaseGate dice se un'applicazione può andare in produzione: per la richiesta indicata,
// oppure per tutte le richieste in cui l'applicazione ha un impatto in corso. Sì solo se
// ogni requisito applicabile è verificato o coperto da una deroga valida. La decisione
// finisce nell'audit, con i motivi.
func (s *Service) ReleaseGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, application, request string) (*GateResult, error) {
	res, err := s.GateCheck(ctx, tx, actor, application, request)
	if err != nil {
		return nil, err
	}
	impacts := make([]string, len(res.Impacts))
	missing := 0
	for i, g := range res.Impacts {
		impacts[i] = g.Impact
		missing += len(g.Summary.Missing)
	}
	if err := audited(ctx, tx, actor, "release_gate.check", "application", res.Application.ID,
		releaseGateAudit{Allowed: res.Allowed, Request: request, Impacts: impacts, Missing: missing}); err != nil {
		return nil, err
	}
	return res, nil
}

// UnappliedCount conta i requisiti della richiesta che non hanno nessuna cella, cioè che non
// sono collegati a nessun impatto: il gate non li può verificare (deroghe e «non applicabile»
// esclusi). Succede quando la richiesta non ha impatti, come nel modello «Demand snello».
func (s *Service) UnappliedCount(ctx context.Context, tx pgx.Tx, requestID string) (int, error) {
	n, err := reqsql.New(tx).UnappliedRequirements(ctx, requestID)
	return int(n), err
}

// GateCheck è la valutazione del gate dei requisiti senza scrivere nell'audit: la usa il gate
// di rilascio del modulo DevSecOps, che registra la propria decisione, e l'anteprima.
func (s *Service) GateCheck(ctx context.Context, tx pgx.Tx, actor engine.Actor, application, request string) (*GateResult, error) {
	application, request = strings.TrimSpace(application), strings.TrimSpace(request)
	if application == "" {
		return nil, engine.Required("application", "indica l'applicazione (codice del catalogo, chiave o id)")
	}
	res := &GateResult{Impacts: []GateImpact{}, Reasons: []string{}, CheckedAt: s.Now().UTC().Truncate(time.Second)}
	q := reqsql.New(tx)
	app, err := q.GateApplication(ctx, application)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	res.Application = GateApplication(app)
	var ids []string
	if request != "" {
		ids, err = q.GateImpactsOfRequest(ctx, reqsql.GateImpactsOfRequestParams{ApplicationID: res.Application.ID, Request: request})
	} else {
		ids, err = q.GateImpactsInProgress(ctx, res.Application.ID)
	}
	if err != nil {
		return nil, err
	}
	wpIDs, err := s.gateWorkPackages(ctx, tx, res.Application.ID, request)
	if err != nil {
		return nil, err
	}
	if request != "" && len(ids) == 0 && len(wpIDs) == 0 {
		return nil, engine.InvalidParams("validation.requirements.no_impact_in_request", "request", map[string]any{"request": request}, "l'applicazione non ha un impatto nella richiesta %s", request)
	}
	sys := reader(actor.MemberID)
	res.Allowed = true
	for _, id := range ids {
		if err := s.gateItem(ctx, tx, sys, res, id); err != nil {
			return nil, err
		}
	}
	// I work package dei progetti legati alla richiesta che toccano l'applicazione e hanno requisiti.
	for _, id := range wpIDs {
		if err := s.gateItem(ctx, tx, sys, res, id); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 && len(wpIDs) == 0 {
		res.Reasons = append(res.Reasons, "nessun impatto in corso per l'applicazione: nessun requisito da verificare")
	}
	return res, nil
}

// gateItem aggiunge al risultato un impatto o un work package con la sua copertura; se non è pronto il cancello non passa.
func (s *Service) gateItem(ctx context.Context, tx pgx.Tx, sys engine.Actor, res *GateResult, id string) error {
	el, err := s.eng.Get(ctx, tx, sys, id)
	if err != nil {
		return err
	}
	parent, err := s.eng.Get(ctx, tx, sys, sqlval.Deref(el.ParentID))
	if err != nil {
		return err
	}
	sum, _, err := s.Coverage(ctx, tx, el)
	if err != nil {
		return err
	}
	res.Impacts = append(res.Impacts, GateImpact{Impact: el.Key, ImpactTtl: el.Title, Request: parent.Key, RequestTtl: parent.Title, Phase: el.State, Summary: sum})
	if !sum.Ready {
		res.Allowed = false
		res.Reasons = append(res.Reasons, parent.Key+" ("+el.Key+"): "+missingMessage(sum.Missing))
	}
	return nil
}

// gateWorkPackages: i work package che toccano l'applicazione e hanno celle di requisiti, dei progetti
// legati alla richiesta indicata oppure (senza richiesta) dei progetti in corso. Così il gate vede i
// requisiti che stanno solo sul progetto, senza nessun impatto sulla richiesta.
func (s *Service) gateWorkPackages(ctx context.Context, tx pgx.Tx, applicationID, request string) ([]string, error) {
	q := reqsql.New(tx)
	if request != "" {
		return q.GateWorkPackagesOfRequest(ctx, reqsql.GateWorkPackagesOfRequestParams{ApplicationID: applicationID, Request: request})
	}
	return q.GateWorkPackagesInProgress(ctx, applicationID)
}
