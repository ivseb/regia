package vulns

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
)

// maxNamed è quante applicazioni per volta si nominano una a una a chi fa sicurezza: oltre, un solo riassunto.
const maxNamed = 3

// AppNotice è ciò che si dice di un'applicazione: a chi ne risponde e a chi fa sicurezza, che apre un'altra pagina.
type AppNotice struct {
	ApplicationID  string
	Lead, Security any
}

// TellApplications avvisa chi risponde di ogni applicazione e chi fa sicurezza. Una persona riceve un avviso solo per
// applicazione, anche se è entrambe le cose. Un'applicazione riservata si nomina solo a chi la può vedere; digest dice
// quante sono, senza nomi.
func (s *Service) TellApplications(ctx context.Context, tx pgx.Tx, list []AppNotice, digest any) error {
	if len(list) == 0 {
		return nil
	}
	people, err := SecurityPeople(ctx, tx)
	if err != nil {
		return err
	}
	for _, n := range list {
		contacts, err := ApplicationContacts(ctx, tx, n.ApplicationID)
		if err != nil {
			return err
		}
		if err := s.NotifyVuln(ctx, tx, n.ApplicationID, "", contacts, nil, n.Lead); err != nil {
			return err
		}
		if len(list) > maxNamed {
			continue
		}
		others := slices.DeleteFunc(slices.Clone(people), func(id string) bool { return slices.Contains(contacts, id) })
		if err := s.NotifyVuln(ctx, tx, n.ApplicationID, "", others, nil, n.Security); err != nil {
			return err
		}
	}
	if len(list) <= maxNamed {
		return nil
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindVulnerability, people, digest)
	return err
}
