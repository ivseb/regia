package release

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/sqlval"
)

// buildGroups compone i rilasci dalla fotografia.
func buildGroups(board []*devboard.BoardService, changes map[string]*relChange, tests map[string]bool, plans *relPlans, now time.Time) []RelGroup {
	parts, order := collectParts(board, changes, plans, now)
	order = addPlannedAssetGroups(parts, order, changes, plans)
	// I componenti dello stesso change già usciti da più di due settimane completano il rilascio.
	for _, b := range board {
		for _, v := range b.Releases {
			ps, ok := parts[v.ChangeID]
			if v.ChangeID == "" || !ok || slices.ContainsFunc(ps, func(p relPart) bool { return p.b == b }) {
				continue
			}
			parts[v.ChangeID] = append(ps, relPart{b, v})
		}
	}
	out := []RelGroup{}
	for _, key := range order {
		out = append(out, groupOf(key, parts[key], changes, tests, plans))
	}
	// Prima ciò che non è concluso, poi dal più recente.
	slices.SortStableFunc(out, func(a, c RelGroup) int {
		if a.Done != c.Done {
			if a.Done {
				return 1
			}
			return -1
		}
		return c.At.Compare(a.At)
	})
	return out
}

// collectParts raggruppa le versioni in arrivo per rilascio: per change, o per servizio e versione quando il
// change è proprio di quella versione. L'ordine delle chiavi è quello di scoperta.
func collectParts(board []*devboard.BoardService, changes map[string]*relChange, plans *relPlans, now time.Time) (map[string][]relPart, []string) {
	parts := map[string][]relPart{}
	var order []string
	for _, b := range board {
		if b.Origin == "third_party" {
			continue
		}
		for _, v := range comingVersions(b, now) {
			if v.ChangeID == "" {
				v.ChangeID = plans.changeOf(b, v.Version)
			}
			key := b.ID + "|" + strings.ToLower(v.Version)
			if c := changes[v.ChangeID]; c != nil && !c.own {
				key = c.id
			}
			if _, ok := parts[key]; !ok {
				order = append(order, key)
			}
			parts[key] = append(parts[key], relPart{b, v})
		}
	}
	return parts, order
}

// addPlannedAssetGroups aggiunge i rilasci di asset pianificati: sono in vista da quando sono pianificati,
// anche se non è ancora arrivato niente.
func addPlannedAssetGroups(parts map[string][]relPart, order []string, changes map[string]*relChange, plans *relPlans) []string {
	for _, a := range plans.assets {
		_, ok := parts[a.change]
		if !ok && changes[a.change] != nil && slices.ContainsFunc(plans.open, func(p plan.PlanView) bool { return p.Status == "planned" && p.Asset != nil && p.Asset.ID == a.ID }) {
			parts[a.change] = nil
			order = append(order, a.change)
		}
	}
	return order
}

func groupOf(key string, ps []relPart, changes map[string]*relChange, tests map[string]bool, plans *relPlans) RelGroup {
	g := RelGroup{Key: key, Components: []RelComponent{}, Missing: []RelMissing{}, Assets: []*RelAsset{}, Expected: []RelExpected{}, Certified: []CertedItem{}, CertStale: []string{}}
	ch := changes[key]
	if ch == nil {
		ch = changes[ps[0].v.ChangeID]
	}
	planned := map[string]string{}
	if ch != nil && !ch.own {
		exp, other := plans.expected(ch.id, ps)
		g.Expected, planned = append(g.Expected, exp...), other
		for _, a := range plans.assets {
			if a.change == ch.id {
				g.Assets = append(g.Assets, a)
				if a.createdAt.After(g.At) && len(ps) == 0 {
					g.At = a.createdAt.UTC()
				}
				if a.PlannedFor != nil && (g.PlannedFor == nil || a.PlannedFor.After(*g.PlannedFor)) {
					g.PlannedFor = a.PlannedFor
				}
			}
		}
	}
	if ch != nil {
		g.ChangeID, g.Request, g.CertifiedAt, g.CertifiedBy, g.CertPath = ch.id, ch.request, ch.certified, ch.certifiedBy, certPath(ch.number)
		if !ch.own {
			g.Change, g.Provisional, g.Title = ch.number, ch.provisional, ch.title
		}
		g.Certified = append([]CertedItem{}, ch.certItems...)
	}
	switch {
	case g.Title != "":
	case len(g.Assets) > 0:
		names := make([]string, len(g.Assets))
		for i, a := range g.Assets {
			names[i] = a.Title
		}
		g.Title = strings.Join(slices.Compact(names), ", ")
	default:
		g.Title = ps[0].b.Name + " " + ps[0].v.Version
		if len(ps) > 1 && g.Change != "" {
			g.Title = g.Change
		}
	}
	before, after, complete := 0, 0, true
	var prepared, approved, installedAt *time.Time
	approvals, installs, targets, publishedOnly := 0, 0, 0, true
	miss := map[string][]string{}
	var notes []string
	last := func(dst **time.Time, t *time.Time) {
		if t != nil && (*dst == nil || t.After(**dst)) {
			x := t.UTC()
			*dst = &x
		}
	}
	for _, p := range ps {
		c := ComponentOf(p.b, p.v, tests[key+"|"+sqlval.Deref(p.b.AppID)+"|"+p.v.Version])
		c.Planned = planned[c.ServiceID]
		g.Components = append(g.Components, c)
		if c.After == nil || c.Before == nil {
			complete = false
		} else {
			before, after = before+*c.Before, after+*c.After
		}
		at := p.v.At
		last(&prepared, &at)
		last(&approved, p.v.ApprovedAt)
		last(&installedAt, p.v.Arrived)
		if at.After(g.At) {
			g.At = at.UTC()
		}
		if p.v.PlannedFor != nil && (g.PlannedFor == nil || p.v.PlannedFor.After(*g.PlannedFor)) {
			g.PlannedFor = p.v.PlannedFor
		}
		if p.v.ApprovedAt != nil || p.v.ApprovedBy != "" || p.v.State == "approved" || len(c.Installed) > 0 {
			approvals++
		}
		if p.v.State != "published" {
			publishedOnly = false
		}
		prodEnvs := 0
		for _, r := range p.b.Running {
			if r.Production {
				prodEnvs++
			}
		}
		for _, w := range p.b.Waiting {
			if w.Production && !slices.ContainsFunc(p.b.Running, func(r devboard.BoardRun) bool { return r.EnvID == w.EnvID }) {
				prodEnvs++
			}
			if w.Production && strings.EqualFold(w.Version, p.v.Version) && w.Note != "" {
				notes = append(notes, w.Note)
			}
		}
		targets += max(1, prodEnvs)
		installs += len(c.Installed)
		for _, pr := range c.Proofs {
			if !pr.OK {
				miss[pr.Key] = append(miss[pr.Key], c.Service)
			}
		}
		// Ciò che gira in produzione viene da un ramo mai tornato nel principale: questa versione non ce l'ha.
		if len(c.Installed) == 0 {
			for _, r := range p.b.Running {
				if r.Production {
					if x := p.b.Unmerged(r.Commit); x != nil {
						miss["hotfix"] = append(miss["hotfix"], c.Service)
						break
					}
				}
			}
		}
		for _, e := range c.Waiting {
			if !slices.Contains(miss["install"], e) {
				miss["install"] = append(miss["install"], e)
			}
		}
	}
	// La certificazione vale per le versioni che ha fotografato: un componente arrivato o cambiato dopo non è coperto.
	if ch != nil && ch.certified != nil && ch.certSnapshot && (len(ch.certItems) > 0 || len(ch.certPlanned) > 0) {
		for _, c := range g.Components {
			covered := slices.ContainsFunc(ch.certItems, func(i CertedItem) bool {
				return strings.EqualFold(i.Service, c.Service) && strings.EqualFold(i.Version, c.To)
			}) || slices.ContainsFunc(ch.certPlanned, func(v string) bool { return strings.EqualFold(v, c.To) })
			if !covered {
				g.CertStale = append(g.CertStale, c.Service+" "+c.To)
			}
		}
	}
	// Chi non è ancora installato in produzione: il nome serve a dire «manca l'installazione di …».
	var pending []string
	for _, c := range g.Components {
		if len(c.Installed) == 0 && len(c.Replaced) == 0 {
			pending = append(pending, c.Service)
		}
	}
	total := len(ps)
	for _, e := range g.Expected {
		total, targets = total+1, targets+1
		if e.Installed {
			approvals, installs = approvals+1, installs+1
		} else if !e.Arrived {
			miss["expected"] = append(miss["expected"], e.Name)
		}
	}
	arrived := total - len(miss["expected"])
	if complete && len(ps) > 0 {
		g.Before, g.After = &before, &after
	}
	frac := func(n, of int) float64 {
		if of == 0 {
			return 0
		}
		return min(1, float64(n)/float64(of))
	}
	g.Phases = []RelPhase{{Key: "prepared", Done: frac(arrived, total), At: prepared}, {Key: "approved", Done: frac(approvals, total), At: approved},
		{Key: "installed", Done: frac(installs, targets), At: installedAt}}
	g.Done = installs >= targets
	// Una versione pubblicata senza change e senza approvazione non aspetta una firma: la fase non c'è.
	needsApproval := g.Change != "" || !publishedOnly || approvals > 0
	if !needsApproval {
		g.Phases = slices.Delete(g.Phases, 1, 2)
	}
	add := func(code string) {
		if n := miss[code]; len(n) > 0 {
			slices.Sort(n)
			g.Missing = append(g.Missing, RelMissing{Code: code, Names: slices.Compact(n)})
		}
	}
	if g.Done {
		return g
	}
	add("expected")
	add("hotfix")
	if g.Provisional {
		g.Missing = append(g.Missing, RelMissing{Code: "provisional", Names: []string{g.Change}})
	}
	for _, k := range []string{"scan", "tests", "quality", "review"} {
		add(k)
	}
	switch {
	case needsApproval && approvals < total:
		g.Missing = append(g.Missing, RelMissing{Code: "approval", Names: []string{}})
	default:
		slices.Sort(pending)
		g.Missing = append(g.Missing, RelMissing{Code: "install", Names: append([]string{}, slices.Compact(pending)...)})
	}
	for _, n := range notes {
		g.Missing = append(g.Missing, RelMissing{Code: "note", Names: []string{}, Text: n})
	}
	return g
}

// relData legge i change e le prove che servono ai rilasci della fotografia.
func (s *Service) RelGroups(ctx context.Context, tx pgx.Tx, board []*devboard.BoardService) ([]RelGroup, error) {
	ids := []string{}
	for _, b := range board {
		for _, v := range slices.Concat(b.Candidates, b.Releases) {
			if v.ChangeID != "" && !slices.Contains(ids, v.ChangeID) {
				ids = append(ids, v.ChangeID)
			}
		}
		for _, w := range b.Waiting {
			if w.ChangeID != "" && !slices.Contains(ids, w.ChangeID) {
				ids = append(ids, w.ChangeID)
			}
		}
	}
	plans, err := s.loadRelPlans(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, p := range plans.open {
		if p.ChangeID != nil && !slices.Contains(ids, *p.ChangeID) {
			ids = append(ids, *p.ChangeID)
		}
	}
	changes, err := loadRelChanges(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	// Solo i risultati completi e positivi della stessa versione sostengono
	// il riepilogo. La politica del gate resta indipendente da questa vista.
	tested, err := releasesql.New(tx).RelTestedVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	tests := map[string]bool{}
	for _, t := range tested {
		tests[t.ChangeID+"|"+t.ApplicationID+"|"+t.Release] = true
	}
	return buildGroups(board, changes, tests, plans, s.NowUTC()), nil
}
