package devsecops

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
func (s *Service) DecisionsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter) (*DecisionList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	board, _, err := s.loadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	groups, err := s.relGroups(ctx, tx, board)
	if err != nil {
		return nil, err
	}
	iv, err := s.interventions(ctx, tx, actor, InterventionFilter{MatrixFilter: fl}, board, groups)
	if err != nil {
		return nil, err
	}
	temps, err := s.temporaryEnvs(ctx, tx, board)
	if err != nil {
		return nil, err
	}
	health, err := loadHealth(ctx, tx)
	if err != nil {
		return nil, err
	}
	days, err := branchStaleDays(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := &DecisionList{Items: []Decision{}, SoonDays: decisionSoonDays}
	by := map[string][]Intervention{}
	for _, it := range iv.Items {
		by[it.ServiceID] = append(by[it.ServiceID], it)
	}
	products := map[string]bool{}
	for _, b := range board {
		products[b.product()] = true
		ds := b.decisions(now, days, by[b.ID], groups)
		for _, r := range b.Running {
			if health[b.ID+"|"+r.EnvID] == "degraded" {
				ds = append(ds, Decision{Code: "degraded", Env: r.Env, Version: r.Version, Urgent: r.Production, Panel: "environments"})
			}
		}
		for _, t := range temps {
			if t.ServiceID == b.ID && t.Forgotten != "" {
				at := t.LastAt
				ds = append(ds, Decision{Code: "temporary", Name: t.Name, Days: daysSince(now, at), Since: &at, Action: "remove_environment", Panel: "environments", EnvID: t.ID, Branch: t.Branch})
			}
		}
		for i := range ds {
			d := &ds[i]
			d.ServiceID, d.Service, d.AppRef, d.App, d.Origin, d.Team, d.Supplier = b.ID, b.Name, b.AppRef, b.App, b.Origin, b.Team, b.Supplier
			d.ID = b.ID + "|" + d.Code + "|" + d.Name + "|" + d.Version + "|" + d.Env + "|" + d.Finding
		}
		out.Items = append(out.Items, ds...)
	}
	// Un rilascio con più componenti è una cosa sola da decidere.
	seen := map[string]bool{}
	out.Items = slices.DeleteFunc(out.Items, func(d Decision) bool {
		if d.Code != "release" {
			return false
		}
		dup := seen[d.Release]
		seen[d.Release] = true
		return dup
	})
	asks := map[string]bool{}
	for _, d := range out.Items {
		asks[productKey(d.AppRef, d.ServiceID)] = true
	}
	out.Products, out.Total = len(asks), len(products)
	slices.SortStableFunc(out.Items, func(a, c Decision) int {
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
	return out, nil
}

var decisionRank = map[string]int{"kev": 0, "secret": 1, "degraded": 2, "late_release": 3, "due": 4, "waiting": 5, "hotfix": 6, "vendor": 7, "release": 8, "failed": 9,
	"blocked": 10, "never_ran": 11, "ready": 12, "new_vulns": 13, "rebuild": 14, "updates": 15, "unmerged": 16, "never_scanned": 17, "temporary": 18}

func productKey(ref *string, service string) string {
	if ref != nil {
		return *ref
	}
	return service
}

func (b *boardService) product() string { return productKey(b.AppRef, b.ID) }

// decisions sono le cose da decidere di un servizio.
func (b *boardService) decisions(now time.Time, staleDays int, ivs []Intervention, groups []RelGroup) []Decision {
	out := []Decision{}
	soon := now.AddDate(0, 0, decisionSoonDays)
	isSoon := func(t *time.Time) bool { return t != nil && t.Before(soon) }
	group := func(key string) *RelGroup {
		for i := range groups {
			if groups[i].Key == key {
				return &groups[i]
			}
		}
		return nil
	}

	// Vulnerabilità. Un solo rigo per ciò che si fa in una volta: gli aggiornamenti di un servizio stanno insieme.
	var libs, dues []Intervention
	waitingSaid := map[string]bool{}
	for _, it := range ivs {
		switch {
		case it.State == InterventionReady:
			// Corretta, ma la scadenza arriva prima che la versione esca.
			if it.DueAt == nil || !isSoon(it.DueAt) {
				continue
			}
			g := group(it.Release)
			if g != nil && g.PlannedFor != nil && g.PlannedFor.After(*it.DueAt) {
				out = append(out, Decision{Code: "late_release", N: it.Count, Critical: it.Critical, High: it.High, Version: it.Target, DueAt: it.DueAt, PlannedAt: g.PlannedFor,
					Urgent: true, Panel: "releases", Release: it.Release, Name: g.Title})
			}
			waitingSaid[it.Target] = true
		case it.State != InterventionTodo:
		case it.Kind == "secret":
			d := Decision{Code: "secret", Name: it.Title, DueAt: it.DueAt, Urgent: true, Action: "assign", Panel: "vulnerabilities", Finding: it.ID}
			if !it.InProgress {
				out = append(out, d)
			}
		case it.Kind == "code" || it.Kind == "config" || it.Kind == "license":
			if isSoon(it.DueAt) && !it.InProgress {
				dues = append(dues, it)
			}
		case it.Kind == "vendor":
			code := "vendor"
			if it.KEV {
				code = "kev"
			} else if it.Target == "" && !isSoon(it.DueAt) {
				continue // nessuna versione nuova da installare: si tiene d'occhio
			}
			d := Decision{Code: code, N: it.Count, Critical: it.Critical, High: it.High, Version: it.Target, Current: it.Current, DueAt: it.DueAt, Urgent: it.KEV || isSoon(it.DueAt), Panel: "vulnerabilities"}
			if it.Update != nil && it.Update.State == "pending_approval" {
				d.Action, d.Update = "renovate", it.Update.ID
			} else if it.Update != nil {
				d.URL = it.Update.URL
			}
			out = append(out, d)
		case it.Kind == RemedyImage:
			out = append(out, Decision{Code: "rebuild", N: it.Count, Critical: it.Critical, High: it.High, DueAt: it.DueAt, Urgent: it.KEV || isSoon(it.DueAt), Action: "rebuild_image", Panel: "vulnerabilities"})
		default:
			libs = append(libs, it)
		}
	}
	merge := func(code string, l []Intervention) {
		if len(l) == 0 {
			return
		}
		d := Decision{Code: code, N: len(l), Panel: "vulnerabilities"}
		for _, it := range l {
			d.Count, d.Critical, d.High = d.Count+it.Count, d.Critical+it.Critical, d.High+it.High
			if it.DueAt != nil && (d.DueAt == nil || it.DueAt.Before(*d.DueAt)) {
				d.DueAt = it.DueAt
			}
			d.Urgent = d.Urgent || it.KEV || isSoon(it.DueAt)
		}
		if len(l) == 1 {
			it := l[0]
			d.Name, d.Current, d.Version = it.Package, it.Current, it.Target
			if it.Title != "" {
				d.Name, d.Finding = it.Title, it.ID
			}
			if it.Update != nil && it.Update.State == "pending_approval" {
				d.Action, d.Update = "renovate", it.Update.ID
			} else if it.Update != nil {
				d.URL = it.Update.URL
			}
		}
		out = append(out, d)
	}
	// Le librerie contano se c'è qualcosa di critico o alto, o una scadenza: le altre restano nel pannello.
	libs = slices.DeleteFunc(libs, func(it Intervention) bool {
		return it.InProgress || it.Critical+it.High == 0 && !isSoon(it.DueAt) && !it.KEV || it.Update != nil && it.Update.State == "open"
	})
	merge("updates", libs)
	merge("due", dues)

	// Approvata e non installata.
	for _, w := range b.Waiting {
		if !w.Production {
			continue
		}
		d := Decision{Code: "waiting", Version: w.Version, Env: w.Env, Name: w.Note, Days: daysSince(now, w.At), Since: &w.At, Panel: "environments"}
		for _, r := range b.Running {
			if r.EnvID == w.EnvID {
				d.Current = r.Version
				if sc := b.scan(r.Version); sc != nil {
					d.Critical, d.High = sc.Critical, sc.High
					if n := b.scan(w.Version); n != nil {
						_, d.N = n.diff(sc)
					}
				}
			}
		}
		for _, it := range ivs {
			if it.State == InterventionReady && strings.EqualFold(it.Target, w.Version) {
				d.DueAt = it.DueAt
			}
		}
		if w.Note == "" || d.Days >= 7 || isSoon(d.DueAt) { // se c'è scritto perché aspetta, si dice solo quando diventa lunga
			d.Urgent = isSoon(d.DueAt)
			out = append(out, d)
		}
	}

	// Rami.
	var blocked, neverRan, ready []Attention
	rows, _, _ := b.devBranches(now, staleDays)
	for _, r := range rows {
		a := r.Attention
		if a == nil {
			continue
		}
		at := r.LastAt
		if r.Pipeline.At != nil {
			at = *r.Pipeline.At
		}
		switch a.Code {
		case "hotfix":
			// Se c'è un rilascio in arrivo che non la contiene, va detto prima che esca.
			urgent := false
			for _, g := range groups {
				for _, m := range g.Missing {
					urgent = urgent || m.Code == "hotfix" && slices.Contains(m.Names, b.Name)
				}
			}
			out = append(out, Decision{Code: "hotfix", Name: r.Ref, Version: a.Name, Urgent: urgent, Panel: "development", Branch: r.Ref, URL: r.URL})
		case "unmerged":
			out = append(out, Decision{Code: "unmerged", Name: r.Ref, Version: a.Name, N: a.N, Panel: "development", Branch: r.Ref, URL: r.URL})
		case "failed":
			if r.Lasting {
				out = append(out, Decision{Code: "failed", Name: a.Name, Branch: r.Ref, Days: a.Days, Since: &at, Action: "rerun", Panel: "development", URL: r.URL})
			}
		case "new_vulns":
			out = append(out, Decision{Code: "new_vulns", Name: r.Ref, N: a.N, Branch: r.Ref, Panel: "development", URL: r.URL})
		case "blocked":
			blocked = append(blocked, *a)
		case "never_ran":
			if r.Origin == "bot" {
				neverRan = append(neverRan, *a)
			}
		case "ready":
			ready = append(ready, *a)
		case "never_scanned":
			out = append(out, Decision{Code: "never_scanned", Branch: r.Ref, Action: "rescan", Panel: "development"})
		}
	}
	for code, l := range map[string][]Attention{"blocked": blocked, "never_ran": neverRan, "ready": ready} {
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
		out = append(out, d)
	}

	// Rilasci preparati a cui manca qualcosa. Uno solo già detto come «approvato e non installato» non si ripete.
	for _, g := range groups {
		if g.Done || !slices.ContainsFunc(g.Components, func(c RelComponent) bool { return c.ServiceID == b.ID }) {
			continue
		}
		if slices.ContainsFunc(g.Components, func(c RelComponent) bool { return len(c.Waiting) > 0 }) {
			continue
		}
		// Una versione solo pubblicata, senza change e senza niente da firmare, non chiede una decisione.
		if g.Change == "" && !slices.ContainsFunc(g.Components, func(c RelComponent) bool { return c.State != "published" }) {
			continue
		}
		closes := 0
		if g.Before != nil {
			closes = max(0, *g.Before-*g.After)
		}
		at := g.At
		out = append(out, Decision{Code: "release", Name: g.Title, N: len(g.Missing), Count: closes, Since: &at, PlannedAt: g.PlannedFor, Panel: "releases", Release: g.Key})
	}

	// Ciò che gira e non è mai stato analizzato.
	for _, r := range b.Running {
		if b.scan(r.Version) == nil && (r.Production || len(b.Running) == 1) {
			out = append(out, Decision{Code: "never_scanned", Env: r.Env, Version: r.Version, Action: "rescan", Panel: "environments"})
			break
		}
	}
	return out
}

// loadHealth è la salute delle installazioni attive, per servizio e ambiente.
func loadHealth(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, "select service_id::text || '|' || environment_id::text, health from installations where retired_at is null and health <> ''")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var k, v string
	_, err = pgx.ForEachRow(rows, []any{&k, &v}, func() error { out[k] = v; return nil })
	return out, err
}

// TemporaryEnv è un ambiente temporaneo: nasce da un ramo e si spegne. Non conta nei numeri degli ambienti.
type TemporaryEnv struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	ServiceID string     `json:"service_id"`
	Service   string     `json:"service"`
	AppRef    *string    `json:"application_ref"`
	Version   string     `json:"version"`
	Branch    string     `json:"branch"`
	BranchEnd string     `json:"branch_state"` // open, merged, closed, deleted; vuoto: non si sa
	LastAt    time.Time  `json:"last_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	// Forgotten: perché non serve più (branch: il ramo è chiuso; expired: la scadenza è passata); vuoto se serve.
	Forgotten string `json:"forgotten"`
}

func (s *Service) temporaryEnvs(ctx context.Context, tx pgx.Tx, board []*boardService) ([]TemporaryEnv, error) {
	by := map[string]*boardService{}
	ids := []string{}
	for _, b := range board {
		by[b.ID] = b
		ids = append(ids, b.ID)
	}
	rows, err := tx.Query(ctx, `select distinct on (e.id, d.service_id) e.id::text, e.name, d.service_id::text, d.version, e.branch, d.started_at, e.expires_at,
			coalesce((select b.state from branches b where b.service_id = d.service_id and b.ref = e.branch), '')
		from environments e join deployments_live d on d.tenant_id = e.tenant_id and d.environment_id = e.id
		where e.temporary and d.service_id = any($1::uuid[]) and d.status in ('succeeded', 'running')
		order by e.id, d.service_id, d.started_at desc`, ids)
	if err != nil {
		return nil, err
	}
	out := []TemporaryEnv{}
	now := s.now()
	var t TemporaryEnv
	_, err = pgx.ForEachRow(rows, []any{&t.ID, &t.Name, &t.ServiceID, &t.Version, &t.Branch, &t.LastAt, &t.ExpiresAt, &t.BranchEnd}, func() error {
		x := t
		b := by[x.ServiceID]
		x.Service, x.AppRef, x.Forgotten = b.Name, b.AppRef, ""
		switch {
		case x.BranchEnd == "merged" || x.BranchEnd == "closed" || x.BranchEnd == "deleted":
			x.Forgotten = "branch"
		case x.ExpiresAt != nil && x.ExpiresAt.Before(now):
			x.Forgotten = "expired"
		}
		out = append(out, x)
		return nil
	})
	slices.SortStableFunc(out, func(a, c TemporaryEnv) int { return c.LastAt.Compare(a.LastAt) })
	return out, err
}
