package remedy

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
)

// aheadVersionsOf sono le versioni analizzate più avanti di quella in produzione, dalla più vicina a uscire:
// attesa, approvata, candidata, pubblicata, già in un altro ambiente. Senza produzione non c'è «più avanti».
func aheadVersionsOf(b *devboard.BoardService) []string {
	p := b.Prod()
	if p == nil {
		// Niente in produzione: il riferimento è la versione pubblicata; più avanti ci sono solo le candidate.
		out := []string{}
		for _, v := range b.Candidates {
			if b.Scan(v.Version) != nil {
				out = append(out, v.Version)
			}
		}
		return out
	}
	out := []string{}
	add := func(v string) {
		if v != "" && !strings.EqualFold(v, p.Version) && b.Scan(v) != nil && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, v) }) {
			out = append(out, v)
		}
	}
	for _, w := range b.Waiting {
		if w.Production {
			add(w.Version)
		}
	}
	for _, v := range b.Candidates {
		add(v.Version)
	}
	for _, v := range b.Releases {
		if v.At.After(p.Since) {
			add(v.Version)
		}
	}
	for i := len(b.Running) - 1; i >= 0; i-- {
		if r := b.Running[i]; !r.Production && r.Since.After(p.Since) {
			add(r.Version)
		}
	}
	// Anche un'altra produzione già aggiornata: la correzione c'è, manca l'installazione qui.
	for _, r := range b.Running {
		if r.Production && r.Since.After(p.Since) {
			add(r.Version)
		}
	}
	return out
}

type versionCoverage struct {
	findings map[string]bool
	scanners map[string]bool
}

// versionSets controlla sia la presenza della CVE sia la copertura della
// fonte originaria. Un report vuoto di un altro scanner non basta.
func versionSets(ctx context.Context, tx pgx.Tx, svcs, vers []string) (map[string]versionCoverage, error) {
	rows, err := remedysql.New(tx).VersionCoverage(ctx, remedysql.VersionCoverageParams{ServiceIds: svcs, Versions: vers})
	if err != nil {
		return nil, err
	}
	out := make(map[string]versionCoverage, len(rows))
	for _, r := range rows {
		info := versionCoverage{findings: map[string]bool{}, scanners: map[string]bool{}}
		for _, k := range r.Findings {
			info.findings[k] = true
		}
		for _, scanner := range r.Scanners {
			info.scanners[scanner] = true
		}
		out[r.Key] = info
	}
	return out, nil
}

// InterventionFilter restringe il pannello per applicazione, origine e gravità.
// Le due viste usano la stessa regola. Solo una scansione della fonte
// originale può confermare la correzione in una versione successiva.
func fixedVersionLookup(ctx context.Context, tx pgx.Tx, by map[string]*devboard.BoardService) (func(vulns.RemedyRow) string, error) {
	// Le versioni più avanti, per sapere che cosa è già corretto.
	ahead := map[string][]string{}
	var svcs, vers []string
	for id, b := range by {
		if b.Origin == "third_party" {
			continue
		}
		ahead[id] = aheadVersionsOf(b)
		for _, v := range ahead[id] {
			svcs, vers = append(svcs, id), append(vers, strings.ToLower(v))
		}
	}
	sets, err := versionSets(ctx, tx, svcs, vers)
	if err != nil {
		return nil, err
	}
	return func(r vulns.RemedyRow) string {
		for _, v := range ahead[r.ServiceID] {
			if set, ok := sets[r.ServiceID+"|"+strings.ToLower(v)]; ok && set.scanners[r.Source] && !set.findings[r.CVE+"|"+strings.ToLower(r.Pkg)] {
				return v
			}
		}
		return ""
	}, nil
}
