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
	fl := VulnFilter{Severity: strings.Join(severities, ",")}
	where, args := fl.where(2, "", true, now, 0)
	var out OpenVulnStats
	err := tx.QueryRow(ctx, `select count(*)::int,
			avg(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400)::float8,
			max(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400)::float8
		`+vulnFrom+` where `+where+` and `+fl.openCond(), append([]any{now}, args...)...).Scan(&out.Count, &out.AvgDays, &out.MaxDays)
	return out, err
}
