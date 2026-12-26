package discovery

import (
	"slices"

	pgx "github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"

	dai "regia/internal/ai/discovery"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/connectors/github"
	dsc "regia/internal/modules/discovery"
	"regia/internal/platform/i18n"
)

// Se in Architettura manca un collegamento la strada si ferma lì, e l'elenco sembra completo. Per accorgersene si
// confrontano, senza AI, i nomi di code ed eventi delle applicazioni guardate con quelli di tutte le altre.

const (
	// maxBeyond limita quante altre applicazioni si leggono: ognuna è un repository da scaricare.
	maxBeyond    = 40
	beyondAtOnce = 4
)

type beyondApp struct {
	id, name string
	target   github.SourceTarget
}

// findBeyond elenca le applicazioni fuori strada di cui chi ha chiesto può leggere il codice.
func (r *lookupRun) findBeyond(tx pgx.Tx, targets github.Targets) error {
	reach := r.lookup.Result.Reach
	keys := []string{}
	for _, t := range targets {
		if t.Ref != "" && t.Role.Application() && !slices.ContainsFunc(reach.Apps, func(a dsc.ReachApp) bool { return a.Key == t.Ref }) {
			keys = append(keys, t.Ref)
		}
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	reach.Skipped = max(0, len(keys)-maxBeyond)
	for _, key := range keys[:min(len(keys), maxBeyond)] {
		app, err := r.s.Engine.Get(r.e.ctx, tx, r.e.actor, key)
		if ignoreGone(err) != nil {
			return err
		}
		if err == nil && app.TypeKey == architecture.AppType {
			r.beyond = append(r.beyond, beyondApp{app.ID, app.Title, codeOf(targets, key)[0]})
		}
	}
	return nil
}

// compareBeyond aggiunge fra i collegamenti che mancano le applicazioni che usano la stessa coda o lo stesso evento.
// Un repository che non si legge si conta e basta: la risposta sulle applicazioni guardate vale lo stesso.
func (r *lookupRun) compareBeyond(road []dai.Names) {
	reach := r.lookup.Result.Reach
	names := make([]dai.Names, len(r.beyond))
	var group errgroup.Group
	group.SetLimit(beyondAtOnce)
	for i, app := range r.beyond {
		group.Go(func() error {
			snap, err := r.s.GitHub.ReadSnapshot(r.e.ctx, r.due.TenantID, app.target)
			if err == nil {
				names[i] = dai.NamesOf([]dai.Repo{{Name: snap.Name, Files: snap.Files}})
			}
			return nil
		})
	}
	_ = group.Wait()
	for _, n := range names {
		if n == nil {
			reach.Skipped++
		}
	}
	for _, m := range dai.Meetings(road, names) {
		app := r.beyond[m.Beyond]
		r.targets = append(r.targets, app.target)
		reach.Links = append(reach.Links, dsc.ReachLink{App: reach.Apps[m.Road].ID, With: app.name, Target: app.id, How: i18n.T(r.run.Lang, "discovery.reach.shared", i18n.P{"name": m.Name})})
	}
}

// missing scrive per la sintesi i collegamenti visti nel codice e assenti in Architettura.
func (r *lookupRun) missing() (out []string) {
	for _, l := range r.lookup.Result.Reach.Links {
		if a := r.lookup.Result.Reach.App(l.App); a != nil {
			out = append(out, a.Name+" e "+l.With+": "+l.How)
		}
	}
	return out
}
