// Package sectest è il test di sicurezza pianificato (pentest, DAST, revisione del codice, audit): un
// elemento «PT-n» con il suo ciclo di vita, la lista di controllo della preparazione, i rilievi che
// diventano vulnerabilità come le altre, la verifica in blocco dei requisiti coperti dall'esito e la
// ripetizione periodica secondo la criticità dell'applicazione (docs/test-sicurezza.md).
package sectest

import (
	"context"
	"embed"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/platform/rbac"
)

const (
	TypeKey   = "security_test"
	SpaceKey  = "SIC"
	AppType   = "application"
	ProjType  = "project"
	RoleOwner = "security_test_owner" // chi segue il test in sicurezza (diventa verificatore dei requisiti coperti)
	RoleTest  = "security_tester"     // chi esegue il test, anche esterno
	RolePM    = "project_manager"

	// Collector è il raccoglitore delle verifiche automatiche che nascono dall'esito di un test.
	Collector = "security_test"

	ActionStage    = "sectest_stage"
	CheckChecklist = "sectest_checklist"
	CheckOutcome   = "sectest_esito"
)

// Tipi di test (coincidono con i metodi di verifica dei requisiti dove esistono).
var Kinds = []string{"pentest", "dast", "revisione_codice", "audit"}

// Esiti di un test concluso.
const (
	OutcomePassed   = "superato"
	OutcomeFindings = "superato_con_rilievi"
	OutcomeFailed   = "non_superato"
)

var outcomes = []string{OutcomePassed, OutcomeFindings, OutcomeFailed}

// Stadi (specchio della fase del processo; le fasi restano configurabili).
const (
	StageRequested = "requested"
	StagePreparing = "preparing"
	StagePlanned   = "planned"
	StageRunning   = "running"
	StageConcluded = "concluded"
	StageCancelled = "cancelled"
)

var stages = []string{StageRequested, StagePreparing, StagePlanned, StageRunning, StageConcluded, StageCancelled}

//go:embed starter/*.json
var starters embed.FS

var starterFiles = []string{"security_test_standard.json"}

// Service è il modulo.
type Service struct {
	eng *engine.Service
	req *requirements.Service
	dso *devsecops.Service
	Now func() time.Time
}

// Register collega il modulo al motore: fatti, controlli dei gate di fase, azione dello stadio, pacchetti
// di partenza.
func Register(eng *engine.Service, req *requirements.Service, dso *devsecops.Service) *Service {
	s := &Service{eng: eng, req: req, dso: dso, Now: time.Now}
	eng.Facts(TypeKey, s.testFacts)
	eng.Facts(AppType, s.appFacts)
	eng.Facts(ProjType, s.projectFacts)
	describeFacts(eng)
	s.registerDeadlines()
	eng.Guard(CheckChecklist, s.guardChecklist)
	eng.Guard(CheckOutcome, s.guardOutcome)
	eng.Action(ActionStage, s.actionStage, func(_ context.Context, _ pgx.Tx, a engine.Action) ([]string, error) {
		if !slices.Contains(stages, a.Ref) {
			return []string{"stadio non ammesso"}, nil
		}
		return nil, nil
	})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionStage, Name: "Imposta lo stadio del test di sicurezza",
		Description: "Usata dal processo dei test di sicurezza: requested, preparing (prepara la lista di controllo), planned, running, concluded, cancelled.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	return s
}

func (s *Service) today() time.Time {
	t := s.Now().In(rome())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

var romeLoc *time.Location

func rome() *time.Location {
	if romeLoc == nil {
		if l, err := time.LoadLocation("Europe/Rome"); err == nil {
			romeLoc = l
		} else {
			romeLoc = time.UTC
		}
	}
	return romeLoc
}

// canSecure: chi fa sicurezza (gestisce le vulnerabilità) o amministra l'organizzazione.
func canSecure(a engine.Actor) bool { return a.Has(rbac.DevsecopsVuln) || a.Has(rbac.TenantAdmin) }

// canManage: chi può creare e curare i test: la sicurezza o chi scrive elementi.
func canManage(a engine.Actor) bool { return canSecure(a) || a.Has(rbac.ElementWrite) }

func canRead(a engine.Actor) bool { return a.Has(rbac.ElementRead) }

// canConfigure: impostazioni del modulo (lista di partenza, cadenza).
func canConfigure(a engine.Actor) bool { return a.Has(rbac.DevsecopsAdmin) || a.Has(rbac.TenantAdmin) }

// elevated è l'attore del test con i permessi sugli elementi che servono a crearli e curarli: chi ha il
// permesso del modulo (canManage) li usa anche senza element.write.
func elevated(a engine.Actor) engine.Actor {
	a.Permissions = append(slices.Clone(a.Permissions), rbac.ElementRead, rbac.ElementWrite)
	return a
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
