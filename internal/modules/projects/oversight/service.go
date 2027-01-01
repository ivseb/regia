package oversight

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/numbers"
	"regia/internal/platform/calendar"
	"regia/internal/platform/rbac"
)

// maxProjects è il tetto dei progetti aperti che la pagina esamina insieme.
const maxProjects = 1000

// Service raccoglie le operazioni del governo dei progetti.
type Service struct {
	*core.Service
	numbers *numbers.Service
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, numbersSvc *numbers.Service) *Service {
	return &Service{Service: coreSvc, numbers: numbersSvc}
}

// Allowed dice se la persona vede il governo dei progetti: chi pianifica tutti i progetti (il PMO, il governo del
// portafoglio) e chi verifica leggendo il registro.
func Allowed(actor engine.Actor) bool {
	return actor.HasSomewhere(rbac.ProjectsPlan) || actor.HasSomewhere(rbac.AuditRead)
}

// mayAct: sollecitare e segnare le riletture spetta a chi governa, non a chi verifica.
func mayAct(actor engine.Actor) bool { return actor.HasSomewhere(rbac.ProjectsPlan) }

// mayMark: la fotografia vale per tutti, quindi la prende chi governa tutta l'organizzazione e non una sua parte.
func mayMark(actor engine.Actor) bool { return actor.Has(rbac.ProjectsPlan) }

// clock conta i giorni lavorativi dell'organizzazione rispetto a oggi.
type clock struct {
	cal   *calendar.Calendar
	today time.Time
}

func newClock(ctx context.Context, tx pgx.Tx, now time.Time) clock {
	c := clock{cal: calendar.Default, today: calendar.Day(now)}
	if set, err := calendar.Load(ctx, tx); err == nil {
		c.cal = set.Default()
	}
	return c
}

// between conta i giorni lavorativi dopo from fino a to compreso.
func (c clock) between(from, to time.Time) int {
	return c.cal.Late(calendar.Day(from), calendar.Day(to))
}

// since conta i giorni lavorativi passati da un giorno.
func (c clock) since(from time.Time) int { return c.between(from, c.today) }

// term è un'attesa con il suo termine: giorni passati, limite e giorni oltre il limite. Senza termine limit è 0.
type term struct{ days, limit, late int }

// termOf misura un'attesa cominciata a start che scade a due. Se la scadenza è slittata (chiarimenti) i giorni passati si
// contano dal limite: il tempo in cui l'orologio era fermo non si vede.
func (c clock) termOf(start time.Time, due *time.Time, limit int) term {
	if due == nil {
		return term{days: c.since(start)}
	}
	if limit <= 0 {
		limit = c.between(start, *due)
	}
	if late := c.since(*due); late > 0 {
		return term{days: limit + late, limit: limit, late: late}
	}
	return term{days: max(0, limit-c.between(c.today, *due)), limit: limit}
}
