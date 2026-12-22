// Package testmgmt è la gestione dei test di Regia (docs/development/test-management.md): il piano
// dei test (casi con passi, cartelle, copertura), i cicli su versione e ambiente, l'esecuzione
// passo per passo, i bug dai passi, i test automatici da JUnit e la migrazione da ALM.
//
// I casi di test sono elementi del motore (tipo «test_case»); cicli, test pianificati, esecuzioni
// e difetti stanno nelle tabelle generiche dei test (migrazione 0120) con origine «native» o
// «import», le stesse che il connettore ALM in lettura riempie con origine «alm»: certificazione
// del rilascio, gate e evidenze le leggono senza guardare l'origine.
package testmgmt

import (
	"context"
	"embed"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/rbac"
)

const (
	// CaseType è il tipo di elemento del caso di test.
	CaseType = "test_case"
	// RelVerifies: caso di test → elemento che verifica (story, epic, bug, requisito…).
	RelVerifies = "verifies"
	// AppType è il tipo di elemento «applicazione» che i test verificano.
	AppType = "application"

	// PermWrite è il permesso di scrivere il piano dei test.
	PermWrite = rbac.TestingWrite
	// PermExecute è il permesso di eseguire i test.
	PermExecute = rbac.TestingExecute
	// PermAdmin è il permesso di amministrare la gestione dei test.
	PermAdmin = rbac.TestingAdmin

	// Limiti del piano dei test.
	maxSteps     = 200
	maxStepText  = 10000
	maxPrecond   = 20000
	maxFolderLen = 200
	maxDepth     = 12
)

// Tipi di caso.
const (
	KindManual    = "manual"
	KindAutomated = "automated"
)

//go:embed starter/*.json
var starters embed.FS

var starterFiles = []string{"test_case_standard.json"}

// Service è il modulo.
type Service struct {
	eng *engine.Service
	imp *importer         // migrazione da ALM (almimport.go)
	ap  *approval.Service // accettazione firmata (acceptance.go); nil senza approvazioni
	Now func() time.Time
}

// Register collega il modulo al motore: pacchetti di partenza dei processi.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng, Now: time.Now}
	registerFacts(eng)
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	return s
}

// Can sono le azioni permesse all'attore.
type Can struct {
	Write   bool `json:"write"`
	Execute bool `json:"execute"`
	Admin   bool `json:"admin"`
}

func can(a engine.Actor) Can {
	return Can{Write: a.Has(PermWrite), Execute: a.Has(PermExecute), Admin: a.Has(PermAdmin) || a.Has(rbac.TenantAdmin)}
}

func canRead(a engine.Actor) bool { return a.Has(rbac.ElementRead) }

// isReady dice se il modulo è stato preparato nel tenant.
func isReady(ctx context.Context, tx pgx.Tx) (bool, error) {
	return testsql.New(tx).ModuleReady(ctx, CaseType)
}

func requireReady(ctx context.Context, tx pgx.Tx) error {
	ok, err := isReady(ctx, tx)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.testing.not_ready", "testing", "la gestione dei test non è ancora preparata in questa organizzazione")
	}
	return nil
}

// Ref è un elemento citato.
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}
