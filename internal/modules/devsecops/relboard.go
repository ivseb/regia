package devsecops

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/platform/sqlval"
)

// Rilasci e certificazioni: un rilascio raccoglie i componenti che escono insieme, cioè con lo stesso
// change; senza change è la sola versione. Si vede ciò che sta per uscire, ciò che è approvato e non
// installato e ciò che è uscito da poco.

// RelComponent è un componente di un rilascio: da quale versione a quale, con le vulnerabilità e le prove.
type RelComponent struct {
	Replaced  []Replacement `json:"replaced,omitempty"`
	ServiceID string        `json:"service_id"`
	Service   string        `json:"service"`
	AppRef    *string       `json:"application_ref"`
	App       *string       `json:"application"`
	ReleaseID string        `json:"release_id"`
	From      string        `json:"from"`
	To        string        `json:"to"`
	State     string        `json:"state"` // candidate | approved | published
	// Before e After: critiche e alte; nil se la versione non è mai stata analizzata.
	Before *int       `json:"before"`
	After  *int       `json:"after"`
	Proofs []RelProof `json:"proofs"`
	// Installed e Waiting: gli ambienti di produzione dove la versione gira e quelli dove è attesa.
	Installed []string `json:"installed"`
	Waiting   []string `json:"waiting"`
	// Elsewhere: gli altri ambienti dove la versione gira.
	Elsewhere []string `json:"elsewhere"`
	// Planned: la versione prevista dal piano, se ne è arrivata un'altra.
	Planned string `json:"planned"`
	// Downgrade: la versione è più vecchia di quella che gira in produzione: è un ritorno indietro.
	Downgrade bool `json:"downgrade"`
}

// Replacement indica un arrivo riuscito seguito da una versione differente.
// La causale dell'installazione successiva richiede una verifica separata.
type Replacement struct {
	Environment string    `json:"environment"`
	Version     string    `json:"version"`
	Since       time.Time `json:"since"`
	ReleaseID   string    `json:"release_id,omitempty"`
}

// RelProof è una prova della versione: scan, tests, quality, review.
type RelProof struct {
	Key string `json:"key"`
	OK  bool   `json:"ok"`
	// State: passed, failed, missing.
	State string `json:"state"`
}

// RelPhase è una fase del rilascio: prepared, approved, installed. Done va da 0 a 1.
type RelPhase struct {
	Key  string     `json:"key"`
	Done float64    `json:"done"`
	At   *time.Time `json:"at"`
}

// RelMissing è una cosa che manca: expected, hotfix, provisional, scan, tests, quality, review, approval, install, note.
type RelMissing struct {
	Code  string   `json:"code"`
	Names []string `json:"names"`
	Text  string   `json:"text,omitempty"`
}

// RelGroup è un rilascio.
type RelGroup struct {
	Key         string         `json:"key"`
	Title       string         `json:"title"`
	ChangeID    string         `json:"change_id"`
	Change      string         `json:"change"` // vuoto: senza change
	Provisional bool           `json:"provisional"`
	Request     *Ref           `json:"request"`
	PlannedFor  *time.Time     `json:"planned_for"`
	At          time.Time      `json:"at"`
	Components  []RelComponent `json:"components"`
	// Assets: gli asset pianificati con questo change. Expected: ciò che è previsto e non è ancora arrivato.
	Assets      []*RelAsset   `json:"assets"`
	Expected    []RelExpected `json:"expected"`
	Phases      []RelPhase    `json:"phases"`
	Missing     []RelMissing  `json:"missing"`
	Done        bool          `json:"done"`
	CertifiedAt *time.Time    `json:"certified_at"`
	// CertifiedBy: chi ha generato l'ultima certificazione (chi ha accettato di andare avanti).
	CertifiedBy *string `json:"certified_by"`
	CertPath    string  `json:"cert_path"`
	// Certified: le versioni che la certificazione più recente copre («certificato» vale per quelle versioni).
	// CertStale: i componenti di oggi che la certificazione non copre, «nome versione»: va rifatta.
	Certified []CertedItem `json:"certified"`
	CertStale []string     `json:"cert_stale"`
	// Before e After: il totale del rilascio, se tutti i componenti sono analizzati.
	Before *int `json:"before"`
	After  *int `json:"after"`
}

// RelUnreleased è un servizio con commit del ramo principale non ancora usciti in una versione.
type RelUnreleased struct {
	ServiceID string    `json:"service_id"`
	Service   string    `json:"service"`
	AppRef    *string   `json:"application_ref"`
	Version   string    `json:"version"`
	Commits   int       `json:"commits"`
	Since     time.Time `json:"since"`
}

// RelCert è una certificazione firmata.
type RelCert struct {
	Change     string       `json:"change"`
	Title      string       `json:"title"`
	OwnVersion bool         `json:"own_version"` // certificata la versione, senza un change
	Version    int          `json:"version"`
	At         time.Time    `json:"at"`
	By         *string      `json:"by"`
	Path       string       `json:"path"`
	Components []CertedItem `json:"components"`
}

// CertedItem è una versione coperta da una certificazione.
type CertedItem struct {
	Service string `json:"service"`
	Version string `json:"version"`
	Planned bool   `json:"planned"` // decisa da una persona: la pipeline non l'ha ancora mandata
}

// ReleaseBoard è il pannello Rilasci e certificazioni.
type ReleaseBoard struct {
	Groups     []RelGroup      `json:"groups"`
	Plans      []PlanView      `json:"plans"`
	Unreleased []RelUnreleased `json:"unreleased"`
	Certs      []RelCert       `json:"certifications"`
	CanCertify bool            `json:"can_certify"`
	CanPlan    bool            `json:"can_plan"`
	Truncated  bool            `json:"truncated"`
}

const doneReleaseDays = 14 // un rilascio concluso resta in vista due settimane

type relChange struct {
	id, number, title string
	provisional, own  bool
	aliases           []string
	request           *Ref
	certified         *time.Time
	certifiedBy       *string
	// certItems: le versioni dell'istantanea più recente (rilasci della pipeline) e le versioni dei rilasci pianificati.
	certItems    []CertedItem
	certPlanned  []string
	certSnapshot bool
}

func loadRelChanges(ctx context.Context, tx pgx.Tx, ids []string) (map[string]*relChange, error) {
	q := releasesql.New(tx)
	rows, err := q.RelChanges(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]*relChange{}
	for _, r := range rows {
		c := &relChange{id: r.CID, number: r.Number, title: r.Title, provisional: r.Provisional, own: r.Own, aliases: r.Aliases, certified: r.CertifiedAt, certifiedBy: r.CertifiedBy}
		if r.RequestKey != nil {
			c.request = &Ref{Key: *r.RequestKey, Title: sqlval.Deref(r.RequestTitle), State: r.RequestState}
		}
		out[c.id] = c
	}
	// Le versioni coperte dall'ultima certificazione di ciascun change.
	certified, err := q.RelCertifiedVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range certified {
		var rel []struct {
			S string `json:"s"`
			V string `json:"v"`
		}
		var plans []string
		if err := json.Unmarshal(r.Releases, &rel); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(r.Plans, &plans); err != nil {
			return nil, err
		}
		if c := out[r.ChangeID]; c != nil {
			c.certSnapshot = true
			for _, x := range rel {
				c.certItems = append(c.certItems, CertedItem{Service: x.S, Version: x.V})
			}
			c.certPlanned = plans
		}
	}
	return out, nil
}

func isReviewCheck(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "review") || strings.Contains(n, "revisione")
}

// proofsOf valuta le quattro prove di una versione.
func proofsOf(v BoardVersion, analyzed, testsElsewhere bool) []RelProof {
	state := func(match func(string) bool) string {
		st := "missing"
		for _, c := range v.Checks {
			if !match(c.Name) {
				continue
			}
			switch c.Outcome {
			case "failed":
				return "failed"
			case "passed":
				st = "passed"
			}
		}
		return st
	}
	out := []RelProof{{Key: "scan", State: "missing"}, {Key: "tests", State: state(isTestCheck)}, {Key: "quality", State: state(isSonarCheck)}, {Key: "review", State: state(isReviewCheck)}}
	if analyzed {
		out[0].State = "passed"
	}
	if out[1].State == "missing" && testsElsewhere {
		out[1].State = "passed"
	}
	if out[3].State == "missing" && v.PullReq != "" {
		out[3].State = "passed"
	}
	for i := range out {
		out[i].OK = out[i].State == "passed"
	}
	return out
}

func scanTotal(sc *BoardScan) *int {
	if sc == nil {
		return nil
	}
	n := sc.Critical + sc.High
	return &n
}

type relPart struct {
	b *BoardService
	v BoardVersion
}

// comingVersions sono le versioni di un servizio che interessano al pannello: candidate, in attesa di
// installazione, l'ultima pubblicata non ancora in produzione, e quella arrivata da poco.
func comingVersions(b *BoardService, now time.Time) []BoardVersion {
	var out []BoardVersion
	add := func(v BoardVersion) {
		if !slices.ContainsFunc(out, func(x BoardVersion) bool { return strings.EqualFold(x.Version, v.Version) }) {
			out = append(out, v)
		}
	}
	find := func(version string) (BoardVersion, bool) {
		for _, v := range b.Releases {
			if strings.EqualFold(v.Version, version) {
				return v, true
			}
		}
		return BoardVersion{}, false
	}
	for _, v := range b.Candidates {
		add(v)
	}
	for _, w := range b.Waiting {
		if !w.Production {
			continue
		}
		v, ok := find(w.Version)
		if !ok {
			v = BoardVersion{Version: w.Version, State: "approved", At: w.At}
		}
		if v.ChangeID == "" {
			v.ChangeID = w.ChangeID
		}
		if v.ApprovedAt == nil {
			v.ApprovedAt = w.ApprovedAt
		}
		add(v)
	}
	if r := b.LastRelease(); r != nil {
		recent := DaysSince(now, r.At) <= 90
		switch {
		case r.Arrived != nil && DaysSince(now, *r.Arrived) <= doneReleaseDays:
			add(*r)
		case r.Arrived == nil && recent:
			// Superata da ciò che gira in produzione: non è in attesa di niente.
			if p := b.Prod(); p == nil || p.Since.Before(r.At) {
				add(*r)
			}
		}
	}
	return out
}

func ComponentOf(b *BoardService, v BoardVersion, tests bool) RelComponent {
	c := RelComponent{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, App: b.App, ReleaseID: v.ID, To: v.Version, State: v.State,
		Installed: []string{}, Waiting: []string{}, Elsewhere: []string{}}
	for _, r := range b.Running {
		switch {
		case r.Version != v.Version || changedArtifact(r.Digest, v.Digest, r.Commit, v.Commit):
			if r.Production && slices.Contains(v.RecordedEnvs, r.Env) {
				c.Replaced = append(c.Replaced, Replacement{Environment: r.Env, Version: r.Version, Since: r.Since, ReleaseID: r.ReleaseID})
			}
			if r.Production && c.From == "" {
				c.From = r.Version
			}
		case r.Production:
			c.Installed = append(c.Installed, r.Env)
		default:
			c.Elsewhere = append(c.Elsewhere, r.Env)
		}
	}
	for _, w := range b.Waiting {
		if w.Production && w.Version == v.Version {
			c.Waiting = append(c.Waiting, w.Env)
		}
	}
	if c.From == "" {
		c.From = v.Previous
	}
	if c.From == "" && len(c.Installed) == 0 { // mai stata in produzione: la versione pubblicata prima
		for _, r := range b.Releases {
			if !strings.EqualFold(r.Version, v.Version) && r.At.Before(v.At) {
				c.From = r.Version
				break
			}
		}
	}
	c.Downgrade = c.From != "" && !strings.EqualFold(c.From, v.Version) && CompareVersions(v.Version, c.From) < 0
	c.Before, c.After = scanTotal(b.Scan(c.From)), scanTotal(b.Scan(v.Version))
	if c.From == "" {
		c.Before = nil
	}
	c.Proofs = proofsOf(v, c.After != nil, tests)
	return c
}

// buildGroups compone i rilasci dalla fotografia.
func buildGroups(board []*BoardService, changes map[string]*relChange, tests map[string]bool, plans *relPlans, now time.Time) []RelGroup {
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
	// Il rilascio di un asset è in vista da quando è pianificato, anche se non è ancora arrivato niente.
	for _, a := range plans.assets {
		_, ok := parts[a.change]
		if !ok && changes[a.change] != nil && slices.ContainsFunc(plans.open, func(p PlanView) bool { return p.Status == "planned" && p.Asset != nil && p.Asset.ID == a.ID }) {
			parts[a.change] = nil
			order = append(order, a.change)
		}
	}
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
			if w.Production && !slices.ContainsFunc(p.b.Running, func(r BoardRun) bool { return r.EnvID == w.EnvID }) {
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
func (s *Service) RelGroups(ctx context.Context, tx pgx.Tx, board []*BoardService) ([]RelGroup, error) {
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

// ReleaseBoardOf compone il pannello.
func (s *Service) ReleaseBoardOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter) (*ReleaseBoard, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	fl.Origin = "internal"
	fl.ApplicationReleases = true
	board, truncated, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	out := &ReleaseBoard{Unreleased: []RelUnreleased{}, Certs: []RelCert{}, CanCertify: canCertify(actor), CanPlan: CanManageReleases(actor), Truncated: truncated}
	if out.Groups, err = s.RelGroups(ctx, tx, board); err != nil {
		return nil, err
	}
	// Con un filtro restano i rilasci che toccano ciò che si guarda.
	if fl.Application != "" || fl.Team != "" || fl.Mine || fl.Q != "" {
		out.Groups = slices.DeleteFunc(out.Groups, func(g RelGroup) bool {
			return len(g.Components) == 0 && !slices.ContainsFunc(g.Expected, func(e RelExpected) bool { return fl.Application != "" && sqlval.Deref(e.AppRef) == fl.Application })
		})
	}
	if out.Plans, err = s.LoadPlans(ctx, tx, "p.status = 'planned' and (p.service_id is null or sv.id is not null) order by p.planned_for nulls last, p.created_at limit 100"); err != nil {
		return nil, err
	}
	// Un piano per cui la pipeline ha già mandato qualcosa è già tra i rilasci.
	svc := map[string]bool{}
	for _, b := range board {
		svc[b.Name] = true
	}
	out.Plans = slices.DeleteFunc(out.Plans, func(p PlanView) bool {
		if p.Asset != nil {
			return true
		}
		if fl.Application != "" && sqlval.Deref(p.ApplicationKey) != fl.Application && sqlval.Deref(p.ApplicationID) != fl.Application {
			return true
		}
		return slices.ContainsFunc(out.Groups, func(g RelGroup) bool {
			return p.Change != nil && g.ChangeID == p.Change.ID || slices.ContainsFunc(g.Components, func(c RelComponent) bool {
				return strings.EqualFold(c.To, p.Version) && sqlval.Deref(c.AppRef) == sqlval.Deref(p.ApplicationKey) && p.ApplicationKey != nil
			})
		})
	})
	for _, b := range board {
		if r := b.LastRelease(); r != nil && b.Unreleased > 0 {
			out.Unreleased = append(out.Unreleased, RelUnreleased{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, Version: r.Version, Commits: b.Unreleased, Since: r.At.UTC()})
		}
	}
	slices.SortStableFunc(out.Unreleased, func(a, c RelUnreleased) int { return c.Commits - a.Commits })
	out.Certs, err = s.recentCerts(ctx, tx, svc, fl.Application != "" || fl.Team != "" || fl.Mine)
	return out, err
}

func (s *Service) recentCerts(ctx context.Context, tx pgx.Tx, visible map[string]bool, filtered bool) ([]RelCert, error) {
	q := releasesql.New(tx)
	recent, err := q.RecentCertifications(ctx)
	if err != nil {
		return nil, err
	}
	out := []RelCert{}
	pos := map[string]int{}
	ids := []string{}
	for _, r := range recent {
		c := RelCert{Components: []CertedItem{}, Change: r.Number, Title: r.Title, OwnVersion: r.OwnVersion, Version: int(r.Version), At: r.GeneratedAt.UTC(), By: r.DisplayName}
		c.Path = certPath(c.Change) + "?version=" + url.QueryEscape(Itoa(c.Version))
		pos[r.CID] = len(out)
		ids = append(ids, r.CID)
		out = append(out, c)
	}
	components, err := q.CertifiedComponents(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range components {
		c := &out[pos[x.ChangeID]]
		c.Components = append(c.Components, CertedItem{Service: x.Name, Version: x.Version})
	}
	out = slices.DeleteFunc(out, func(c RelCert) bool {
		seen := slices.ContainsFunc(c.Components, func(i CertedItem) bool { return visible[i.Service] })
		return !seen && (filtered || len(c.Components) > 0)
	})
	slices.SortStableFunc(out, func(a, c RelCert) int { return c.At.Compare(a.At) })
	if len(out) > 50 {
		out = out[:50]
	}
	// Certificato prima che la pipeline mandi qualcosa: valgono le versioni pianificate con quel change.
	if slices.ContainsFunc(out, func(c RelCert) bool { return len(c.Components) == 0 }) {
		plans, err := s.LoadPlans(ctx, tx, "p.status <> 'cancelled' and p.change_id = any($1::uuid[]) order by ap.title, p.version", ids)
		if err != nil {
			return nil, err
		}
		for i := range out {
			c := &out[i]
			if len(c.Components) > 0 {
				continue
			}
			for _, p := range plans {
				if p.Change == nil || p.Change.Number != c.Change {
					continue
				}
				name := sqlval.Deref(p.Application)
				if name == "" {
					name = sqlval.Deref(p.Space)
				}
				c.Components = append(c.Components, CertedItem{Service: name, Version: p.Version, Planned: true})
			}
		}
	}
	return out, nil
}

// CertifyRelease certifica una versione pubblicata. Se ha un change vale la certificazione del change;
// altrimenti Regia ne tiene uno suo, che non è il change di un altro sistema: serve solo a conservare il documento.
func (s *Service) CertifyRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, releaseID string) (*Certification, error) {
	if !canCertify(actor) {
		return nil, engine.ErrForbidden
	}
	info, err := releasesql.New(tx).CertifyReleaseInfo(ctx, releaseID)
	if err == pgx.ErrNoRows {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	svcID, service, version, number := info.ServiceID, info.Name, info.Version, info.ChangeNumber
	if number == nil {
		n := NormChange(service + "@" + version)
		id, _, err := s.EnsureChange(ctx, tx, actor, n, service+" "+version, nil, Settings{})
		if err != nil {
			return nil, err
		}
		if err := releasesql.New(tx).MarkChangeAsVersion(ctx, id); err != nil {
			return nil, err
		}
		if err := releasesql.New(tx).AttachVersionChange(ctx, releasesql.AttachVersionChangeParams{ChangeID: id, ServiceID: svcID, Version: version}); err != nil {
			return nil, err
		}
		number = &n
	}
	return s.GenerateCertification(ctx, tx, actor, *number)
}
