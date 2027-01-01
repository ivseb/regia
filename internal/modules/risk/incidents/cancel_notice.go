package incidents

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/i18n"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"incident.cancel_open.name": {It: "Notifiche alle autorità", En: "Notifications to the authorities"},
		"incident.cancel_open": {
			OneIt: "Una notifica alle autorità resta aperta: {list}. Annullare l'incidente non la chiude: va inviata o dichiarata non dovuta.",
			It:    "{count} notifiche alle autorità restano aperte: {list}. Annullare l'incidente non le chiude: vanno inviate o dichiarate non dovute.",
			OneEn: "One notification to the authorities stays open: {list}. Cancelling the incident does not close it: send it or declare it not due.",
			En:    "{count} notifications to the authorities stay open: {list}. Cancelling the incident does not close them: send them or declare them not due.",
		},
		"incident.cancel_open.due": {It: "{name} (entro il {due})", En: "{name} (due {due})"},
	})
}

// CancelNotice elenca le notifiche alle autorità ancora aperte quando si annulla l'incidente: la chiusura le controlla, l'annullamento no.
func (s *Service) CancelNotice(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if el.TypeKey != core.IncidentType || step.To.Category != "cancelled" {
		return nil, nil
	}
	rows, err := incidentsql.New(tx).NotificationsOfIncident(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	var open []string
	for _, n := range rows {
		if n.Status != "pending" && n.Status != "draft" {
			continue
		}
		scheme, _, _ := strings.Cut(n.SchemeName, " · ")
		name := strings.Trim(scheme+" · "+n.StageName, " ·")
		if n.DueAt != nil {
			name = i18n.T(lang, "incident.cancel_open.due", i18n.P{"name": name, "due": n.DueAt.Format("02/01/2006")})
		}
		open = append(open, name)
	}
	if len(open) == 0 {
		return nil, nil
	}
	return []engine.TransitionWarning{{Key: "open_notifications", Name: i18n.T(lang, "incident.cancel_open.name"),
		Message: i18n.T(lang, "incident.cancel_open", i18n.P{"count": len(open), "list": strings.Join(open, ", ")})}}, nil
}
