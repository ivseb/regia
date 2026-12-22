package sectest

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/sectest/internal/sectestsql"
	"regia/internal/platform/audit"
)

// FindingInput è un rilievo del rapporto di un test.
type FindingInput struct {
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	Reference   string `json:"reference"` // facoltativo: Regia dà <codice del fornitore>-F01, F02…
	Description string `json:"description"`
	URL         string `json:"url"`
	// Application: serve solo se il test ne prova più di una.
	Application string `json:"application"`
	// Requirements: le chiavi dei requisiti che il rilievo smentisce.
	Requirements []string `json:"requirements"`
}

// FindingsResult sono i rilievi registrati.
type FindingsResult struct {
	Created  int            `json:"created"`
	Findings []FindingBrief `json:"findings"`
}

// AddFindings registra più rilievi in una volta: vulnerabilità come le altre (scadenza dalla politica, team,
// eccezioni), collegate al test e ai requisiti che smentiscono. Solo chi fa sicurezza.
func (s *Service) AddFindings(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, list []FindingInput) (*FindingsResult, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if len(list) == 0 {
		return nil, engine.Required("findings", "indica almeno un rilievo")
	}
	if len(list) > 500 {
		return nil, engine.TooLong("findings", 500, "al massimo 500 rilievi per volta")
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	q := sectestsql.New(tx)
	test, err := q.TestForFindings(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	kind, apps := test.Kind, test.ApplicationIds
	if test.Stage == StageCancelled {
		return nil, engine.InvalidCode("validation.sectest.locked", "stage", "il test è annullato: riaprilo per modificarlo")
	}
	prefix := el.Key
	if test.ExternalRef != nil && *test.ExternalRef != "" {
		prefix = *test.ExternalRef
	}
	n, err := q.CountTestFindings(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	inputs := make([]devsecops.ManualFindingInput, 0, len(list))
	for i, f := range list {
		in, err := s.findingInput(ctx, tx, actor, el, i, f, findingContext{kind: kind, apps: apps, prefix: prefix, existing: int(n)})
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, in)
	}
	ids, err := s.dso.CreateManualFindings(ctx, tx, actor, inputs)
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "security_test", "findings", findingsActivity{Count: len(ids)}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "sectest.findings", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, findingsAudit{Count: len(ids), Findings: ids}); err != nil {
		return nil, err
	}
	all, err := s.findingsOf(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	return &FindingsResult{Created: len(ids), Findings: all}, nil
}

// findingContext raccoglie ciò che del test serve a comporre ogni rilievo.
type findingContext struct {
	kind     string
	apps     []string
	prefix   string
	existing int // rilievi già registrati sul test, per numerare i nuovi
}

// findingInput compone il rilievo i-esimo: applicazione, requisiti smentiti e riferimento.
func (s *Service) findingInput(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, i int, f FindingInput, fc findingContext) (devsecops.ManualFindingInput, error) {
	app, err := findingApplication(ctx, tx, i, f, fc.apps)
	if err != nil {
		return devsecops.ManualFindingInput{}, err
	}
	reqIDs, err := s.findingRequirements(ctx, tx, actor, i, f)
	if err != nil {
		return devsecops.ManualFindingInput{}, err
	}
	reference := strings.TrimSpace(f.Reference)
	if reference == "" {
		reference = fmt.Sprintf("%s-F%02d", fc.prefix, fc.existing+i+1)
	}
	return devsecops.ManualFindingInput{Application: app, Kind: fc.kind, Title: f.Title, Severity: f.Severity, Reference: reference,
		Description: f.Description, Reporter: s.provider(ctx, tx, el.ID), URL: f.URL, SecurityTestID: el.ID, RequirementIDs: reqIDs}, nil
}

// findingApplication sceglie l'applicazione del rilievo: l'unica del test se non è indicata, altrimenti quella indicata se fa parte del test.
func findingApplication(ctx context.Context, tx pgx.Tx, i int, f FindingInput, apps []string) (string, error) {
	app := strings.TrimSpace(f.Application)
	switch {
	case app == "" && len(apps) == 1:
		return apps[0], nil
	case app == "":
		return "", engine.InvalidCode("validation.sectest.finding_app", fmt.Sprintf("findings[%d].application", i), "il test prova più applicazioni: indica a quale si riferisce il rilievo")
	}
	a, err := resolveApp(ctx, tx, app)
	if err != nil {
		return "", err
	}
	if !slices.Contains(apps, a.id) {
		return "", engine.InvalidCode("validation.sectest.finding_app", fmt.Sprintf("findings[%d].application", i), "l'applicazione non fa parte del test")
	}
	return a.id, nil
}

// findingRequirements risolve i requisiti smentiti dal rilievo, senza doppioni.
func (s *Service) findingRequirements(ctx context.Context, tx pgx.Tx, actor engine.Actor, i int, f FindingInput) ([]string, error) {
	var reqIDs []string
	for _, rk := range f.Requirements {
		rk = strings.TrimSpace(rk)
		if rk == "" {
			continue
		}
		r, err := s.eng.Get(ctx, tx, actor, rk)
		if err != nil || r.TypeKey != "requirement" {
			return nil, engine.NotFound(fmt.Sprintf("findings[%d].requirements", i), "", "il requisito %q non esiste", rk)
		}
		if !slices.Contains(reqIDs, r.ID) {
			reqIDs = append(reqIDs, r.ID)
		}
	}
	return reqIDs, nil
}

// findingsActivity e findingsAudit sono i dati mostrati sul test e registrati quando si aggiungono rilievi.
type findingsActivity struct {
	Count int `json:"count"`
}

type findingsAudit struct {
	Count    int      `json:"count"`
	Findings []string `json:"findings"`
}

// provider è la società che ha eseguito il test (il «segnalatore» dei rilievi).
func (s *Service) provider(ctx context.Context, tx pgx.Tx, testID string) string {
	p, _ := sectestsql.New(tx).TestProvider(ctx, testID)
	return p
}

// Findings elenca i rilievi del test.
func (s *Service) Findings(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]FindingBrief, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.findingsOf(ctx, tx, el.ID)
}
