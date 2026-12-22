package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/releasesql"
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
	q := releasesql.New(tx)
	services, err := q.ApplicationActiveServices(ctx, appID)
	if err != nil {
		return nil, err
	}
	svcs := make([]ServiceChanges, len(services))
	for i, sv := range services {
		svcs[i] = ServiceChanges{ServiceID: sv.ID, Service: sv.Name}
	}
	seen := map[string]bool{}
	for _, sc := range svcs {
		var relID string
		err := pgx.ErrNoRows
		if version != "" {
			relID, err = q.LatestReleaseOfVersion(ctx, releasesql.LatestReleaseOfVersionParams{ServiceID: sc.ServiceID, Version: version})
		}
		switch {
		case err == nil:
			_, w, werr := releaseWindow(ctx, tx, relID)
			if werr != nil {
				return nil, werr
			}
			sc.Basis, sc.From, sc.To = ChangesRelease, w.From, w.To
		case errors.Is(err, pgx.ErrNoRows):
			last, err := q.LastProductionAt(ctx, sc.ServiceID)
			if err != nil {
				return nil, err
			}
			sc.Basis, sc.From, sc.To = ChangesUnreleased, last, now.UTC()
		default:
			return nil, err
		}
		window := releasesql.WindowCommitCountParams{ServiceID: sc.ServiceID, FromAt: sc.From, ToAt: sc.To}
		commits, err := q.WindowCommitCount(ctx, window)
		if err != nil {
			return nil, err
		}
		sc.Commits = int(commits)
		ids, err := q.WindowElementIDs(ctx, releasesql.WindowElementIDsParams{ServiceID: sc.ServiceID, FromAt: sc.From, ToAt: sc.To, MaxRows: maxChangedElements})
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out.Elements = append(out.Elements, id)
			}
		}
		files, err := q.WindowChangedFiles(ctx, releasesql.WindowChangedFilesParams(window))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			out.Files[f.Path] += int(f.Commits)
		}
		out.Services = append(out.Services, sc)
	}
	return out, nil
}
