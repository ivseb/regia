package devsecops

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// OpenVulnStats è ciò che serve agli indicatori sulle vulnerabilità aperte: quante sono, e da quanti giorni
// (media e massimo) sono state viste la prima volta.
type OpenVulnStats struct {
	Count   int
	AvgDays *float64
	MaxDays *float64
}

// OpenVulnerabilityStats conta le vulnerabilità ancora da correggere delle gravità date (vuoto = tutte), con le
// stesse regole del cruscotto: stadi aperti, senza eccezioni, falsi positivi e servizi archiviati.
func OpenVulnerabilityStats(ctx context.Context, tx pgx.Tx, severities []string, now time.Time) (OpenVulnStats, error) {
	return openVulnStats(ctx, tx, VulnFilter{Severity: strings.Join(severities, ",")}, now)
}

// OpenVulnerabilityStatsOf è come OpenVulnerabilityStats, limitato alle applicazioni date (id degli elementi):
// lo usa il semaforo di qualità dei progetti, così progetto e indicatori contano allo stesso modo.
func OpenVulnerabilityStatsOf(ctx context.Context, tx pgx.Tx, severities, apps []string, now time.Time) (OpenVulnStats, error) {
	if apps == nil {
		apps = []string{}
	}
	return openVulnStats(ctx, tx, VulnFilter{Severity: strings.Join(severities, ","), Scoped: true, Apps: apps}, now)
}

func openVulnStats(ctx context.Context, tx pgx.Tx, fl VulnFilter, now time.Time) (OpenVulnStats, error) {
	where, args := fl.where(2, "", true, now, 0)
	var out OpenVulnStats
	// SQL testuale: filtro e condizione di «da correggere» sono costruiti da VulnFilter, come nel cruscotto.
	err := tx.QueryRow(ctx, `select count(*)::int,
			avg(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400)::float8,
			max(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400)::float8
		`+vulnFrom+` where `+where+` and `+fl.openCond(), append([]any{now}, args...)...).Scan(&out.Count, &out.AvgDays, &out.MaxDays)
	return out, err
}
