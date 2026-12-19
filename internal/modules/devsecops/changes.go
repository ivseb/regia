package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Cosa cambia in un'applicazione per una versione, per la regressione per rischio
// (docs/development/test-management.md «Regressione per rischio»). Per ogni servizio
// dell'applicazione:
//   - se c'è un rilascio con quella versione, la finestra è quella del rilascio (releaseWindow);
//   - altrimenti il lavoro non ancora in produzione: i commit dopo l'ultimo deploy (o rilascio)
//     di produzione riuscito, fino ad adesso.
//
// Elementi: quelli con commit nella finestra. File: quelli cambiati dai commit della finestra,
// con il numero di commit che li toccano.

// Basi della finestra.
const (
	ChangesRelease    = "release"    // la finestra del rilascio con quella versione
	ChangesUnreleased = "unreleased" // dopo l'ultimo rilascio in produzione
)

// ServiceChanges è la finestra di un servizio.
type ServiceChanges struct {
	ServiceID string     `json:"service_id"`
	Service   string     `json:"service"`
	Basis     string     `json:"basis"`
	From      *time.Time `json:"from"`
	To        time.Time  `json:"to"`
	Commits   int        `json:"commits"`
}

// AppChanges è ciò che cambia nell'applicazione.
type AppChanges struct {
	Services []ServiceChanges `json:"services"`
	// Elements: id degli elementi con commit nelle finestre (non filtrati per visibilità).
	Elements []string `json:"-"`
	// Files: percorso → commit delle finestre che lo cambiano.
	Files map[string]int `json:"-"`
}

const maxChangedElements = 1000

// ChangesOf calcola le finestre dei servizi dell'applicazione appID per la versione indicata
// (vuota: solo il lavoro non ancora in produzione).
func (s *Service) ChangesOf(ctx context.Context, tx pgx.Tx, appID, version string, now time.Time) (*AppChanges, error) {
	out := &AppChanges{Services: []ServiceChanges{}, Files: map[string]int{}}
	rows, err := tx.Query(ctx, `select id::text, name from application_release_services where archived_at is null and application_element_id = $1 order by name`, appID)
	if err != nil {
		return nil, err
	}
	var svcs []ServiceChanges
	for rows.Next() {
		var sc ServiceChanges
		if err := rows.Scan(&sc.ServiceID, &sc.Service); err != nil {
			rows.Close()
			return nil, err
		}
		svcs = append(svcs, sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, sc := range svcs {
		var relID string
		err := pgx.ErrNoRows
		if version != "" {
			err = tx.QueryRow(ctx, `select id::text from releases where service_id = $1 and lower(version) = lower($2) order by released_at desc limit 1`,
				sc.ServiceID, version).Scan(&relID)
		}
		switch {
		case err == nil:
			_, w, werr := releaseWindow(ctx, tx, relID)
			if werr != nil {
				return nil, werr
			}
			sc.Basis, sc.From, sc.To = ChangesRelease, w.From, w.To
		case errors.Is(err, pgx.ErrNoRows):
			var last *time.Time
			if err := tx.QueryRow(ctx, `select max(x.at) from (
					select d.started_at as at from deployments d
					join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id and en.is_production
					where d.service_id = $1 and d.status = 'succeeded'
					union all
					select r.released_at from releases r
					join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id and en.is_production
					where r.service_id = $1) x`, sc.ServiceID).Scan(&last); err != nil {
				return nil, err
			}
			sc.Basis, sc.From, sc.To = ChangesUnreleased, last, now.UTC()
		default:
			return nil, err
		}
		var from any
		if sc.From != nil {
			from = *sc.From
		}
		if err := tx.QueryRow(ctx, `select count(distinct sha) from element_commits where service_id = $1
			and ($2::timestamptz is null or committed_at > $2) and committed_at <= $3`, sc.ServiceID, from, sc.To).Scan(&sc.Commits); err != nil {
			return nil, err
		}
		els, err := tx.Query(ctx, `select distinct element_id::text from element_commits where service_id = $1
			and ($2::timestamptz is null or committed_at > $2) and committed_at <= $3 limit $4`, sc.ServiceID, from, sc.To, maxChangedElements)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(els, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out.Elements = append(out.Elements, id)
			}
		}
		fr, err := tx.Query(ctx, `select f.path, count(distinct f.sha)::int from element_commit_files f
			where f.service_id = $1 and f.sha in (select sha from element_commits where service_id = $1
				and ($2::timestamptz is null or committed_at > $2) and committed_at <= $3)
			group by f.path order by 2 desc, 1 limit 2000`, sc.ServiceID, from, sc.To)
		if err != nil {
			return nil, err
		}
		for fr.Next() {
			var p string
			var n int
			if err := fr.Scan(&p, &n); err != nil {
				fr.Close()
				return nil, err
			}
			out.Files[p] += n
		}
		fr.Close()
		if err := fr.Err(); err != nil {
			return nil, err
		}
		out.Services = append(out.Services, sc)
	}
	return out, nil
}
