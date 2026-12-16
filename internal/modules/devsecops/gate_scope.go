package devsecops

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
)

// Un via libera eccezionale copre soltanto i motivi che sono stati esaminati.
// Gli ID casuali dell'editor non cambiano la semantica della singola regola.
func (g *gateCtx) seal(ctx context.Context, tx pgx.Tx, out *GateOutcome) error {
	ca, err := ChangeAuthorization(ctx, tx, g.in.Change)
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
	data, err := json.Marshal([]any{g.appID, services, g.env, g.reqID, normChange(g.in.Change), ca, g.in.Version, g.in.Commit, g.in.Digest, denied, g.evidence})
	if err != nil {
		return err
	}
	h := sha256.Sum256(data)
	g.overrideScope = hex.EncodeToString(h[:])
	return nil
}

// La scansione di una fonte non aggiorna la data delle altre. La provenienza
// e l'impronta sono valutate insieme per ciascuna versione candidata.
func (g *gateCtx) reportIssues(ctx context.Context, tx pgx.Tx, p vulnParams, versions []string) (map[string][]string, error) {
	problems := map[string][]string{}
	seen := map[string][]string{}
	rows, err := tx.Query(ctx, `select distinct on(r.service_id,r.scanner) r.service_id::text,r.scanner,r.scanned_at,r.digest,r.id::text
 from unnest($1::uuid[],$2::text[]) v(sid,ver) join vuln_reports r on r.service_id=v.sid and lower(r.version)=lower(v.ver)
 order by r.service_id,r.scanner,r.scanned_at desc,r.received_at desc,r.id desc`, g.svcIDs, versions)
	if err != nil {
		return nil, err
	}
	var id, source, digest, ref string
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&id, &source, &at, &digest, &ref}, func() error {
		seen[id] = append(seen[id], strings.ToLower(source))
		g.evidence = append(g.evidence, ref)
		if at.After(g.now.Add(time.Minute)) {
			problems[id] = append(problems[id], source+" · data futura")
		} else if p.MaxAgeDays > 0 && at.Before(g.now.Add(-time.Duration(p.MaxAgeDays)*24*time.Hour)) {
			problems[id] = append(problems[id], fmt.Sprintf("%s · analisi oltre il limite di %d ore", source, p.MaxAgeDays*24))
		}
		if (p.RequireDigest || g.in.Digest != "" && digest != "") && !strings.EqualFold(digest, g.in.Digest) {
			problems[id] = append(problems[id], source+" · impronta mancante o diversa")
		}
		return nil
	})
	if err != nil {
		return nil, err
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
