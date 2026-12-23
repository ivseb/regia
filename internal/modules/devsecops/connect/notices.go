package connect

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/devsecops/internal/connectsql"
	"regia/internal/modules/devsecops/vulns"
)

const (
	// freshSilence: si avvisa solo di chi ha smesso da poco. Al primo giro, o dopo un fermo del lavoro notturno, i
	// silenzi vecchi si leggono nella pagina e non diventano una valanga di avvisi.
	freshSilence = 7 * 24 * time.Hour
	keyNotice30  = 30
	dayLayout    = "02/01/2006"
)

// NoticeConnections avvisa di chi ha appena smesso di mandare dati e delle chiavi che scadono: un avviso per
// applicazione a chi ne risponde e un riassunto a chi fa sicurezza. Restituisce quante applicazioni ha segnalato.
func (s *Service) NoticeConnections(ctx context.Context, tx pgx.Tx) (int, error) {
	apps, err := load(ctx, tx, s.NowUTC(), connectsql.ApplicationsParams{Everyone: true})
	if err != nil {
		return 0, err
	}
	stopped, err := s.noticeStopped(ctx, tx, apps)
	if err != nil {
		return stopped, err
	}
	return stopped, s.noticeKeys(ctx, tx, apps)
}

// newlyStopped separa i servizi fermi di cui non si è ancora detto e dice da quando, se è abbastanza recente da avvisare.
func (a *ApplicationHealth) newlyStopped() (ids []string, since *time.Time) {
	for _, s := range a.Services {
		if s.State != StateStopped || (s.told != nil && !s.told.Before(*s.LastAt)) {
			continue
		}
		ids = append(ids, s.ID)
		if s.late <= freshSilence {
			since = latest(since, s.LastAt)
		}
	}
	return ids, since
}

func (s *Service) noticeStopped(ctx context.Context, tx pgx.Tx, apps []ApplicationHealth) (int, error) {
	var told []string
	count := 0
	for i := range apps {
		ids, since := apps[i].newlyStopped()
		told = append(told, ids...)
		if since == nil {
			continue
		}
		count++
		if err := s.tellLead(ctx, tx, &apps[i], "", stoppedNotice{Event: "connection_stopped", Since: since.Format(dayLayout)}); err != nil {
			return count, err
		}
	}
	if len(told) == 0 {
		return 0, nil
	}
	if err := connectsql.New(tx).TellSilence(ctx, told); err != nil || count == 0 {
		return count, err
	}
	people, err := vulns.SecurityPeople(ctx, tx)
	if err != nil {
		return count, err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindVulnerability, people, digestNotice{Event: "connections_stopped", Count: count})
	return count, err
}

func (s *Service) noticeKeys(ctx context.Context, tx pgx.Tx, apps []ApplicationHealth) error {
	due, err := connectsql.New(tx).TakeKeyNotices(ctx, keyNotice30)
	if err != nil || len(due) == 0 {
		return err
	}
	byID := make(map[string]*ApplicationHealth, len(apps))
	for i := range apps {
		byID[apps[i].ID] = &apps[i]
	}
	for _, k := range due {
		app := byID[k.ApplicationID]
		if app == nil { // dismessa: la chiave può scadere in silenzio
			continue
		}
		event := "pipeline_key_soon"
		if k.Ended {
			event = "pipeline_key_ended"
		}
		if err := s.tellLead(ctx, tx, app, k.CreatedBy, keyNotice{Event: event, Until: k.ExpiresAt.Time.Format(dayLayout)}); err != nil {
			return err
		}
	}
	return nil
}

// tellLead avvisa chi risponde dell'applicazione; se il team non ha un referente avvisa fallback, o tutto il team.
func (s *Service) tellLead(ctx context.Context, tx pgx.Tx, a *ApplicationHealth, fallback string, payload any) error {
	who := []string{a.leadID}
	if a.leadID == "" {
		who = nil
		if fallback != "" {
			who = []string{fallback}
		} else if a.teamID != "" {
			var err error
			if who, err = connectsql.New(tx).TeamPeople(ctx, a.teamID); err != nil {
				return err
			}
		}
	}
	return s.NotifyVuln(ctx, tx, a.ID, "", who, nil, payload)
}
