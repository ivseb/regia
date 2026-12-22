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
		planned = g.fillExpected(ch, ps, plans)
	}
	if ch != nil {
		g.fillChange(ch)
	}
	g.fillTitle(ps)
	st := &groupTally{complete: true, publishedOnly: true, miss: map[string][]string{}}
	for _, p := range ps {
		st.addPart(&g, p, key, tests, planned)
	}
	g.CertStale = append(g.CertStale, staleCertified(g.Components, ch)...)
	// Chi non è ancora installato in produzione: il nome serve a dire «manca l'installazione di …».
	var pending []string
	for _, c := range g.Components {
		if len(c.Installed) == 0 && len(c.Replaced) == 0 {
			pending = append(pending, c.Service)
		}
	}
	total := st.addExpected(&g, len(ps))
	arrived := total - len(st.miss["expected"])
	if st.complete && len(ps) > 0 {
		g.Before, g.After = &st.before, &st.after
	}
	frac := func(n, of int) float64 {
		if of == 0 {
			return 0
		}
		return min(1, float64(n)/float64(of))
	}
	g.Phases = []RelPhase{{Key: "prepared", Done: frac(arrived, total), At: st.prepared}, {Key: "approved", Done: frac(st.approvals, total), At: st.approved},
		{Key: "installed", Done: frac(st.installs, st.targets), At: st.installedAt}}
	g.Done = st.installs >= st.targets
	// Una versione pubblicata senza change e senza approvazione non aspetta una firma: la fase non c'è.
	needsApproval := g.Change != "" || !st.publishedOnly || st.approvals > 0
	if !needsApproval {
		g.Phases = slices.Delete(g.Phases, 1, 2)
	}
	if g.Done {
		return g
	}
	st.addMissing(&g, needsApproval, total, pending)
	return g
}

// fillExpected riempie i rilasci attesi e gli asset del change, e dice quali piani aspettano altri servizi.
func (g *RelGroup) fillExpected(ch *relChange, ps []relPart, plans *relPlans) map[string]string {
	exp, other := plans.expected(ch.id, ps)
	g.Expected = append(g.Expected, exp...)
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
	return other
}

// fillChange copia nel rilascio ciò che dice il change: richiesta, certificazione e, se non è proprio di
// una sola versione, numero e titolo.
func (g *RelGroup) fillChange(ch *relChange) {
	g.ChangeID, g.Request, g.CertifiedAt, g.CertifiedBy, g.CertPath = ch.id, ch.request, ch.certified, ch.certifiedBy, certPath(ch.number)
	if !ch.own {
		g.Change, g.Provisional, g.Title = ch.number, ch.provisional, ch.title
	}
	g.Certified = append([]CertedItem{}, ch.certItems...)
}

// fillTitle sceglie il titolo quando il change non lo dà: i titoli degli asset, o il servizio con la versione.
func (g *RelGroup) fillTitle(ps []relPart) {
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
}

// staleCertified elenca i componenti non coperti dalla certificazione: vale per le versioni che ha
// fotografato, un componente arrivato o cambiato dopo non è coperto.
func staleCertified(components []RelComponent, ch *relChange) []string {
	var stale []string
	if ch != nil && ch.certified != nil && ch.certSnapshot && (len(ch.certItems) > 0 || len(ch.certPlanned) > 0) {
		for _, c := range components {
			covered := slices.ContainsFunc(ch.certItems, func(i CertedItem) bool {
				return strings.EqualFold(i.Service, c.Service) && strings.EqualFold(i.Version, c.To)
			}) || slices.ContainsFunc(ch.certPlanned, func(v string) bool { return strings.EqualFold(v, c.To) })
			if !covered {
				stale = append(stale, c.Service+" "+c.To)
			}
		}
	}
	return stale
}

// groupTally tiene i conteggi che servono a fasi e mancanze di un rilascio, raccolti componente per componente.
type groupTally struct {
	before, after                int
	complete                     bool
	prepared, approved           *time.Time
	installedAt                  *time.Time
	approvals, installs, targets int
	publishedOnly                bool
	miss                         map[string][]string
	notes                        []string
}

// latest tiene in dst l'istante più recente, in UTC.
func latest(dst **time.Time, t *time.Time) {
	if t != nil && (*dst == nil || t.After(**dst)) {
		x := t.UTC()
		*dst = &x
	}
}

// addPart aggiunge un componente al rilascio e ai conteggi.
func (st *groupTally) addPart(g *RelGroup, p relPart, key string, tests map[string]bool, planned map[string]string) {
	c := ComponentOf(p.b, p.v, tests[key+"|"+sqlval.Deref(p.b.AppID)+"|"+p.v.Version])
	c.Planned = planned[c.ServiceID]
	g.Components = append(g.Components, c)
	if c.After == nil || c.Before == nil {
		st.complete = false
	} else {
		st.before, st.after = st.before+*c.Before, st.after+*c.After
	}
	at := p.v.At
	latest(&st.prepared, &at)
	latest(&st.approved, p.v.ApprovedAt)
	latest(&st.installedAt, p.v.Arrived)
	if at.After(g.At) {
		g.At = at.UTC()
	}
	if p.v.PlannedFor != nil && (g.PlannedFor == nil || p.v.PlannedFor.After(*g.PlannedFor)) {
		g.PlannedFor = p.v.PlannedFor
	}
	if p.v.ApprovedAt != nil || p.v.ApprovedBy != "" || p.v.State == "approved" || len(c.Installed) > 0 {
		st.approvals++
	}
	if p.v.State != "published" {
		st.publishedOnly = false
	}
	st.countTargets(p)
	st.installs += len(c.Installed)
	st.addProofGaps(p, c)
}

// countTargets conta gli ambienti di produzione da installare per il componente e ne raccoglie le note.
func (st *groupTally) countTargets(p relPart) {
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
			st.notes = append(st.notes, w.Note)
		}
	}
	st.targets += max(1, prodEnvs)
}

// addProofGaps annota che cosa manca al componente: prove non superate, hotfix assente, installazioni in attesa.
func (st *groupTally) addProofGaps(p relPart, c RelComponent) {
	for _, pr := range c.Proofs {
		if !pr.OK {
			st.miss[pr.Key] = append(st.miss[pr.Key], c.Service)
		}
	}
	// Ciò che gira in produzione viene da un ramo mai tornato nel principale: questa versione non ce l'ha.
	if len(c.Installed) == 0 {
		for _, r := range p.b.Running {
			if r.Production {
				if x := p.b.Unmerged(r.Commit); x != nil {
					st.miss["hotfix"] = append(st.miss["hotfix"], c.Service)
					break
				}
			}
		}
	}
	for _, e := range c.Waiting {
		if !slices.Contains(st.miss["install"], e) {
			st.miss["install"] = append(st.miss["install"], e)
		}
	}
}

// addExpected conta anche i rilasci attesi dagli altri servizi e restituisce il totale delle parti.
func (st *groupTally) addExpected(g *RelGroup, parts int) int {
	total := parts
	for _, e := range g.Expected {
		total, st.targets = total+1, st.targets+1
		if e.Installed {
			st.approvals, st.installs = st.approvals+1, st.installs+1
		} else if !e.Arrived {
			st.miss["expected"] = append(st.miss["expected"], e.Name)
		}
	}
	return total
}

// addMiss aggiunge la mancanza con quel codice, con i nomi in ordine e senza doppioni.
func (st *groupTally) addMiss(g *RelGroup, code string) {
	if n := st.miss[code]; len(n) > 0 {
		slices.Sort(n)
		g.Missing = append(g.Missing, RelMissing{Code: code, Names: slices.Compact(n)})
	}
}

// addMissing elenca che cosa manca a un rilascio non concluso, nell'ordine in cui lo si legge.
func (st *groupTally) addMissing(g *RelGroup, needsApproval bool, total int, pending []string) {
	st.addMiss(g, "expected")
	st.addMiss(g, "hotfix")
	if g.Provisional {
		g.Missing = append(g.Missing, RelMissing{Code: "provisional", Names: []string{g.Change}})
	}
	for _, k := range []string{"scan", "tests", "quality", "review"} {
		st.addMiss(g, k)
	}
	switch {
	case needsApproval && st.approvals < total:
		g.Missing = append(g.Missing, RelMissing{Code: "approval", Names: []string{}})
	default:
		slices.Sort(pending)
		g.Missing = append(g.Missing, RelMissing{Code: "install", Names: append([]string{}, slices.Compact(pending)...)})
	}
	for _, n := range st.notes {
		g.Missing = append(g.Missing, RelMissing{Code: "note", Names: []string{}, Text: n})
	}
}

// RelGroups legge i change e le prove che servono ai rilasci della fotografia.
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
