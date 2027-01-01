package plan

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/i18n"
)

// Che cosa resta aperto quando si chiude o si annulla un progetto o una richiesta: si dice nella conferma e non si blocca.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"projects.closing.name": {It: "Che cosa resta aperto", En: "What stays open"},
		"projects.closing.packages": {
			OneIt: "Un work package resta aperto: {list}.", It: "{count} work package restano aperti: {list}.",
			OneEn: "One work package stays open: {list}.", En: "{count} work packages stay open: {list}.",
		},
		"projects.closing.linked": {
			OneIt: "{list} resta in questa fase.", It: "Restano nella loro fase: {list}.",
			OneEn: "{list} stays in this stage.", En: "These stay in their stage: {list}.",
		},
		"projects.closing.more":   {It: "altri {count}", En: "{count} more"},
		"projects.closing.hidden": {It: "riservato", En: "confidential"},
	})
}

// maxNamed: oltre, i nomi non si leggono più e si dice solo quanti altri sono.
const maxNamed = 5

// listed mette in fila i nomi, i primi e poi quanti altri.
func listed(lang string, names []string) string {
	more := len(names) - maxNamed
	if more > 1 {
		names = append(names[:maxNamed:maxNamed], i18n.T(lang, "projects.closing.more", i18n.P{"count": more}))
	}
	return strings.Join(names, ", ")
}

// ClosingNotices dice quali work package restano aperti e quali elementi collegati restano nella loro fase.
func (s *Service) ClosingNotices(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if (el.TypeKey != core.TypeProject && el.TypeKey != core.RequestType) || (step.To.Category != "cancelled" && step.To.Category != "done") {
		return nil, nil
	}
	var out []engine.TransitionWarning
	lang := i18n.Lang(ctx)
	note := func(key, text string, names []string) {
		if len(names) > 0 {
			out = append(out, engine.TransitionWarning{Key: key, Name: i18n.T(lang, "projects.closing.name"),
				Message: i18n.T(lang, text, i18n.P{"count": len(names), "list": listed(lang, names)})})
		}
	}
	if el.TypeKey == core.TypeProject {
		names, err := s.packagesLeftOpen(ctx, tx, el, step, lang)
		if err != nil {
			return nil, err
		}
		note("open_packages", "projects.closing.packages", names)
		if step.To.Category == "done" {
			link, err := s.Eng.LinkOf(ctx, tx, LinkClosedMoves)
			if err != nil || link.Enabled {
				return out, err // le richieste si chiudono con il progetto
			}
		}
	}
	ids, err := s.Eng.LinkedUnmoved(ctx, tx, el, step.To)
	if err != nil || len(ids) == 0 {
		return out, err
	}
	rows, err := projectsql.New(tx).OpenAmong(ctx, ids)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Key + " («" + r.State + "»)"
	}
	note("linked_stay", "projects.closing.linked", names)
	return out, nil
}

// packagesLeftOpen: i codici dei work package aperti; nessuno se il progetto che si chiude li aspetta già (WaitsPackages).
func (s *Service) packagesLeftOpen(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep, lang string) ([]string, error) {
	if step.To.Category == "done" {
		if link, err := s.Eng.LinkOf(ctx, tx, LinkWaitsPackages); err != nil || link.Enabled {
			return nil, err
		}
	}
	keys, err := projectsql.New(tx).OpenPackages(ctx, el.ID)
	for i, k := range keys {
		if k == "" {
			keys[i] = i18n.T(lang, "projects.closing.hidden")
		}
	}
	return keys, err
}
