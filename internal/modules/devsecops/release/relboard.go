package release

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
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
	Plans      []plan.PlanView `json:"plans"`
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
func proofsOf(v devboard.BoardVersion, analyzed, testsElsewhere bool) []RelProof {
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

func scanTotal(sc *devboard.BoardScan) *int {
	if sc == nil {
		return nil
	}
	n := sc.Critical + sc.High
	return &n
}

type relPart struct {
	b *devboard.BoardService
	v devboard.BoardVersion
}

// comingVersions sono le versioni di un servizio che interessano al pannello: candidate, in attesa di
// installazione, l'ultima pubblicata non ancora in produzione, e quella arrivata da poco.
func comingVersions(b *devboard.BoardService, now time.Time) []devboard.BoardVersion {
	var out []devboard.BoardVersion
	add := func(v devboard.BoardVersion) {
		if !slices.ContainsFunc(out, func(x devboard.BoardVersion) bool { return strings.EqualFold(x.Version, v.Version) }) {
			out = append(out, v)
		}
	}
	find := func(version string) (devboard.BoardVersion, bool) {
		for _, v := range b.Releases {
			if strings.EqualFold(v.Version, version) {
				return v, true
			}
		}
		return devboard.BoardVersion{}, false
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
			v = devboard.BoardVersion{Version: w.Version, State: "approved", At: w.At}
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
		recent := devboard.DaysSince(now, r.At) <= 90
		switch {
		case r.Arrived != nil && devboard.DaysSince(now, *r.Arrived) <= doneReleaseDays:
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

// ComponentOf compone la riga di una versione nel rilascio: da quale versione si parte, dove è già
// installata, in attesa o altrove, e quali installazioni di produzione sostituisce. Con «tests» legge
// anche lo stato dei test.
func ComponentOf(b *devboard.BoardService, v devboard.BoardVersion, tests bool) RelComponent {
	c := RelComponent{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, App: b.App, ReleaseID: v.ID, To: v.Version, State: v.State,
		Installed: []string{}, Waiting: []string{}, Elsewhere: []string{}}
	placeRunning(&c, b, v)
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
	c.Downgrade = c.From != "" && !strings.EqualFold(c.From, v.Version) && core.CompareVersions(v.Version, c.From) < 0
	c.Before, c.After = scanTotal(b.Scan(c.From)), scanTotal(b.Scan(v.Version))
	if c.From == "" {
		c.Before = nil
	}
	c.Proofs = proofsOf(v, c.After != nil, tests)
	return c
}

// placeRunning mette ogni installazione del servizio dove va: sostituita da questa versione, installata o altrove.
func placeRunning(c *RelComponent, b *devboard.BoardService, v devboard.BoardVersion) {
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
}

// ReleaseBoardOf compone il pannello.
func (s *Service) ReleaseBoardOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl devboard.MatrixFilter) (*ReleaseBoard, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	fl.Origin = "internal"
	fl.ApplicationReleases = true
	board, truncated, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	out := &ReleaseBoard{Unreleased: []RelUnreleased{}, Certs: []RelCert{}, CanCertify: canCertify(actor), CanPlan: plan.CanManageReleases(actor), Truncated: truncated}
	if out.Groups, err = s.RelGroups(ctx, tx, board); err != nil {
		return nil, err
	}
	// Con un filtro restano i rilasci che toccano ciò che si guarda.
	if fl.Application != "" || fl.Team != "" || fl.Mine || fl.Q != "" {
		out.Groups = slices.DeleteFunc(out.Groups, func(g RelGroup) bool {
			return len(g.Components) == 0 && !slices.ContainsFunc(g.Expected, func(e RelExpected) bool { return fl.Application != "" && sqlval.Deref(e.AppRef) == fl.Application })
		})
	}
	if out.Plans, err = s.LoadVisiblePlans(ctx, tx, "p.status = 'planned' and (p.service_id is null or sv.id is not null) order by p.planned_for nulls last, p.created_at limit 100"); err != nil {
		return nil, err
	}
	// Un piano per cui la pipeline ha già mandato qualcosa è già tra i rilasci.
	svc := map[string]bool{}
	for _, b := range board {
		svc[b.Name] = true
	}
	out.Plans = slices.DeleteFunc(out.Plans, func(p plan.PlanView) bool { return planNotPending(p, fl, out.Groups) })
	out.Unreleased = appendUnreleased(out.Unreleased, board)
	slices.SortStableFunc(out.Unreleased, func(a, c RelUnreleased) int { return c.Commits - a.Commits })
	out.Certs, err = s.recentCerts(ctx, tx, svc, fl.Application != "" || fl.Team != "" || fl.Mine)
	return out, err
}

// planNotPending dice se un piano non va tra quelli in attesa: fa parte di un asset, è fuori dal filtro
// oppure è già tra i rilasci.
func planNotPending(p plan.PlanView, fl devboard.MatrixFilter, groups []RelGroup) bool {
	if p.Asset != nil {
		return true
	}
	if fl.Application != "" && sqlval.Deref(p.ApplicationKey) != fl.Application && sqlval.Deref(p.ApplicationID) != fl.Application {
		return true
	}
	return slices.ContainsFunc(groups, func(g RelGroup) bool {
		return p.Change != nil && g.ChangeID == p.Change.ID || slices.ContainsFunc(g.Components, func(c RelComponent) bool {
			return strings.EqualFold(c.To, p.Version) && sqlval.Deref(c.AppRef) == sqlval.Deref(p.ApplicationKey) && p.ApplicationKey != nil
		})
	})
}

// appendUnreleased aggiunge i servizi con modifiche arrivate dopo l'ultimo rilascio.
func appendUnreleased(out []RelUnreleased, board []*devboard.BoardService) []RelUnreleased {
	for _, b := range board {
		if r := b.LastRelease(); r != nil && b.Unreleased > 0 {
			out = append(out, RelUnreleased{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, Version: r.Version, Commits: b.Unreleased, Since: r.At.UTC()})
		}
	}
	return out
}
