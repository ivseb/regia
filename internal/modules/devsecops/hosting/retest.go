package hosting

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/devsecops/internal/hostingsql"
	"regia/internal/modules/devsecops/vulns"
)

type retestNotice struct {
	Event      string `json:"event"`
	Protection string `json:"protection"`
	Until      string `json:"until"`
}

// NoticeProtections avvisa che la prova di una protezione scade entro days giorni, e poi che è scaduta. Una volta per
// ciascuna, finché qualcuno non la riprova. Restituisce quante protezioni ha segnalato.
func (s *Service) NoticeProtections(ctx context.Context, tx pgx.Tx, days int) (int, error) {
	due, err := hostingsql.New(tx).TakeRetestNotices(ctx, int32(days))
	if err != nil || len(due) == 0 {
		return 0, err
	}
	people, err := vulns.SecurityPeople(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, p := range due {
		event := "protection_soon"
		if p.Ended {
			event = "protection_ended"
		}
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindVulnerability, retestRecipients(people, p.VerifiedBy, p.Ended),
			retestNotice{Event: event, Protection: p.Name, Until: p.Until.Format("02/01/2006")}); err != nil {
			return 0, err
		}
	}
	return len(due), nil
}

// retestRecipients: prima della scadenza basta chi l'ha provata, che sa come rifarlo. Se non fa più sicurezza, o se la
// prova è già scaduta e le priorità sono risalite, lo sanno tutti quelli che la fanno.
func retestRecipients(people []string, verifiedBy string, ended bool) []string {
	switch {
	case len(people) == 0 && verifiedBy != "":
		return []string{verifiedBy}
	case !ended && slices.Contains(people, verifiedBy):
		return []string{verifiedBy}
	}
	return people
}
