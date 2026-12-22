package pipeline

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Collegamento commit → elemento (tabella element_commits). I connettori consegnano i
// commit che citano una chiave («HL-12»); qui si tengono solo le coppie per cui esiste uno
// spazio con quella chiave e un elemento con quel numero, non cancellato.

const (
	maxCommitTitle  = 200
	maxCommitAuthor = 120
)

// commitPullRequest porta il numero di pull request (scritto dal connettore) nel tipo della colonna; zero vale «nessuna».
func commitPullRequest(n int) (*int32, error) {
	if n <= 0 {
		return nil, nil
	}
	v, err := sqlval.Int32(n)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// IngestCommits salva i collegamenti dei commit con gli elementi citati. Idempotente: la
// stessa coppia elemento+sha si registra una volta. Restituisce i collegamenti nuovi.
func (s *Service) IngestCommits(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc contract.Service, commits []contract.Commit) (int, error) {
	if len(commits) == 0 {
		return 0, nil
	}
	name := core.Clip(svc.Name, 200)
	if name == "" {
		name = core.Clip(svc.Repository, 200)
	}
	q := pipelinesql.New(tx)
	serviceID, err := q.ServiceIDByName(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil // servizio non (ancora) registrato: niente da legare
		}
		return 0, err
	}
	ing := &commitIngest{s: s, tx: tx, actor: actor, q: q, serviceID: serviceID, repo: core.Clip(svc.Repository, 300),
		elements: map[contract.ElementRef]commitTarget{}, closing: map[string]bool{}}
	for _, c := range commits {
		if err := ing.commit(ctx, c); err != nil {
			return ing.n, err
		}
	}
	return ing.n, nil
}

type commitTarget struct{ id, space string }

// commitIngest tiene lo stato di una lettura di commit: l'elemento cercato per ogni chiave, la chiusura per spazio e i
// collegamenti nuovi contati finora.
type commitIngest struct {
	s         *Service
	tx        pgx.Tx
	actor     engine.Actor
	q         *pipelinesql.Queries
	serviceID string
	repo      string
	elements  map[contract.ElementRef]commitTarget // chiave → elemento (id "" = non esiste)
	closing   map[string]bool                      // spazio → chiusura con le parole chiave accesa
	n         int
}

// commit lega un commit agli elementi che cita e ne conserva i file cambiati.
func (ing *commitIngest) commit(ctx context.Context, c contract.Commit) error {
	sha := strings.ToLower(strings.TrimSpace(c.SHA))
	if sha == "" || c.At.IsZero() {
		return nil
	}
	linked := false
	closes := map[contract.ElementRef]contract.CloseKey{}
	for _, ck := range contract.CloseKeys(c.Message) {
		closes[ck.Ref] = ck
	}
	for _, ref := range contract.CommitKeys(c.Message, c.Branch) {
		ok, err := ing.link(ctx, c, sha, ref, closes)
		if err != nil {
			return err
		}
		if ok {
			linked = true
		}
	}
	// I file cambiati si conservano solo per i commit legati ad almeno un elemento.
	if linked && len(c.Files) > 0 {
		if err := saveCommitFiles(ctx, ing.tx, ing.serviceID, core.Clip(sha, 64), c.Files); err != nil {
			return err
		}
	}
	return nil
}

// link lega il commit all'elemento di una chiave; dice se l'elemento esiste.
func (ing *commitIngest) link(ctx context.Context, c contract.Commit, sha string, ref contract.ElementRef, closes map[contract.ElementRef]contract.CloseKey) (bool, error) {
	tg, seen := ing.elements[ref]
	if !seen {
		// Chiave di oggi o di prima della rinumerazione (alias): i commit vecchi restano collegati.
		row, err := ing.q.CommitElementByKey(ctx, ref.String())
		tg.id, tg.space = row.ID, row.SpaceID
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		ing.elements[ref] = tg
	}
	id := tg.id
	if id == "" {
		return false, nil
	}
	source := c.Source
	if source != "pull_request" {
		source = "commit"
	}
	pr, err := commitPullRequest(c.PRNumber)
	if err != nil {
		return true, err
	}
	added, err := ing.q.ElementCommitAdd(ctx, pipelinesql.ElementCommitAddParams{ID: db.NewID(), ElementID: id, ServiceID: ing.serviceID, Repository: ing.repo,
		Sha: core.Clip(sha, 64), Title: contract.CommitTitle(c.Message, maxCommitTitle), Author: core.Clip(c.Author, maxCommitAuthor), CommittedAt: c.At.UTC(),
		Url: core.Clip(vulns.CleanURL(c.URL), 500), Source: source, PrNumber: pr})
	if err != nil {
		return true, err
	}
	ing.n += int(added)
	// Chiusura con le parole chiave: solo per un collegamento nuovo (una rilettura non
	// richiude un elemento riaperto a mano).
	if ck, ok := closes[ref]; ok && added == 1 {
		if err := ing.closeByKeyword(ctx, c, sha, tg, ck); err != nil {
			return true, err
		}
	}
	return true, nil
}

// closeByKeyword chiude l'elemento se lo spazio ha la chiusura con le parole chiave accesa.
func (ing *commitIngest) closeByKeyword(ctx context.Context, c contract.Commit, sha string, tg commitTarget, ck contract.CloseKey) error {
	on, seen := ing.closing[tg.space]
	if !seen {
		var err error
		if on, err = vulns.CloseEnabled(ctx, ing.tx, tg.space); err != nil {
			return err
		}
		ing.closing[tg.space] = on
	}
	if on {
		return ing.s.CloseByCommit(ctx, ing.tx, ing.actor, tg.id, c, sha, ck)
	}
	return nil
}

// saveCommitFiles conserva i file cambiati di un commit (percorso, stato, righe; mai il
// contenuto), al massimo contract.MaxCommitFiles. Idempotente: un file già visto resta com'era.
func saveCommitFiles(ctx context.Context, tx pgx.Tx, serviceID, sha string, files []contract.CommitFile) error {
	var paths, states []string
	var adds, dels []*int32
	seen := map[string]bool{}
	for _, f := range files {
		p := core.Clip(strings.TrimSpace(f.Path), 1000)
		if p == "" || seen[p] {
			continue
		}
		if len(paths) >= contract.MaxCommitFiles {
			break
		}
		seen[p] = true
		paths = append(paths, p)
		states = append(states, fileStatus(f.Status))
		adds, dels = append(adds, lines(f.Additions)), append(dels, lines(f.Deletions))
	}
	if len(paths) == 0 {
		return nil
	}
	// Testuale: additions e deletions sono elenchi con valori nulli, che un parametro tipizzato (int[]) non può portare.
	_, err := tx.Exec(ctx, `insert into element_commit_files (tenant_id, service_id, sha, path, status, additions, deletions)
		select app_tenant(), $1, $2, p, s, a, d from unnest($3::text[], $4::text[], $5::int[], $6::int[]) as u(p, s, a, d)
		on conflict do nothing`, serviceID, sha, paths, states, adds, dels)
	return err
}

// fileStatus normalizza lo stato del file (GitHub: added, removed, modified, renamed, copied,
// changed, unchanged; Gitea: added, modified, deleted, renamed).
func fileStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "added", "copied":
		return "added"
	case "removed", "deleted":
		return "removed"
	case "renamed":
		return "renamed"
	}
	return "modified"
}

func lines(n *int) *int32 {
	if n == nil || *n < 0 {
		return nil
	}
	v := int32(min(*n, 1<<30))
	return &v
}

// RecomputeDoraIfEmpty ricalcola le metriche DORA se non ce n'è ancora nessuna (la prima
// sincronizzazione di un connettore: altrimenti la pagina resterebbe vuota fino al prossimo
// giro orario).
func (s *Service) RecomputeDoraIfEmpty(ctx context.Context, tx pgx.Tx) (bool, error) {
	found, err := pipelinesql.New(tx).DoraPointsExist(ctx)
	if err != nil {
		return false, err
	}
	if found {
		return false, nil
	}
	if _, err := s.RecomputeDora(ctx, tx, true); err != nil {
		return false, err
	}
	return true, nil
}

// ---------------------------------------------------------------------------
// Lettura per la scheda dell'elemento

// ElementCommit è un commit legato a un elemento.
type ElementCommit struct {
	SHA         string    `json:"sha"`
	Title       string    `json:"title"`
	Author      string    `json:"author"`
	At          time.Time `json:"at"`
	Repository  string    `json:"repository"`
	URL         string    `json:"url"`
	Source      string    `json:"source"`
	PullRequest *int      `json:"pr_number"`
	Service     string    `json:"service"`
}

// CommitRelease è il rilascio in produzione che contiene i commit di un elemento.
type CommitRelease struct {
	Service  string    `json:"service"`
	Version  string    `json:"version"`
	At       time.Time `json:"at"`
	LeadDays float64   `json:"lead_days"`
	// ReleaseID: il rilascio registrato di quella versione (per la pagina del rilascio).
	ReleaseID *string `json:"release_id"`
}

// ElementCommits è la risposta di GET /api/v1/elements/{key}/commits.
type ElementCommits struct {
	Commits []ElementCommit `json:"commits"`
	// Release: il rilascio in produzione che completa l'elemento (per ogni servizio con commit,
	// il primo successivo all'ultimo commit; si mostra il più recente). Assente se non ancora.
	Release *CommitRelease `json:"release"`
	// FirstAt: data del primo commit dell'elemento (inizio del lead time dell'elemento).
	FirstAt *time.Time `json:"first_at"`
}

// ElementCommitsOf elenca i commit legati a un elemento (il chiamante ha già verificato che
// l'elemento sia visibile) e il rilascio che li contiene.
func (s *Service) ElementCommitsOf(ctx context.Context, tx pgx.Tx, elementID string) (*ElementCommits, error) {
	out := &ElementCommits{Commits: []ElementCommit{}}
	rows, err := pipelinesql.New(tx).ElementCommitsList(ctx, elementID)
	if err != nil {
		return nil, err
	}
	var first time.Time
	for _, r := range rows {
		c := ElementCommit{SHA: r.Sha, Title: r.Title, Author: r.Author, At: r.CommittedAt.UTC(), Repository: r.Repository, URL: r.Url, Source: r.Source, Service: r.Name}
		if r.PrNumber != nil {
			n := int(*r.PrNumber)
			c.PullRequest = &n
		}
		if first.IsZero() || c.At.Before(first) {
			first = c.At
		}
		out.Commits = append(out.Commits, c)
	}
	if len(out.Commits) == 0 {
		return out, nil
	}
	out.FirstAt = &first
	// In produzione quando ogni servizio con commit ha un deploy (o rilascio) di produzione
	// successivo all'ultimo commit su quel servizio: si mostra quello che entra per ultimo.
	prod, err := ProductionOf(ctx, tx, []string{elementID})
	if err != nil {
		return nil, err
	}
	p := prod[elementID]
	if p == nil || !p.InProduction || p.At == nil {
		return out, nil
	}
	rel := CommitRelease{Service: p.Service, Version: p.Version, At: *p.At, ReleaseID: p.ReleaseID}
	rel.LeadDays = rel.At.Sub(first).Hours() / 24
	if rel.LeadDays < 0 {
		rel.LeadDays = 0
	}
	out.Release = &rel
	return out, nil
}

// RecomputeReport dice quanto è stato calcolato.
type RecomputeReport struct {
	Points  int       `json:"points"`
	Deploys int       `json:"deploys"`
	Incidnt int       `json:"incidents"`
	At      time.Time `json:"at"`
}

// ---------------------------------------------------------------------------
// «In produzione dal…»

// ElementProduction dice se un elemento con commit è in produzione.
type ElementProduction struct {
	InProduction bool       `json:"in_production"`
	At           *time.Time `json:"at"`         // ingresso in produzione (il più recente fra i servizi)
	Version      string     `json:"version"`    // versione del servizio che entra per ultimo
	Service      string     `json:"service"`    // quel servizio
	ReleaseID    *string    `json:"release_id"` // il rilascio di quella versione, se registrato
	FirstAt      time.Time  `json:"first_at"`   // primo commit
	LastAt       time.Time  `json:"last_at"`    // ultimo commit
	// Pending: i servizi con commit non ancora in produzione.
	Pending []string `json:"pending"`
}

// ProductionOf calcola lo stato di produzione degli elementi indicati che hanno commit (gli
// altri mancano dalla mappa).
func ProductionOf(ctx context.Context, tx pgx.Tx, ids []string) (map[string]*ElementProduction, error) {
	out := map[string]*ElementProduction{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := releasesql.New(tx).ElementProductionRows(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		first, last, at := r.FirstAt, r.LastAt, r.At
		p := out[r.ElementID]
		if p == nil {
			p = &ElementProduction{InProduction: true, FirstAt: first.UTC(), LastAt: last.UTC(), Pending: []string{}}
			out[r.ElementID] = p
		}
		if first.Before(p.FirstAt) {
			p.FirstAt = first.UTC()
		}
		if last.After(p.LastAt) {
			p.LastAt = last.UTC()
		}
		if at == nil {
			p.Pending = append(p.Pending, r.Name)
			continue
		}
		if p.At == nil || at.After(*p.At) {
			t := at.UTC()
			p.At, p.Service, p.ReleaseID = &t, r.Name, r.ReleaseID
			p.Version = sqlval.Deref(r.Version)
		}
	}
	for _, p := range out {
		if len(p.Pending) > 0 {
			p.InProduction = false
		}
	}
	return out, nil
}
