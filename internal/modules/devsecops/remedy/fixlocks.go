package remedy

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
)

// FixLocksView sono i blocchi con la regola pronta per Renovate.
type FixLocksView struct {
	Locks    []devboard.FixLock `json:"locks"`
	Renovate FixLocksRenovate   `json:"renovate"`
}

// FixLocksRenovate usa le chiavi del file di configurazione di Renovate.
type FixLocksRenovate struct {
	PackageRules []FixLockRule `json:"packageRules"`
}

// FixLockRule è la regola di Renovate che tiene fermi i pacchetti di una correzione in corso, nella
// forma delle sue packageRules: va copiata così com'è nella configurazione del repository.
type FixLockRule struct {
	Description       string   `json:"description"`
	Enabled           bool     `json:"enabled"`
	MatchPackageNames []string `json:"matchPackageNames"`
}

// FixLocks elenca i pacchetti delle correzioni in corso (proposte, pronte, unite ma non ancora
// rilasciate) di un repository o di un servizio, e la regola pronta per Renovate.
func (s *Service) FixLocks(ctx context.Context, tx pgx.Tx, actor engine.Actor, repository, service string) (FixLocksView, error) {
	if !actor.Has(core.PermRead) && !actor.Has("devsecops.write") {
		return FixLocksView{}, engine.ErrForbidden
	}
	repository, service = strings.TrimSpace(repository), strings.TrimSpace(service)
	if repository == "" && service == "" {
		return FixLocksView{}, engine.Required("repository", "indica il repository (o il servizio)")
	}
	rows, err := remedysql.New(tx).FixLocks(ctx, remedysql.FixLocksParams{Repository: repository, Service: service})
	if err != nil {
		return FixLocksView{}, err
	}
	locks := make([]devboard.FixLock, 0, len(rows))
	names := []string{}
	for _, r := range rows {
		locks = append(locks, devboard.FixLock{Package: r.Package, Service: r.Service, Fix: r.Fix, Status: r.Status, URL: r.Url})
		if !slices.Contains(names, r.Package) {
			names = append(names, r.Package)
		}
	}
	rules := []FixLockRule{}
	if len(names) > 0 {
		rules = append(rules, FixLockRule{MatchPackageNames: names, Enabled: false,
			Description: "Correzione delle vulnerabilità in corso in Regia: non aggiornare questi pacchetti finché non è rilasciata."})
	}
	return FixLocksView{Locks: locks, Renovate: FixLocksRenovate{PackageRules: rules}}, nil
}

// OverrideDebt è un override entrato nel ramo principale e non ancora tolto dai file.
type OverrideDebt struct {
	Service   string    `json:"service"`
	ServiceID string    `json:"service_id"`
	AppKey    *string   `json:"application_key"`
	App       *string   `json:"application"`
	Package   string    `json:"package"`
	Fix       *string   `json:"fix"`
	OpenedAt  time.Time `json:"opened_at"`
	Days      int       `json:"days"`
}

// OverrideDebts elenca gli override ancora aperti, i più vecchi prima.
func (s *Service) OverrideDebts(ctx context.Context, tx pgx.Tx, actor engine.Actor, page *core.HistoryPage) ([]OverrideDebt, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	search, limit, offset, now := "", int64(math.MaxInt64), int64(0), s.NowUTC()
	q := remedysql.New(tx)
	if page != nil {
		search = page.Search
		total, err := q.CountOverrideDebts(ctx, remedysql.CountOverrideDebtsParams{Search: search, Now: now})
		if err != nil {
			return nil, err
		}
		page.Total = int(total)
		// window porta limite e posizione della pagina entro i valori ammessi.
		page.Window("")
		limit, offset = int64(page.Limit), int64(page.Offset)
	}
	rows, err := q.OverrideDebts(ctx, remedysql.OverrideDebtsParams{Search: search, Now: now, RowLimit: limit, RowOffset: offset})
	if err != nil {
		return nil, err
	}
	out := make([]OverrideDebt, 0, len(rows))
	for _, r := range rows {
		out = append(out, OverrideDebt{Service: r.Name, ServiceID: r.ServiceID, AppKey: r.ApplicationRef, App: r.ApplicationTitle, Package: r.Package, Fix: r.Fix,
			OpenedAt: r.OpenedAt, Days: int(r.Days)})
	}
	return out, nil
}
