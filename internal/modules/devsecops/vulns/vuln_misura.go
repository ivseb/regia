package vulns

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/vulnsql"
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

// OpenVulnerabilitiesOf conta le vulnerabilità ancora da correggere di ogni applicazione dell'elenco (id degli
// elementi), per gravità, con le regole di OpenVulnerabilityStats: lo usa il semaforo di qualità dei progetti, così
// progetto e indicatori contano allo stesso modo.
func OpenVulnerabilitiesOf(ctx context.Context, tx pgx.Tx, severities, apps []string) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}
	if len(apps) == 0 {
		return out, nil
	}
	rows, err := vulnsql.New(tx).OpenByApplication(ctx, vulnsql.OpenByApplicationParams{Apps: apps, Severities: severities})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if out[r.ApplicationID] == nil {
			out[r.ApplicationID] = map[string]int{}
		}
		out[r.ApplicationID][r.Severity] = int(r.Open)
	}
	return out, nil
}

func openVulnStats(ctx context.Context, tx pgx.Tx, fl VulnFilter, now time.Time) (OpenVulnStats, error) {
	where, args := fl.Where(2, "", true, now, 0)
	var out OpenVulnStats
	// SQL testuale: filtro e condizione di «da correggere» sono costruiti da VulnFilter, come nel cruscotto.
	err := tx.QueryRow(ctx, `select count(*)::int,
			avg(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400)::float8,
			max(extract(epoch from ($1::timestamptz - f.first_seen)) / 86400)::float8
		`+VulnFrom+` where `+where+` and `+fl.OpenCond(), append([]any{now}, args...)...).Scan(&out.Count, &out.AvgDays, &out.MaxDays)
	return out, err
}
