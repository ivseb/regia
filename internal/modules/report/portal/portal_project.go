package portal

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/sqlval"
)

// Il progetto nel dettaglio della richiesta del portale (giro demand → progetto).
//
// Il referente di business non apre il progetto: della sua richiesta vedeva le fasi e, a cose fatte, chiave e
// titolo del progetto. Qui il portale gli dice a che punto è il progetto: lo stato, la fase del piano,
// l'avanzamento e la prossima milestone (dal modulo dei progetti, che il server collega in
// Service.PortalProject) e l'ultimo status report pubblicato (data e semaforo). Niente importi: il budget lo
// vede già sulla richiesta. Il testo del report non passa: lo scrive chi coordina per lo sponsor e può
// contenere importi e nomi.

// PortalProject è il progetto nato dalla richiesta, visto dal portale.
type PortalProject struct {
	// Progress: stato, fasi del piano, avanzamento, prossima milestone e chi coordina (projects.PortalProgress).
	Progress any `json:"progress"`
	// Report: l'ultimo status report pubblicato del progetto; assente se non ce n'è uno.
	Report *PortalReport `json:"report,omitempty"`
}

// PortalReport è l'ultimo status report pubblicato: il periodo che chiude, quando è stato inviato, il semaforo e la
// sintesi scritta da chi coordina (markdown). Le altre sezioni, i semafori di dettaglio e i numeri restano nel progetto.
type PortalReport struct {
	PeriodEnd   string     `json:"period_end"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Overall     string     `json:"overall"` // green | amber | red
	Summary     string     `json:"summary,omitempty"`
}

// portalProject compone il riquadro «il progetto»; nil se la richiesta non ha un progetto o il modulo non c'è.
func (s *Service) portalProject(ctx context.Context, tx pgx.Tx, requestID string) (*PortalProject, error) {
	if s.PortalProject == nil {
		return nil, nil
	}
	view, projectID, err := s.PortalProject(ctx, tx, requestID)
	if err != nil || projectID == "" {
		return nil, err
	}
	out := &PortalProject{Progress: view}
	r, err := portalsql.New(tx).LastSubmittedReport(ctx, projectID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		out.Report = &PortalReport{PeriodEnd: core.Day(r.PeriodEnd), SubmittedAt: r.SubmittedAt, Overall: r.Overall, Summary: strings.TrimSpace(sqlval.Deref(r.Summary))}
	}
	return out, nil
}
