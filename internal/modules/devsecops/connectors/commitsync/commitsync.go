// Package commitsync legge i commit e le pull request unite di un repository per i
// connettori (GitHub, Gitea) e ne ricava i commit che citano la chiave di un elemento
// («HL-12»). La logica dei cursori è una sola; i connettori forniscono solo la lettura.
//
//   - Cursore per repository: istante e sha dell'ultimo commit letto del branch predefinito,
//     più l'istante dell'ultima PR vista. Chi lo salva lo fa nella stessa transazione degli
//     oggetti: se la consegna fallisce il cursore non avanza e si rilegge.
//   - Alla prima lettura (o con Full) si parte da 90 giorni fa.
//   - Un tetto per giro (MaxCommits, MaxPulls): se lo si raggiunge, i commit più vecchi del
//     tetto non si leggono e c'è un avviso.
//   - File cambiati (FileSource, facoltativo): solo per i commit che citano una chiave, al massimo
//     MaxFileReads per giro e MaxCommitFiles per commit; percorso e righe, mai il contenuto. Un
//     errore è un avviso: i commit si consegnano lo stesso, senza file.
package commitsync

import (
	"context"
	"fmt"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

const (
	// Lookback è quanto si risale alla prima lettura.
	Lookback = 90 * 24 * time.Hour
	// MaxCommits e MaxPulls sono i tetti di elementi letti per repository a ogni giro.
	MaxCommits = 1000
	// MaxPulls è il tetto di pull request chiuse lette per repository a ogni giro.
	MaxPulls = 250
	// MaxFileReads è il tetto di commit di cui si leggono i file cambiati a ogni giro (una
	// chiamata ciascuno).
	MaxFileReads = 200
)

// Cursor è il cursore dei commit di un repository (dentro i cursori del repository).
type Cursor struct {
	At    time.Time `json:"at,omitzero"`     // data dell'ultimo commit letto
	SHA   string    `json:"sha,omitempty"`   // ...e il suo sha
	PRsAt time.Time `json:"prs_at,omitzero"` // data di modifica dell'ultima PR vista
}

// Source è la lettura di un repository: la implementa ogni connettore sul proprio client.
type Source interface {
	// Commits: dal più recente, dalla data since in poi; each può fermare (stop).
	Commits(ctx context.Context, since time.Time, each func(ghapi.Commit) (stop bool, err error)) error
	// ClosedPulls: dalla modificata più di recente; each può fermare (stop).
	ClosedPulls(ctx context.Context, each func(ghapi.PullRequest) (stop bool, err error)) error
}

// FileSource legge i file cambiati da un commit. Facoltativa: chi non la implementa consegna i
// commit senza file.
type FileSource interface {
	CommitFiles(ctx context.Context, sha string) ([]ghapi.ChangedFile, error)
}

// Result è ciò che si è letto: i commit che citano una chiave, il cursore nuovo, gli avvisi.
type Result struct {
	Commits []contract.Commit
	// Log: tutti i commit letti, con o senza chiave (registro del servizio, per i rilasci).
	Log      []contract.Commit
	Next     Cursor
	Read     int // commit letti in tutto (con o senza chiave)
	Warnings []string
}

// Read legge i commit del branch predefinito e le PR unite dopo il cursore. In caso di errore
// il risultato è vuoto e il cursore non cambia (chi chiama tiene il vecchio).
func Read(ctx context.Context, src Source, svc contract.Service, cur Cursor, full bool, now time.Time) (Result, error) {
	res := Result{Next: cur}
	floor := now.Add(-Lookback)
	since, prSince := cur.At, cur.PRsAt
	if full || since.IsZero() || since.Before(floor) {
		since = floor
	}
	if full || prSince.IsZero() || prSince.Before(floor) {
		prSince = floor
	}
	if err := readCommits(ctx, src, svc, cur, since, &res); err != nil {
		return Result{Next: cur}, fmt.Errorf("commit: %w", err)
	}
	if err := readClosedPulls(ctx, src, svc, cur, prSince, &res); err != nil {
		return Result{Next: cur}, fmt.Errorf("pull request: %w", err)
	}
	if fs, ok := src.(FileSource); ok {
		if err := readFiles(ctx, fs, &res); err != nil {
			return Result{Next: cur}, err
		}
	}
	return res, nil
}

// readCommits legge i commit da since: tutti nel registro, quelli con una chiave anche fra i commit da collegare.
// Il più recente fa avanzare il cursore; oltre MaxCommits si ferma e lo segnala fra gli avvisi.
func readCommits(ctx context.Context, src Source, svc contract.Service, cur Cursor, since time.Time, res *Result) error {
	first := true
	truncated := false
	err := src.Commits(ctx, since, func(c ghapi.Commit) (bool, error) {
		res.Read++
		at := c.When()
		if first {
			first = false
			if at.After(cur.At) {
				res.Next.At, res.Next.SHA = at, c.SHA
			}
		}
		res.Log = append(res.Log, contract.Commit{Service: svc, SHA: c.SHA, Message: c.Commit.Message, Author: c.Who(), At: at, URL: c.HTMLURL, Source: "commit"})
		if keys := contract.CommitKeys(c.Commit.Message); len(keys) > 0 {
			res.Commits = append(res.Commits, contract.Commit{Service: svc, SHA: c.SHA, Message: c.Commit.Message, Author: c.Who(),
				At: at, URL: c.HTMLURL, Source: "commit"})
		}
		if res.Read >= MaxCommits {
			truncated = true
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	if truncated {
		res.Warnings = append(res.Warnings, fmt.Sprintf("più di %d commit dall'ultima lettura: i più vecchi non si leggono", MaxCommits))
	}
	return nil
}

// readClosedPulls legge le pull request chiuse modificate da prSince e tiene quelle unite che citano una chiave
// nel titolo o nel ramo. La più recente fa avanzare il cursore delle pull request; si ferma a MaxPulls.
func readClosedPulls(ctx context.Context, src Source, svc contract.Service, cur Cursor, prSince time.Time, res *Result) error {
	firstPR := true
	n := 0
	return src.ClosedPulls(ctx, func(p ghapi.PullRequest) (bool, error) {
		if p.UpdatedAt.Before(prSince) {
			return true, nil // sono in ordine di modifica: il resto è storia nota
		}
		n++
		if firstPR {
			firstPR = false
			if p.UpdatedAt.After(cur.PRsAt) {
				res.Next.PRsAt = p.UpdatedAt.UTC()
			}
		}
		merged := p.MergedAt != nil && !p.MergedAt.IsZero()
		if merged && p.MergeCommitSHA != "" {
			if keys := contract.CommitKeys(p.Title, p.Head.Ref); len(keys) > 0 {
				res.Commits = append(res.Commits, contract.Commit{Service: svc, SHA: p.MergeCommitSHA, Message: p.Title, Branch: p.Head.Ref,
					Author: p.User.Login, At: p.MergedAt.UTC(), URL: p.HTMLURL, Source: "pull_request", PRNumber: p.Number})
			}
		}
		return n >= MaxPulls, nil
	})
}

// readFiles aggiunge i file cambiati ai commit che citano una chiave. Un errore del fornitore
// ferma la lettura dei file con un avviso; solo l'annullamento del contesto è un errore.
func readFiles(ctx context.Context, fs FileSource, res *Result) error {
	for i := range res.Commits {
		if i >= MaxFileReads {
			res.Warnings = append(res.Warnings, fmt.Sprintf("più di %d commit con una chiave: dei più vecchi non si leggono i file cambiati", MaxFileReads))
			return nil
		}
		files, err := fs.CommitFiles(ctx, res.Commits[i].SHA)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			res.Warnings = append(res.Warnings, fmt.Sprintf("file cambiati non letti: %v", err))
			return nil
		}
		for _, f := range files {
			if len(res.Commits[i].Files) >= contract.MaxCommitFiles {
				break
			}
			if f.Filename != "" {
				res.Commits[i].Files = append(res.Commits[i].Files, contract.CommitFile{Path: f.Filename, Status: f.Status, Additions: f.Additions, Deletions: f.Deletions})
			}
		}
	}
	return nil
}
