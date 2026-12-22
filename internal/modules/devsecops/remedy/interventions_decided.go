package remedy

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// decidedInterventions: le decisioni in vigore (non ci riguarda, eccezione), una riga per decisione e servizio.
func (s *Service) decidedInterventions(ctx context.Context, tx pgx.Tx, actor engine.Actor, vf vulns.VulnFilter, by map[string]*devboard.BoardService,
	base func(*devboard.BoardService, string, string) Intervention, out *InterventionList) error {
	pos := map[string]int{}
	for _, stage := range []string{"not_affected", "exception"} {
		vf.Category, vf.Stage = "all", stage
		items, err := s.allVulns(ctx, tx, actor, vf)
		if err != nil {
			return err
		}
		for _, v := range items {
			b := by[sqlval.Deref(v.ServiceID)]
			if b == nil {
				continue
			}
			code := sqlval.Deref(v.Statement)
			if stage == "exception" {
				code = sqlval.Deref(v.Exception)
			}
			id := b.ID + "|" + stage + "|" + code + "|" + sqlval.Deref(v.Package)
			i, ok := pos[id]
			if !ok {
				it := base(b, InterventionDecided, "decision")
				it.ID, it.Package, it.Title, it.Decision, it.Until = id, sqlval.Deref(v.Package), stage, code, v.ExcUntil
				i = len(out.Items)
				pos[id] = i
				out.Items = append(out.Items, it)
			}
			it := &out.Items[i]
			it.FindingIDs = append(it.FindingIDs, v.ID)
			key := v.CVE
			if v.Category != "vulnerability" {
				key = v.ID
			}
			if it.tally == nil {
				it.tally = vulns.VulnTally{}
			}
			it.tally.Add(key, v.Severity)
			it.Count = len(it.tally)
			it.Critical, it.High = it.tally.Severities()
			if !slices.Contains(it.CVEs, v.CVE) && len(it.CVEs) < 12 {
				it.CVEs = append(it.CVEs, v.CVE)
				it.CVECount++
			}
			if vulns.SevRank[v.Severity] > vulns.SevRank[it.MaxSeverity] {
				it.MaxSeverity = v.Severity
			}
		}
	}
	// La scadenza di un «non ci riguarda» sta nella dichiarazione.
	days, err := remedysql.New(tx).ActiveStatementDays(ctx)
	if err != nil {
		return err
	}
	until := make(map[string]string, len(days))
	for _, r := range days {
		until[r.Code] = r.Day
	}
	for _, i := range pos {
		if d, ok := until[out.Items[i].Decision]; ok && out.Items[i].Until == nil {
			day := d
			out.Items[i].Until = &day
		}
	}
	return nil
}
