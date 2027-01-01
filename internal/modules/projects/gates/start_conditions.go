package gates

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Condizioni di approvazione all'avvio dell'esecuzione.
//
// Una richiesta approvata con condizioni (approval_conditions) può arrivare all'avvio con condizioni non
// ancora soddisfatte. «Avvia l'esecuzione», della richiesta o del progetto che ne nasce, allora chiede
// conferma, dice quali condizioni mancano e si fa solo scrivendo perché (engine.OnTransitionWarning): la
// motivazione resta nella storia del passaggio e nel registro. Le stesse condizioni compaiono nella
// Sintesi della richiesta e nella Panoramica del progetto (OpenConditions, GET …/open-conditions).
//
// L'avvio è il passaggio che il processo segna come tale (confirm: "start"); per il progetto vale anche
// il primo ingresso in una fase in corso dalla pianificazione, per i processi che non lo segnano.

func init() {
	i18n.Register(map[string]i18n.Msg{
		"projects.conditions_open.name": {It: "Condizioni dell'approvazione", En: "Approval conditions"},
		"projects.conditions_open": {
			OneIt: "Una condizione dell'approvazione non è ancora soddisfatta: {list}. Puoi avviare comunque, scrivendo perché.",
			It:    "{count} condizioni dell'approvazione non sono ancora soddisfatte: {list}. Puoi avviare comunque, scrivendo perché.",
			OneEn: "One approval condition is not met yet: {list}. You can start anyway by saying why.",
			En:    "{count} approval conditions are not met yet: {list}. You can start anyway by saying why.",
		},
		"projects.conditions_open.closing": {
			OneIt: "Una condizione dell'approvazione non è ancora soddisfatta: {list}.",
			It:    "{count} condizioni dell'approvazione non sono ancora soddisfatte: {list}.",
			OneEn: "One approval condition is not met yet: {list}.",
			En:    "{count} approval conditions are not met yet: {list}.",
		},
		"projects.conditions_open.owner": {It: "responsabile {owner}", En: "owner {owner}"},
		"projects.conditions_open.due":   {It: "entro il {due}", En: "due {due}"},
	})
}

// OpenCondition è una condizione dell'approvazione non ancora soddisfatta.
type OpenCondition struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Owner   *string  `json:"owner"`
	Due     *string  `json:"due"` // AAAA-MM-GG
	Late    bool     `json:"late"`
	Request core.Ref `json:"request"`
}

// openConditionsOf legge le condizioni aperte delle richieste indicate, dalla più vecchia; le richieste
// riservate che chi guarda non vede restano fuori.
func openConditionsOf(ctx context.Context, tx pgx.Tx, requestIDs []string) ([]OpenCondition, error) {
	out := []OpenCondition{}
	if len(requestIDs) == 0 {
		return out, nil
	}
	rows, err := projectsql.New(tx).OpenConditions(ctx, requestIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, OpenCondition{ID: r.CID, Text: r.Text, Owner: r.DisplayName, Due: DateStr(r.DueDate), Late: r.Late,
			Request: core.Ref{ID: r.RequestID, Key: sqlval.Deref(r.Ref), Title: r.Title}})
	}
	return out, nil
}

// requestsOf: le richieste di cui contano le condizioni (la richiesta stessa, o quelle del progetto).
func requestsOf(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
	switch el.TypeKey {
	case core.RequestType:
		return []string{el.ID}, nil
	case core.TypeProject:
		return projectsql.New(tx).RequestIDs(ctx, el.ID)
	}
	return nil, nil
}

// OpenConditions elenca le condizioni dell'approvazione non ancora soddisfatte di una richiesta o delle
// richieste di un progetto (vuoto per gli altri tipi), a chi vede l'elemento.
func (s *Service) OpenConditions(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]OpenCondition, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	ids, err := requestsOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	return openConditionsOf(ctx, tx, ids)
}

// isStart dice se il passaggio avvia l'esecuzione.
func isStart(el *engine.Element, step engine.TransitionStep) bool {
	if step.Confirm == engine.ConfirmStart {
		return true
	}
	return el.TypeKey == core.TypeProject && step.From.Category == "todo" && step.To.Category == "in_progress" && !step.To.OffPath
}

// ConditionsWarning: all'avvio dell'esecuzione, le condizioni aperte chiedono conferma e motivazione; alla chiusura si dicono
// soltanto.
func (s *Service) ConditionsWarning(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	if el.TypeKey != core.RequestType && el.TypeKey != core.TypeProject {
		return nil, nil
	}
	text := "projects.conditions_open"
	if step.To.Category == "done" {
		text = "projects.conditions_open.closing"
	} else if !isStart(el, step) {
		return nil, nil
	}
	ids, err := requestsOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	open, err := openConditionsOf(ctx, tx, ids)
	if err != nil || len(open) == 0 {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	parts := make([]string, 0, len(open))
	for _, c := range open {
		var extra []string
		if el.TypeKey == core.TypeProject {
			extra = append(extra, c.Request.Key)
		}
		if c.Owner != nil {
			extra = append(extra, i18n.T(lang, "projects.conditions_open.owner", i18n.P{"owner": *c.Owner}))
		}
		if c.Due != nil {
			extra = append(extra, i18n.T(lang, "projects.conditions_open.due", i18n.P{"due": dayOf(lang, *c.Due)}))
		}
		p := "«" + c.Text + "»"
		if len(extra) > 0 {
			p += " (" + strings.Join(extra, ", ") + ")"
		}
		parts = append(parts, p)
	}
	remedy := &engine.Remedy{Kind: "tab", Target: "approvals"}
	if el.TypeKey == core.TypeProject {
		remedy = &engine.Remedy{Kind: "link", Target: "/e/" + open[0].Request.Key}
	}
	return []engine.TransitionWarning{{
		Key:         "approval_conditions",
		Name:        i18n.T(lang, "projects.conditions_open.name"),
		Message:     i18n.T(lang, text, i18n.P{"count": len(open), "list": strings.Join(parts, "; ")}),
		Remedy:      remedy,
		NeedsReason: step.To.Category != "done",
	}}, nil
}

// dayOf scrive un giorno AAAA-MM-GG nella lingua indicata.
func dayOf(lang, iso string) string {
	var y, m, d int
	if _, err := fmt.Sscanf(iso, "%d-%d-%d", &y, &m, &d); err != nil {
		return iso
	}
	if lang == i18n.En {
		return fmt.Sprintf("%d %s %d", d, [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}[(m+11)%12], y)
	}
	return fmt.Sprintf("%02d/%02d/%d", d, m, y)
}
