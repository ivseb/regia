package connect

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/connectsql"
	"regia/internal/modules/devsecops/vulns"
)

// Ogni servizio sottostante entra con un nome suo.
type (
	coreService  = core.Service
	vulnsService = vulns.Service
)

// Service legge la salute dei collegamenti e gestisce le chiavi delle pipeline.
type Service struct {
	*coreService
	*vulnsService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, vulnsSvc *vulns.Service) *Service {
	return &Service{coreService: coreSvc, vulnsService: vulnsSvc}
}

// reads: lo stato dei collegamenti lo vede chi vede il catalogo, chi fa sicurezza e chi configura.
func reads(a engine.Actor) bool {
	return a.Has(core.PermRead) || vulns.CanSecure(a) || core.CanConfigure(a)
}

// connects: chi può collegare un'applicazione è chi ne risponde, oppure chi configura DevSecOps.
func connects(a engine.Actor, leadID string) bool {
	return core.CanConfigure(a) || (a.MemberID != "" && a.MemberID == leadID)
}

// application è l'applicazione indicata, se chi chiede la può collegare.
func application(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (connectsql.ApplicationsRow, error) {
	var none connectsql.ApplicationsRow
	if ref == "" {
		return none, engine.ErrNotFound
	}
	rows, err := connectsql.New(tx).Applications(ctx, connectsql.ApplicationsParams{Application: ref})
	if err != nil {
		return none, err
	}
	if len(rows) == 0 {
		return none, engine.ErrNotFound
	}
	if !connects(actor, rows[0].LeadID) {
		return none, engine.ErrForbidden
	}
	return rows[0], nil
}
