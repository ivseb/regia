package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
)

// Un via libera eccezionale copre soltanto i motivi che sono stati esaminati.
// Gli ID casuali dell'editor non cambiano la semantica della singola regola.
func (g *GateCtx) seal(ctx context.Context, tx pgx.Tx, out *GateOutcome) error {
	ca, err := plan.ChangeAuthorization(ctx, tx, g.in.Change)
	if err != nil {
		return err
	}
	var denied []string
	for _, reason := range out.Reasons {
		if reason.Status != "fail" {
			continue
		}
		for _, rule := range g.policy.Rules {
			if rule.ID == reason.Rule {
				rule.ID = ""
				b, _ := json.Marshal(rule)
				denied = append(denied, string(b)+"|"+reason.Message)
				break
			}
		}
	}
	slices.Sort(denied)
	services := slices.Clone(g.svcIDs)
	slices.Sort(services)
	slices.Sort(g.evidence)
	data, err := json.Marshal([]any{g.AppID, services, g.env, g.reqID, plan.NormChange(g.in.Change), ca, g.in.Version, g.in.Commit, g.in.Digest, denied, g.evidence})
	if err != nil {
		return err
	}
	h := sha256.Sum256(data)
	g.overrideScope = hex.EncodeToString(h[:])
	return nil
}

// La scansione di una fonte non aggiorna la data delle altre. La provenienza
// e l'impronta sono valutate insieme per ciascuna versione candidata.
func (g *GateCtx) reportIssues(ctx context.Context, tx pgx.Tx, p vulnParams, versions []string) (map[string][]string, error) {
	problems := map[string][]string{}
	seen := map[string][]string{}
	rows, err := gatesql.New(tx).LatestReportsByService(ctx, gatesql.LatestReportsByServiceParams{ServiceIds: g.svcIDs, Versions: versions})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		id, source, at, digest := r.ServiceID, r.Scanner, r.ScannedAt, r.Digest
		seen[id] = append(seen[id], strings.ToLower(source))
		g.evidence = append(g.evidence, r.ID)
		if at.After(g.now.Add(time.Minute)) {
			problems[id] = append(problems[id], source+" · data futura")
		} else if p.MaxAgeDays > 0 && at.Before(g.now.Add(-time.Duration(p.MaxAgeDays)*24*time.Hour)) {
			problems[id] = append(problems[id], fmt.Sprintf("%s · analisi oltre il limite di %d ore", source, p.MaxAgeDays*24))
		}
		if (p.RequireDigest || g.in.Digest != "" && digest != "") && !strings.EqualFold(digest, g.in.Digest) {
			problems[id] = append(problems[id], source+" · impronta mancante o diversa")
		}
	}
	for _, id := range g.svcIDs {
		for _, src := range p.Sources {
			if !slices.Contains(seen[id], src) {
				problems[id] = append(problems[id], src+" · fonte mancante")
			}
		}
	}
	return problems, nil
}
