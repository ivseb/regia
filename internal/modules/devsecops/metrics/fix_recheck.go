package metrics

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/metricssql"
)

func joinFew(xs []string) string {
	if len(xs) > 8 {
		return strings.Join(xs[:8], ", ") + fmt.Sprintf(" e altre %d", len(xs)-8)
	}
	return strings.Join(xs, ", ")
}

// sbomMoves: le librerie con una versione diversa (o aggiunte, o tolte) tra gli SBOM delle due
// versioni del servizio. nil se manca uno dei due SBOM.
func sbomMoves(ctx context.Context, tx pgx.Tx, svcID, base, version string) ([]string, error) {
	q := metricssql.New(tx)
	load := func(v string) (map[string]string, error) {
		sid, err := q.FixSbomLatest(ctx, metricssql.FixSbomLatestParams{ServiceID: svcID, Version: v})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		rows, err := q.FixSbomComponents(ctx, sid)
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, r := range rows {
			k := strings.ToLower(r.Name)
			if out[k] == "" || r.Version > out[k] {
				out[k] = r.Version
			}
		}
		return out, nil
	}
	a, err := load(base)
	if err != nil || a == nil {
		return nil, err
	}
	b, err := load(version)
	if err != nil || b == nil {
		return nil, err
	}
	moved := []string{}
	for k, v := range b {
		if a[k] != v {
			moved = append(moved, k)
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			moved = append(moved, k)
		}
	}
	sort.Strings(moved)
	return moved, nil
}

// RecheckFixes rivaluta i tentativi di un servizio quando arriva una scansione o uno SBOM.
func (s *Service) RecheckFixes(ctx context.Context, tx pgx.Tx, serviceID, version string) error {
	ids, err := metricssql.New(tx).FixAttemptsToRecheck(ctx, metricssql.FixAttemptsToRecheckParams{ServiceID: serviceID, Version: version})
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.evaluateFix(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}
