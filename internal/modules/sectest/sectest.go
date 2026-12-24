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
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

const (
	// TypeKey è il tipo di elemento «test di sicurezza».
	TypeKey = "security_test"
	// SpaceKey è lo spazio «SIC» dei test di sicurezza.
	SpaceKey = "SIC"
	// AppType è il tipo di elemento «applicazione» su cui si fa il test.
	AppType = "application"
	// ProjType è il tipo di elemento «progetto» a cui un test si può collegare.
	ProjType = "project"
	// RoleOwner è il ruolo di chi segue il test per la sicurezza.
	RoleOwner = "security_test_owner" // chi segue il test in sicurezza (diventa verificatore dei requisiti coperti)
	// RoleTest è il ruolo di chi esegue il test, anche esterno.
	RoleTest = "security_tester" // chi esegue il test, anche esterno
	// RolePM è il ruolo del project manager sul progetto collegato.
	RolePM = "project_manager"

	// Collector è il raccoglitore delle verifiche automatiche che nascono dall'esito di un test.
	Collector = "security_test"

	// ActionStage è l'azione di processo che porta il test da uno stadio all'altro.
	ActionStage = "sectest_stage"
	// CheckChecklist è il controllo (gate) che impedisce di avanzare finché la lista di controllo della
	// preparazione ha voci aperte.
	CheckChecklist = "sectest_checklist"
	// CheckOutcome è il controllo (gate) che chiede un esito registrato prima di concludere il test.
	CheckOutcome = "sectest_outcome"
)

// Tipi di test (coincidono con i metodi di verifica dei requisiti dove esistono).
var Kinds = []string{"pentest", "dast", "code_review", "audit"}

// Esiti di un test concluso.
const (
	OutcomePassed   = "passed"
	OutcomeFindings = "passed_with_findings"
	OutcomeFailed   = "failed"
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
	eng.Facts(AppType, s.appFacts, "next_pentest", "pentest_overdue")
	eng.Facts(ProjType, s.projectFacts)
	for _, typ := range []string{AppType, ProjType} {
		eng.FactModule(typ, modules.Devsecops, "next_pentest", "pentest_*", "late_checklists", "open_checklists",
			"open_findings", "open_critical_findings", "open_high_findings")
	}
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
