// Package continuity è la continuità operativa (docs/development/continuity.md): BIA per capability
// con versioni approvate, RTO/RPO richiesti contro dichiarati lungo il grafo dell'architettura,
// piani di continuità (documenti controllati della Knowledge) e test di resilienza con esito che
// diventa evidenza GRC. Le incoerenze si calcolano a ogni lettura e vanno al «dal problema
// all'azione» come problemi di tipo «continuity».
package continuity

import (
	"context"
	"embed"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/continuity/internal/continuitysql"
	"regia/internal/modules/grc"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

const (
	// SpaceKey è la chiave dello spazio con le BIA e i test di resilienza.
	SpaceKey = "ARC"
	// BIAType è il tipo di elemento dell'analisi d'impatto (BIA) di una capability.
	BIAType = "bia"
	// ResTestType è il tipo di elemento del test di resilienza.
	ResTestType = "resilience_test"
	// AppType è il tipo di elemento «applicazione» del catalogo di architettura.
	AppType = "application"
	// CapabilityType è il tipo di elemento «capability» del catalogo di architettura.
	CapabilityType = "capability"
	// ProviderType è il tipo di elemento del fornitore ICT, gestito dal modulo del rischio.
	ProviderType = "ict_provider"
	// PageType è il tipo di elemento della pagina della conoscenza che può fare da piano di continuità.
	PageType = "page"

	// RelPlanFor: pagina della Knowledge → capability o applicazione di cui è il piano di continuità.
	RelPlanFor = "continuity_plan_for"
	// RelSupports è la relazione «sostiene» che il modello di continuità segue lungo il grafo.
	RelSupports = "supports"
	// RelProvided è la relazione «erogato da» verso il fornitore ICT, letta dal modello di continuità.
	RelProvided = "provided_by"

	// Collector è il collettore delle evidenze automatiche dei test.
	Collector = "continuity.test"

	// Fasi dei processi di partenza (le guardie e gli agganci le cercano per nome e categoria).
	PhaseBIAApproved = "Approvata"
	// PhaseTestDone è la fase del test di resilienza eseguito.
	PhaseTestDone = "Eseguito"

	// PermWrite permette di scrivere BIA in bozza e test e di collegare i piani.
	PermWrite = rbac.ContinuityWrite
	// PermApprove permette di approvare la BIA, che ne congela la versione in vigore.
	PermApprove = rbac.ContinuityApprove
	// PermAdmin permette di configurare scale, orizzonti e tipi di test.
	PermAdmin = rbac.ContinuityAdmin
)

// Esiti di un test.
const (
	OutcomePassed   = "passed"
	OutcomeFindings = "passed_with_findings"
	OutcomeFailed   = "failed"
)

var outcomes = []string{OutcomePassed, OutcomeFindings, OutcomeFailed}

//go:embed starter/*.json
var starters embed.FS

// Service è il modulo.
type Service struct {
	eng *engine.Service
	grc *grc.Service
	Now func() time.Time
}

// Register collega il modulo al motore: fatti, gate, agganci alle transizioni, pacchetti di
// partenza, tipo di problema.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng, Now: time.Now}
	eng.Facts(AppType, s.appFacts, "required_rto_minutes", "required_rpo_minutes", "rto_inconsistent", "continuity_issues", "last_test_days",
		"continuity_plan", "bia_critical_function")
	eng.Facts(CapabilityType, s.capabilityFacts)
	for _, typ := range []string{AppType, CapabilityType} {
		eng.FactModule(typ, modules.Continuity, "bia_*", "continuity_*", "last_test_days", "measured_*", "required_*", "mtpd_minutes",
			"rto_inconsistent")
	}
	eng.Facts(BIAType, s.biaFacts)
	eng.FixedPhases(BIAType, PhaseBIAApproved)
	eng.FixedPhases(ResTestType, PhaseTestDone)
	eng.Facts(ResTestType, s.testFacts)
	describeFacts(eng)
	eng.Guard("bia_complete", s.guardBIA)
	eng.Guard("test_outcome", s.guardTest)
	eng.OnTransition(s.afterTransition)
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	registerProblems(s)
	return s
}

// UseGRC collega le evidenze automatiche dei test.
func (s *Service) UseGRC(g *grc.Service) { s.grc = g }

// Can sono le azioni permesse all'attore.
type Can struct {
	Write   bool `json:"write"`
	Approve bool `json:"approve"`
	Admin   bool `json:"admin"`
}

func can(a engine.Actor) Can {
	return Can{Write: a.Has(PermWrite), Approve: a.Has(PermApprove), Admin: a.Has(PermAdmin) || a.Has(rbac.TenantAdmin)}
}

func canRead(a engine.Actor) bool { return a.Has(rbac.ElementRead) }

// isReady dice se il modulo è stato preparato nel tenant (tipi e configurazione).
func isReady(ctx context.Context, tx pgx.Tx) (bool, error) {
	return continuitysql.New(tx).Ready(ctx, BIAType)
}

func requireReady(ctx context.Context, tx pgx.Tx) error {
	ok, err := isReady(ctx, tx)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.continuity.not_ready", "continuity", "la continuità operativa non è ancora preparata in questo tenant")
	}
	return nil
}

func today(now time.Time) time.Time {
	y, m, d := now.In(rome()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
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
