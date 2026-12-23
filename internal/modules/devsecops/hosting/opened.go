package hosting

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/hostingsql"
	"regia/internal/modules/devsecops/vulns"
)

// openedNotice: un rilascio ha aperto l'applicazione a Internet. Waiting: a Regia risulta altro, e va confermato.
type openedNotice struct {
	Event       string `json:"event"`
	Environment string `json:"environment,omitempty"`
	Waiting     bool   `json:"waiting,omitempty"`
	Security    bool   `json:"security,omitempty"`
	Count       int    `json:"count,omitempty"`
}

// NoticeOpened avvisa delle applicazioni che un rilascio ha appena aperto a Internet: chi ne risponde e chi fa sicurezza.
// Restituisce quante ne ha segnalate.
func (s *Service) NoticeOpened(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := hostingsql.New(tx).TakeOpened(ctx)
	if err != nil {
		return 0, err
	}
	list := openedNotices(rows)
	return len(list), s.TellApplications(ctx, tx, list, openedNotice{Event: "apps_opened", Count: len(list)})
}

// openedNotices mette insieme gli ambienti della stessa applicazione. Se uno è già aperto l'avviso parla di quelli
// aperti: è la notizia più grave, e ciò che aspetta una conferma si legge nella pagina.
func openedNotices(rows []hostingsql.TakeOpenedRow) []vulns.AppNotice {
	open, waiting := map[string][]string{}, map[string][]string{}
	var order []string
	for _, r := range rows {
		if len(open[r.ApplicationID])+len(waiting[r.ApplicationID]) == 0 {
			order = append(order, r.ApplicationID)
		}
		if r.Waiting {
			waiting[r.ApplicationID] = append(waiting[r.ApplicationID], r.Environment)
		} else {
			open[r.ApplicationID] = append(open[r.ApplicationID], r.Environment)
		}
	}
	out := make([]vulns.AppNotice, 0, len(order))
	for _, id := range order {
		n := openedNotice{Event: "app_opened", Environment: strings.Join(open[id], ", ")}
		if len(open[id]) == 0 {
			n.Environment, n.Waiting = strings.Join(waiting[id], ", "), true
		}
		security := n
		security.Security = true
		out = append(out, vulns.AppNotice{ApplicationID: id, Lead: n, Security: security})
	}
	return out
}
