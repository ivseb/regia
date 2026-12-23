package posture

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
)

const (
	// lateAnswer: la risposta del gate vale anche se arriva poco dopo l'installazione, come in UnapprovedInstalls. Prima
	// di allora non si può dire che manchi.
	lateAnswer = 10 * time.Minute
	// freshInstall: dopo un fermo del lavoro periodico si avvisa di ciò che è uscito da poco, il resto si legge nella pagina.
	freshInstall = 7 * 24 * time.Hour
)

// unapprovedNotice: una versione è in uso senza il via libera. Asked: era stato chiesto, e la risposta era no.
type unapprovedNotice struct {
	Event       string `json:"event"`
	Version     string `json:"version,omitempty"`
	Environment string `json:"environment,omitempty"`
	Asked       bool   `json:"asked,omitempty"`
	Security    bool   `json:"security,omitempty"`
	Count       int    `json:"count"`
}

// NoticeUnapproved avvisa delle versioni appena andate in uso senza il via libera, con la stessa regola della sintesi:
// chi risponde dell'applicazione e chi fa sicurezza, una volta per versione. Restituisce quante applicazioni ha segnalato.
func (s *Service) NoticeUnapproved(ctx context.Context, tx pgx.Tx) (int, error) {
	q := posturesql.New(tx)
	active, err := q.ProductionGateActive(ctx)
	if err != nil || !active {
		return 0, err
	}
	ids, err := q.WatchedApplications(ctx)
	if err != nil {
		return 0, err
	}
	now := s.NowUTC()
	rows, err := q.UnapprovedInstalls(ctx, posturesql.UnapprovedInstallsParams{Since: stamp(now.Add(-freshInstall)), Ids: ids})
	if err != nil {
		return 0, err
	}
	var due []string
	for _, r := range rows {
		if now.Sub(r.StartedAt) > lateAnswer {
			due = append(due, r.ID)
		}
	}
	if len(due) == 0 {
		return 0, nil
	}
	told, err := q.TellUnapproved(ctx, due)
	if err != nil {
		return 0, err
	}
	rows = slices.DeleteFunc(rows, func(r posturesql.UnapprovedInstallsRow) bool { return !slices.Contains(told, r.ID) })
	list := unapprovedNotices(rows)
	return len(list), s.TellApplications(ctx, tx, list, unapprovedNotice{Event: "releases_unapproved", Count: len(rows)})
}

// unapprovedNotices fa un avviso per applicazione: dice la versione più recente (le righe arrivano da quella) e quante sono.
func unapprovedNotices(rows []posturesql.UnapprovedInstallsRow) []vulns.AppNotice {
	byApp := map[string]*unapprovedNotice{}
	var order []string
	for _, r := range rows {
		if n := byApp[r.ApplicationID]; n != nil {
			n.Count++
			continue
		}
		byApp[r.ApplicationID] = &unapprovedNotice{Event: "release_unapproved", Version: r.Version, Environment: r.Environment, Asked: r.Asked, Count: 1}
		order = append(order, r.ApplicationID)
	}
	out := make([]vulns.AppNotice, 0, len(order))
	for _, id := range order {
		lead := *byApp[id]
		security := lead
		security.Security = true
		out = append(out, vulns.AppNotice{ApplicationID: id, Lead: lead, Security: security})
	}
	return out
}
