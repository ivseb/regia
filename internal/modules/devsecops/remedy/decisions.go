package remedy

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/release"
	"regia/internal/modules/devsecops/vulns"
)

// Da decidere: l'ingresso del DevSecOps. Raccoglie da Sviluppo, Rilasci, Ambienti e Vulnerabilità solo ciò
// che chiede una decisione a qualcuno, una riga per servizio e motivo. Chi non chiede niente non compare.

// Decision è una cosa da decidere.
type Decision struct {
	ID string `json:"id"`
	// Code dice che cosa succede; i numeri e i nomi servono a raccontarlo:
	//   kev            N vulnerabilità usate in attacchi nel mondo, Critical critiche
	//   late_release   corrette nella versione Version, ma la scadenza arriva prima del rilascio previsto
	//   waiting        Version è approvata, in Env gira ancora Current
	//   hotfix         in produzione c'è una correzione che il ramo principale non ha (Name: il ramo)
	//   secret         un segreto nel codice
	//   vendor         Version nuova del produttore, ne chiude N
	//   due            N interventi con una scadenza vicina o passata
	//   rebuild        ricostruire l'immagine ne chiude N
	//   updates        N aggiornamenti chiudono Count vulnerabilità
	//   release        il rilascio Name è quasi pronto: mancano N cose
	//   failed         la pipeline del ramo principale è ferma su Name da Days giorni
	//   blocked        N proposte di aggiornamento ferme, le prove non passano
	//   never_ran      N proposte di aggiornamento su cui le prove non sono mai partite
	//   ready          N proposte pronte da unire
	//   new_vulns      la pull request Name porta N vulnerabilità nuove
	//   unmerged       Version è uscita dal ramo Name, che non è mai tornato nel principale
	//   temporary      l'ambiente temporaneo Name non serve più
	//   never_scanned  la versione che gira in Env non è mai stata analizzata
	//   degraded       in Env la salute è degradata
	Code      string     `json:"code"`
	ServiceID string     `json:"service_id"`
	Service   string     `json:"service"`
	AppRef    *string    `json:"application_ref"`
	App       *string    `json:"application"`
	Origin    string     `json:"origin"`
	Team      *string    `json:"team"`
	Supplier  *string    `json:"supplier"`
	N         int        `json:"n"`
	Count     int        `json:"count"`
	Critical  int        `json:"critical"`
	High      int        `json:"high"`
	Days      int        `json:"days"`
	Name      string     `json:"name"`
	Version   string     `json:"version"`
	Current   string     `json:"current"`
	Env       string     `json:"environment"`
	DueAt     *time.Time `json:"due_at"`
	PlannedAt *time.Time `json:"planned_for"`
	Since     *time.Time `json:"since"`
	Urgent    bool       `json:"urgent"`
	// Action: l'azione che si può chiedere da qui (rerun, rescan, rebuild_image, remove_environment, renovate,
	// assign); Panel: il pannello dove c'è il dettaglio (development, releases, environments, vulnerabilities).
	Action  string  `json:"action"`
	Panel   string  `json:"panel"`
	Finding string  `json:"finding,omitempty"`
	Update  string  `json:"update,omitempty"`
	Branch  string  `json:"branch,omitempty"`
	URL     *string `json:"url,omitempty"`
	EnvID   string  `json:"environment_id,omitempty"`
	Release string  `json:"release,omitempty"`
}

// DecisionList è il pannello.
type DecisionList struct {
	Items []Decision `json:"items"`
	// Products: i prodotti che chiedono qualcosa; Total tutti quelli che Regia segue.
	Products int `json:"products"`
	Total    int `json:"total"`
	SoonDays int `json:"soon_days"`
}

// decisionSoonDays: una scadenza entro questi giorni è «vicina».
const decisionSoonDays = 14

// DecisionsOf compone il pannello Da decidere.
func (s *Service) DecisionsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl devboard.MatrixFilter) (*DecisionList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	board, _, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	groups, err := s.RelGroups(ctx, tx, board)
	if err != nil {
		return nil, err
	}
	iv, err := s.interventions(ctx, tx, actor, InterventionFilter{MatrixFilter: fl, pendingOnly: true}, board, groups)
	if err != nil {
		return nil, err
	}
	temps, err := s.TemporaryEnvs(ctx, tx, board)
	if err != nil {
		return nil, err
	}
	health, err := loadHealth(ctx, tx)
	if err != nil {
		return nil, err
	}
	days, err := devboard.BranchStaleDays(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	out := &DecisionList{Items: []Decision{}, SoonDays: decisionSoonDays}
	by := map[string][]Intervention{}
	for _, it := range iv.Items {
		by[it.ServiceID] = append(by[it.ServiceID], it)
	}
	products := map[string]bool{}
	for _, b := range board {
		products[productOf(b)] = true
		ds := decisionsOf(b, now, days, by[b.ID], groups)
		ds = append(ds, runtimeDecisions(b, now, health, temps)...)
		for i := range ds {
			d := &ds[i]
			d.ServiceID, d.Service, d.AppRef, d.App, d.Origin, d.Team, d.Supplier = b.ID, b.Name, b.AppRef, b.App, b.Origin, b.Team, b.Supplier
			d.ID = b.ID + "|" + d.Code + "|" + d.Name + "|" + d.Version + "|" + d.Env + "|" + d.Finding
		}
		out.Items = append(out.Items, ds...)
	}
	out.Items = dedupReleaseDecisions(out.Items)
	asks := map[string]bool{}
	for _, d := range out.Items {
		asks[productKey(d.AppRef, d.ServiceID)] = true
	}
	out.Products, out.Total = len(asks), len(products)
	sortDecisions(out.Items)
	return out, nil
}

// runtimeDecisions sono le decisioni che nascono dall'esercizio: ambienti degradati e ambienti
// temporanei dimenticati.
func runtimeDecisions(b *devboard.BoardService, now time.Time, health map[string]string, temps []devboard.TemporaryEnv) []Decision {
	var ds []Decision
	for _, r := range b.Running {
		if health[b.ID+"|"+r.EnvID] == "degraded" {
			ds = append(ds, Decision{Code: "degraded", Env: r.Env, Version: r.Version, Urgent: r.Production, Panel: "environments"})
		}
	}
	for _, t := range temps {
		if t.ServiceID == b.ID && t.Forgotten != "" {
			at := t.LastAt
			ds = append(ds, Decision{Code: "temporary", Name: t.Name, Days: devboard.DaysSince(now, at), Since: &at, Action: "remove_environment", Panel: "environments", EnvID: t.ID, Branch: t.Branch})
		}
	}
	return ds
}

// dedupReleaseDecisions: un rilascio con più componenti è una cosa sola da decidere.
func dedupReleaseDecisions(items []Decision) []Decision {
	seen := map[string]bool{}
	return slices.DeleteFunc(items, func(d Decision) bool {
		if d.Code != "release" {
			return false
		}
		dup := seen[d.Release]
		seen[d.Release] = true
		return dup
	})
}

func sortDecisions(items []Decision) {
	slices.SortStableFunc(items, func(a, c Decision) int {
		if a.Urgent != c.Urgent {
			if a.Urgent {
				return -1
			}
			return 1
		}
		if (a.DueAt == nil) != (c.DueAt == nil) {
			if a.DueAt != nil {
				return -1
			}
			return 1
		}
		if a.DueAt != nil && !a.DueAt.Equal(*c.DueAt) {
			return a.DueAt.Compare(*c.DueAt)
		}
		return decisionRank[a.Code] - decisionRank[c.Code]
	})
}

var decisionRank = map[string]int{"kev": 0, "secret": 1, "degraded": 2, "late_release": 3, "due": 4, "waiting": 5, "hotfix": 6, "vendor": 7, "release": 8, "failed": 9,
	"blocked": 10, "never_ran": 11, "ready": 12, "new_vulns": 13, "rebuild": 14, "updates": 15, "unmerged": 16, "never_scanned": 17, "temporary": 18}

func productKey(ref *string, service string) string {
	if ref != nil {
		return *ref
	}
	return service
}

func productOf(b *devboard.BoardService) string { return productKey(b.AppRef, b.ID) }

// decisionsOf sono le cose da decidere di un servizio.
func decisionsOf(b *devboard.BoardService, now time.Time, staleDays int, ivs []Intervention, groups []release.RelGroup) []Decision {
	c := &decisionCollector{b: b, now: now, staleDays: staleDays, ivs: ivs, groups: groups, out: []Decision{}, soon: now.AddDate(0, 0, decisionSoonDays)}
	c.vulnerabilities()
	c.waiting()
	c.branches()
	c.preparedReleases()
	c.neverScanned()
	return c.out
}

// decisionCollector tiene i dati del servizio e le decisioni raccolte finora: l'ordine dei passi è l'ordine delle voci.
type decisionCollector struct {
	b         *devboard.BoardService
	now       time.Time
	staleDays int
	ivs       []Intervention
	groups    []release.RelGroup
	soon      time.Time
	out       []Decision
}

func (c *decisionCollector) isSoon(t *time.Time) bool { return t != nil && t.Before(c.soon) }

func (c *decisionCollector) group(key string) *release.RelGroup {
	for i := range c.groups {
		if c.groups[i].Key == key {
			return &c.groups[i]
		}
	}
	return nil
}

// vulnerabilities produce un solo rigo per ciò che si fa in una volta: gli aggiornamenti di un servizio stanno insieme.
func (c *decisionCollector) vulnerabilities() {
	var libs, dues []Intervention
	for _, it := range c.ivs {
		switch {
		case it.State == InterventionReady:
			c.lateRelease(it)
		case it.State != InterventionTodo:
		case it.Kind == "secret" && !it.Test:
			d := Decision{Code: "secret", N: it.Count, Name: it.Title, DueAt: it.DueAt, Urgent: true, Action: "assign", Panel: "vulnerabilities", Finding: it.FindingIDs[0]}
			if it.Validity == "valid" {
				d.Code = "live_secret"
			}
			if !it.InProgress {
				c.out = append(c.out, d)
			}
		case it.Kind == "secret" || it.Kind == "code" || it.Kind == "config" || it.Kind == "license":
			if c.isSoon(it.DueAt) && !it.InProgress {
				dues = append(dues, it)
			}
		case it.Kind == "vendor":
			c.vendor(it)
		case it.Kind == vulns.RemedyImage:
			c.out = append(c.out, Decision{Code: "rebuild", Name: it.Image, N: it.Count, Critical: it.Critical, High: it.High, DueAt: it.DueAt, Urgent: it.KEV || c.isSoon(it.DueAt), Action: "rebuild_image", Panel: "vulnerabilities"})
		default:
			libs = append(libs, it)
		}
	}
	// Le librerie contano se c'è qualcosa di critico o alto, o una scadenza: le altre restano nel pannello.
	libs = slices.DeleteFunc(libs, func(it Intervention) bool {
		return it.InProgress || it.Critical+it.High == 0 && !c.isSoon(it.DueAt) && !it.KEV || it.Update != nil && it.Update.State == "open"
	})
	c.mergeInterventions("updates", libs)
	c.mergeInterventions("due", dues)
}

// lateRelease segnala la correzione pronta la cui scadenza arriva prima che la versione esca.
func (c *decisionCollector) lateRelease(it Intervention) {
	if it.DueAt == nil || !c.isSoon(it.DueAt) {
		return
	}
	g := c.group(it.Release)
	if g != nil && g.PlannedFor != nil && g.PlannedFor.After(*it.DueAt) {
		c.out = append(c.out, Decision{Code: "late_release", N: it.Count, Critical: it.Critical, High: it.High, Version: it.Target, DueAt: it.DueAt, PlannedAt: g.PlannedFor,
			Urgent: true, Panel: "releases", Release: it.Release, Name: g.Title})
	}
}

func (c *decisionCollector) vendor(it Intervention) {
	code := "vendor"
	if it.KEV {
		code = "kev"
	} else if it.Target == "" && !c.isSoon(it.DueAt) {
		return // nessuna versione nuova da installare: si tiene d'occhio
	}
	d := Decision{Code: code, N: it.Count, Critical: it.Critical, High: it.High, Version: it.Target, Current: it.Current, DueAt: it.DueAt, Urgent: it.KEV || c.isSoon(it.DueAt), Panel: "vulnerabilities"}
	if it.Update != nil && it.Update.State == "pending_approval" {
		d.Action, d.Update = "renovate", it.Update.ID
	} else if it.Update != nil {
		d.URL = it.Update.URL
	}
	c.out = append(c.out, d)
}

func (c *decisionCollector) mergeInterventions(code string, l []Intervention) {
	if len(l) == 0 {
		return
	}
	d := Decision{Code: code, N: len(l), Panel: "vulnerabilities"}
	for _, it := range l {
		d.Count, d.Critical, d.High = d.Count+it.Count, d.Critical+it.Critical, d.High+it.High
		if it.DueAt != nil && (d.DueAt == nil || it.DueAt.Before(*d.DueAt)) {
			d.DueAt = it.DueAt
		}
		d.Urgent = d.Urgent || it.KEV || c.isSoon(it.DueAt)
	}
	if len(l) == 1 {
		it := l[0]
		d.Name, d.Current, d.Version = it.Package, it.Current, it.Target
		if it.Title != "" {
			d.Name, d.Finding = it.Title, it.FindingIDs[0]
		}
		if it.Update != nil && it.Update.State == "pending_approval" {
			d.Action, d.Update = "renovate", it.Update.ID
		} else if it.Update != nil {
			d.URL = it.Update.URL
		}
	}
	c.out = append(c.out, d)
}

// waiting raccoglie ciò che è approvato e non installato.
func (c *decisionCollector) waiting() {
	b := c.b
	for _, w := range b.Waiting {
		if !w.Production {
			continue
		}
		d := Decision{Code: "waiting", Version: w.Version, Env: w.Env, Name: w.Note, Days: devboard.DaysSince(c.now, w.At), Since: &w.At, Panel: "environments"}
		for _, r := range b.Running {
			if r.EnvID == w.EnvID {
				d.Current = r.Version
				if sc := b.Scan(r.Version); sc != nil {
					d.Critical, d.High = sc.Critical, sc.High
					if n := b.Scan(w.Version); n != nil {
						_, d.N = n.Diff(sc)
					}
				}
			}
		}
		for _, it := range c.ivs {
			if it.State == InterventionReady && strings.EqualFold(it.Target, w.Version) {
				d.DueAt = it.DueAt
			}
		}
		if w.Note == "" || d.Days >= 7 || c.isSoon(d.DueAt) { // se c'è scritto perché aspetta, si dice solo quando diventa lunga
			d.Urgent = c.isSoon(d.DueAt)
			c.out = append(c.out, d)
		}
	}
}

func (c *decisionCollector) branches() {
	var blocked, neverRan, ready []devboard.Attention
	rows, _, _ := c.b.DevBranches(c.now, c.staleDays)
	for _, r := range rows {
		a := r.Attention
		if a == nil {
			continue
		}
		switch a.Code {
		case "hotfix", "unmerged", "failed", "new_vulns", "never_scanned":
			c.branchDecision(r, a)
		case "blocked":
			blocked = append(blocked, *a)
		case "never_ran":
			if r.Origin == "bot" {
				neverRan = append(neverRan, *a)
			}
		case "ready":
			ready = append(ready, *a)
		}
	}
	for code, l := range map[string][]devboard.Attention{"blocked": blocked, "never_ran": neverRan, "ready": ready} {
		if len(l) == 0 {
			continue
		}
		d := Decision{Code: code, N: len(l), Panel: "development"}
		for _, a := range l {
			d.Days, d.Count = max(d.Days, a.Days), d.Count+a.N
		}
		if len(l) == 1 {
			d.Update = l[0].Update
		}
		c.out = append(c.out, d)
	}
}

// branchDecision traduce un ramo che merita attenzione, una decisione per ramo.
func (c *decisionCollector) branchDecision(r devboard.DevBranch, a *devboard.Attention) {
	at := r.LastAt
	if r.Pipeline.At != nil {
		at = *r.Pipeline.At
	}
	switch a.Code {
	case "hotfix":
		// Se c'è un rilascio in arrivo che non la contiene, va detto prima che esca.
		urgent := false
		for _, g := range c.groups {
			for _, m := range g.Missing {
				urgent = urgent || m.Code == "hotfix" && slices.Contains(m.Names, c.b.Name)
			}
		}
		c.out = append(c.out, Decision{Code: "hotfix", Name: r.Ref, Version: a.Name, Urgent: urgent, Panel: "development", Branch: r.Ref, URL: r.URL})
	case "unmerged":
		c.out = append(c.out, Decision{Code: "unmerged", Name: r.Ref, Version: a.Name, N: a.N, Panel: "development", Branch: r.Ref, URL: r.URL})
	case "failed":
		if r.Lasting {
			c.out = append(c.out, Decision{Code: "failed", Name: a.Name, Branch: r.Ref, Days: a.Days, Since: &at, Action: "rerun", Panel: "development", URL: r.URL})
		}
	case "new_vulns":
		c.out = append(c.out, Decision{Code: "new_vulns", Name: r.Ref, N: a.N, Branch: r.Ref, Panel: "development", URL: r.URL})
	case "never_scanned":
		c.out = append(c.out, Decision{Code: "never_scanned", Branch: r.Ref, Action: "rescan", Panel: "development"})
	}
}

// preparedReleases segnala i rilasci preparati a cui manca qualcosa. Uno solo già detto come «approvato e non installato» non si ripete.
func (c *decisionCollector) preparedReleases() {
	for _, g := range c.groups {
		if g.Done || !slices.ContainsFunc(g.Components, func(rc release.RelComponent) bool { return rc.ServiceID == c.b.ID }) {
			continue
		}
		if slices.ContainsFunc(g.Components, func(rc release.RelComponent) bool { return len(rc.Waiting) > 0 }) {
			continue
		}
		// Una versione solo pubblicata, senza change e senza niente da firmare, non chiede una decisione.
		if g.Change == "" && !slices.ContainsFunc(g.Components, func(rc release.RelComponent) bool { return rc.State != "published" }) {
			continue
		}
		closes := 0
		if g.Before != nil {
			closes = max(0, *g.Before-*g.After)
		}
		at := g.At
		c.out = append(c.out, Decision{Code: "release", Name: g.Title, N: len(g.Missing), Count: closes, Since: &at, PlannedAt: g.PlannedFor, Panel: "releases", Release: g.Key})
	}
}

// neverScanned segnala ciò che gira e non è mai stato analizzato.
func (c *decisionCollector) neverScanned() {
	b := c.b
	for _, r := range b.Running {
		if b.Scan(r.Version) == nil && (r.Production || len(b.Running) == 1) {
			c.out = append(c.out, Decision{Code: "never_scanned", Env: r.Env, Version: r.Version, Action: "rescan", Panel: "environments"})
			break
		}
	}
}

// loadHealth è la salute delle installazioni attive, per servizio e ambiente.
func loadHealth(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := remedysql.New(tx).InstallationHealth(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Health
	}
	return out, nil
}

// TemporaryEnvs elenca gli ambienti temporanei dei servizi della lavagna, dal più recente. Segna come
// dimenticato quello il cui ramo è chiuso o cancellato, o la cui scadenza è passata.
func (s *Service) TemporaryEnvs(ctx context.Context, tx pgx.Tx, board []*devboard.BoardService) ([]devboard.TemporaryEnv, error) {
	by := map[string]*devboard.BoardService{}
	ids := []string{}
	for _, b := range board {
		by[b.ID] = b
		ids = append(ids, b.ID)
	}
	rows, err := remedysql.New(tx).TemporaryEnvironments(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]devboard.TemporaryEnv, 0, len(rows))
	now := s.NowUTC()
	for _, r := range rows {
		b := by[r.ServiceID]
		x := devboard.TemporaryEnv{ID: r.ID, Name: r.Name, ServiceID: r.ServiceID, Service: b.Name, AppRef: b.AppRef, Version: r.Version, Branch: r.Branch, BranchEnd: r.BranchState,
			LastAt: r.StartedAt, ExpiresAt: r.ExpiresAt}
		switch {
		case x.BranchEnd == "merged" || x.BranchEnd == "closed" || x.BranchEnd == "deleted":
			x.Forgotten = "branch"
		case x.ExpiresAt != nil && x.ExpiresAt.Before(now):
			x.Forgotten = "expired"
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, c devboard.TemporaryEnv) int { return c.LastAt.Compare(a.LastAt) })
	return out, nil
}
